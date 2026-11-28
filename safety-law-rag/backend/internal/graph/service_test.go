package graph

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"

	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/llm"
)

type mockGraphLLM struct{}

func (mockGraphLLM) ChatJSON(_ context.Context, _ []llm.Message) (string, llm.Usage, error) {
	payload := map[string]any{
		"nodes": []map[string]any{
			{"id": "n1", "label": "GB 30871-2022", "type": "法规标准", "summary": "危险化学品企业特殊作业安全规范"},
			{"id": "n2", "label": "动火作业", "type": "重点领域", "summary": "特级、一级、二级动火作业"},
			{"id": "n3", "label": "作业监护人", "type": "责任主体", "summary": "专项培训持证全程在岗"},
			{"id": "n4", "label": "30分钟重测", "type": "管控措施", "summary": "作业中断超30min须重新动火分析"},
		},
		"edges": []map[string]any{
			{"source": "n1", "target": "n2", "relation": "规范场景"},
			{"source": "n2", "target": "n3", "relation": "配备要求"},
			{"source": "n2", "target": "n4", "relation": "核心要求"},
		},
	}
	b, _ := json.Marshal(payload)
	return string(b), llm.Usage{PromptTokens: 200, CompletionTokens: 120}, nil
}

func TestHybridKnowledgeGraphRuleAndAIExtraction(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "kg.db"))
	if err != nil {
		t.Fatalf("db.Open error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate error = %v", err)
	}

	_, err = database.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,effective_date,law_status) VALUES
		('doc-law1','中华人民共和国安全生产法.md','/tmp/1.md','md','indexed','','2021-09-01','active'),
		('doc-law2','危险化学品安全管理条例.md','/tmp/2.md','md','indexed','国务院令第344号','2013-12-07','active')`)
	if err != nil {
		t.Fatalf("insert docs error = %v", err)
	}
	_, err = database.Exec(`INSERT INTO chunks(id,document_id,content,page,chunk_index,clause_id,breadcrumb,metadata) VALUES
		('c1','doc-law1','第一条 生产经营单位主要负责人对本单位安全生产工作负责，由应急管理部实施监督管理。',0,0,'第一条','[中华人民共和国安全生产法 > 第一章 总则 > 第一条]','{}'),
		('c2','doc-law2','第一条 根据《中华人民共和国安全生产法》制定本条例，加强危险化学品安全管理，由应急管理部门核发安全生产许可证。',0,0,'第一条','[国务院令第344号 > 第一章 总则 > 第一条]','{}')`)
	if err != nil {
		t.Fatalf("insert chunks error = %v", err)
	}

	svc := NewService(database, mockGraphLLM{})

	// 1. Full KB instant rule graph should detect cross-law citation + taxonomy nodes.
	full, err := svc.GetGraph(context.Background(), "", "", 100)
	if err != nil {
		t.Fatalf("GetGraph(all) error = %v", err)
	}
	if full.EntityCount < 4 || full.EdgeCount < 3 {
		t.Fatalf("expected rich rule graph, got entities=%d edges=%d", full.EntityCount, full.EdgeCount)
	}
	hasCrossRef := false
	for _, e := range full.Edges {
		if e.Relation == "制定依据" && e.Source == "law:doc-law2" && e.Target == "law:doc-law1" {
			hasCrossRef = true
		}
	}
	if !hasCrossRef {
		t.Fatalf("expected cross-law 制定依据 edge from doc-law2 to doc-law1, got edges=%+v", full.Edges)
	}

	// 2. AI deep extraction should persist to kg_document_graphs and be returned on subsequent GetGraph(docID).
	aiRes, err := svc.ExtractDocumentWithAI(context.Background(), "doc-law2")
	if err != nil {
		t.Fatalf("ExtractDocumentWithAI error = %v", err)
	}
	if !aiRes.HasAIGraph || aiRes.Mode != "ai" || aiRes.EntityCount != 4 || aiRes.EdgeCount != 3 {
		t.Fatalf("unexpected AI graph result: %+v", aiRes)
	}

	loaded, err := svc.GetGraph(context.Background(), "doc-law2", "", 100)
	if err != nil {
		t.Fatalf("GetGraph(doc-law2) error = %v", err)
	}
	if !loaded.HasAIGraph || loaded.Mode != "ai" || loaded.EntityCount != 4 {
		t.Fatalf("expected persisted AI graph, got %+v", loaded)
	}
}
