package rag

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/llm"
	"safety-law-rag/backend/internal/rerank"
	"safety-law-rag/backend/internal/vectordb"
)

type fakeEmbedder struct{}

func (fakeEmbedder) Embed(context.Context, string) ([]float32, error) {
	return []float32{0.1, 0.2, 0.3}, nil
}

type fakeLLM struct {
	answer string
	calls  int
}

func (f *fakeLLM) Chat(context.Context, []llm.Message) (string, error) {
	f.calls++
	return f.answer, nil
}

func (f *fakeLLM) ChatStream(_ context.Context, _ []llm.Message, onToken func(string) error) error {
	f.calls++
	return onToken(f.answer)
}

type fakeReranker struct {
	enabled bool
	scores  []rerank.Result
}

func (f fakeReranker) Enabled() bool     { return f.enabled }
func (f fakeReranker) ModelName() string { return "bge-reranker-test" }
func (f fakeReranker) Rerank(_ context.Context, _ string, _ []string, _ int) ([]rerank.Result, error) {
	return f.scores, nil
}

func TestVerifyAnswerDetectsInvalidRefsAndHallucinatedClauses(t *testing.T) {
	citations := []Citation{
		{
			Title:    "安全生产法",
			ClauseID: "第二十一条",
			Content:  "第二十一条 生产经营单位的主要负责人对本单位安全生产工作负有职责。",
		},
	}

	okRes := VerifyAnswer("主要负责人负有法定安全生产职责（见第二十一条）[1]。", citations, false)
	if !okRes.Verified || !okRes.HasCitations || len(okRes.UnverifiedRefs) != 0 || len(okRes.UnverifiedClauses) != 0 {
		t.Fatalf("expected verified result, got %+v", okRes)
	}

	badRes := VerifyAnswer("依据第九十九条和5.9.9条规定[1][5]。", citations, false)
	if badRes.Verified {
		t.Fatalf("expected unverified result, got %+v", badRes)
	}
	if len(badRes.UnverifiedRefs) != 1 || badRes.UnverifiedRefs[0] != 5 {
		t.Fatalf("UnverifiedRefs = %v, want [5]", badRes.UnverifiedRefs)
	}
	if len(badRes.UnverifiedClauses) != 2 {
		t.Fatalf("UnverifiedClauses = %v, want [5.9.9 第九十九条]", badRes.UnverifiedClauses)
	}
}

func TestHybridRetrievalFiltersAbolishedAndRefusesLowScore(t *testing.T) {
	database, err := db.Open(filepath.Join(t.TempDir(), "rag.db"))
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}

	// Insert one active doc and one abolished doc
	_, err = database.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,effective_date,law_status) VALUES
		('doc-2022','GB 30871-2022.md','/tmp/2022.md','md','indexed','GB 30871-2022','2022-10-01','active'),
		('doc-2014','GB 30871-2014.md','/tmp/2014.md','md','indexed','GB 30871-2014','2015-06-01','abolished')`)
	if err != nil {
		t.Fatalf("insert docs error = %v", err)
	}
	_, err = database.Exec(`INSERT INTO chunks(id,document_id,content,page,chunk_index,clause_id,breadcrumb,metadata) VALUES
		('chunk-2022','doc-2022','5.3.1 动火分析与动火作业间隔一般不超过30分钟。',0,0,'5.3.1','[GB 30871-2022 > 5 动火作业 > 5.3.1]','{}'),
		('chunk-2014','doc-2014','5.3.1 动火分析与动火作业间隔一般不超过60分钟。',0,0,'5.3.1','[GB 30871-2014 > 5 动火作业 > 5.3.1]','{}')`)
	if err != nil {
		t.Fatalf("insert chunks error = %v", err)
	}

	// Qdrant intentionally returns BOTH chunks with medium vector score to prove SQLite truth filtering works.
	qdrantScore := 0.72
	qdrantSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"result": []map[string]any{
				{"score": qdrantScore, "payload": map[string]any{"chunk_id": "chunk-2014", "document_id": "doc-2014"}},
				{"score": qdrantScore, "payload": map[string]any{"chunk_id": "chunk-2022", "document_id": "doc-2022"}},
			},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	defer qdrantSrv.Close()

	cfg := config.Config{
		RagTopK:           5,
		RagCandidateK:     20,
		RagMinRerankScore: 0.30,
		RagMinVectorScore: 0.42,
		RagMinBM25Score:   2.0,
	}
	mockLLM := &fakeLLM{answer: "动火分析与动火作业间隔一般不超过30分钟[1]。"}
	svc := NewService(database, cfg, fakeEmbedder{}, mockLLM, vectordb.NewQdrant(qdrantSrv.URL, "test", 3))

	// 1. Default query must filter out abolished GB 30871-2014.
	res, err := svc.Ask(context.Background(), "", "动火分析与动火作业间隔不超过多久？")
	if err != nil {
		t.Fatalf("Ask() error = %v", err)
	}
	if res.Trace.Rejected {
		t.Fatalf("expected non-rejected answer, got trace=%+v", res.Trace)
	}
	if len(res.Citations) != 1 || res.Citations[0].DocumentID != "doc-2022" {
		t.Fatalf("expected only active doc-2022 citation, got %+v", res.Citations)
	}
	if !res.Verification.Verified {
		t.Fatalf("expected verified answer, got %+v", res.Verification)
	}

	// Verify analysis & verification were persisted in SQLite messages table.
	var analysisJSON, verificationJSON string
	if err := database.QueryRow(`SELECT analysis_json, verification_json FROM messages WHERE conversation_id=? AND role='assistant'`, res.ConversationID).
		Scan(&analysisJSON, &verificationJSON); err != nil {
		t.Fatalf("query persisted message error = %v", err)
	}
	if !strings.Contains(analysisJSON, `"bm25_count"`) || !strings.Contains(verificationJSON, `"verified":true`) {
		t.Fatalf("unexpected persisted json: analysis=%s verification=%s", analysisJSON, verificationJSON)
	}

	// 2. Comparison query should allow abolished docs so user can compare 2014 vs 2022.
	cmpRes, err := svc.Ask(context.Background(), "", "GB 30871 2014和2022动火分析间隔有什么区别？")
	if err != nil {
		t.Fatalf("comparison Ask() error = %v", err)
	}
	if !cmpRes.Trace.IncludeAbolished || len(cmpRes.Citations) != 2 {
		t.Fatalf("expected comparison to include abolished doc (2 citations), got include=%v len=%d", cmpRes.Trace.IncludeAbolished, len(cmpRes.Citations))
	}

	// 3. Out-of-domain low score query must short-circuit refusal WITHOUT calling LLM.
	qdrantScore = 0.12
	callsBefore := mockLLM.calls
	refuseRes, err := svc.Ask(context.Background(), "", "宇宙暗物质引力波观测站怎么搭建？")
	if err != nil {
		t.Fatalf("refusal Ask() error = %v", err)
	}
	if !refuseRes.Trace.Rejected {
		t.Fatalf("expected low-score refusal, got trace=%+v", refuseRes.Trace)
	}
	if mockLLM.calls != callsBefore {
		t.Fatalf("LLM should not be called on refusal, calls went from %d to %d", callsBefore, mockLLM.calls)
	}

	// 4. Reranker low score also triggers refusal gate.
	qdrantScore = 0.85
	svc.SetReranker(fakeReranker{
		enabled: true,
		scores:  []rerank.Result{{Index: 0, Score: 0.15}},
	})
	callsBefore = mockLLM.calls
	rerankRefuse, err := svc.Ask(context.Background(), "", "动火间隔时间怎么算？")
	if err != nil {
		t.Fatalf("rerank refusal Ask() error = %v", err)
	}
	if !rerankRefuse.Trace.Rejected || rerankRefuse.Trace.RejectReason != "low_rerank_score" {
		t.Fatalf("expected low_rerank_score refusal, got trace=%+v", rerankRefuse.Trace)
	}
	if mockLLM.calls != callsBefore {
		t.Fatalf("LLM should not be called on rerank refusal")
	}
}
