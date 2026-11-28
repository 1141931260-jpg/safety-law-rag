package graph

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"safety-law-rag/backend/internal/llm"
)

const (
	TypeLaw        = "法规标准"
	TypeAuthority  = "监管机构"
	TypeSubject    = "责任主体"
	TypeDomain     = "重点领域"
	TypeMeasure    = "管控措施"
	TypePenalty    = "法律责任"
	TypeClause     = "核心条款"
)

type Node struct {
	ID         string `json:"id"`
	Label      string `json:"label"`
	Type       string `json:"type"`
	DocumentID string `json:"document_id,omitempty"`
	DocCode    string `json:"doc_code,omitempty"`
	Degree     int    `json:"degree"`
	Summary    string `json:"summary,omitempty"`
	Source     string `json:"source"` // rule | ai
}

type Edge struct {
	ID         string `json:"id"`
	Source     string `json:"source"`
	Target     string `json:"target"`
	Relation   string `json:"relation"`
	DocumentID string `json:"document_id,omitempty"`
	Weight     int    `json:"weight"`
}

type TypeStat struct {
	Type  string `json:"type"`
	Count int    `json:"count"`
}

type GraphResponse struct {
	Scope       string     `json:"scope"` // all | document
	DocumentID  string     `json:"document_id,omitempty"`
	Mode        string     `json:"mode"` // rule | ai | hybrid
	Nodes       []Node     `json:"nodes"`
	Edges       []Edge     `json:"edges"`
	TypeStats   []TypeStat `json:"type_stats"`
	EntityCount int        `json:"entity_count"`
	EdgeCount   int        `json:"edge_count"`
	HasAIGraph  bool       `json:"has_ai_graph"`
	UpdatedAt   string     `json:"updated_at,omitempty"`
}

type Service struct {
	DB  *sql.DB
	LLM llm.JSONClient
}

func NewService(database *sql.DB, llmClient llm.JSONClient) *Service {
	return &Service{DB: database, LLM: llmClient}
}

type docRow struct {
	id            string
	title         string
	cleanTitle    string
	docCode       string
	effectiveDate string
	lawStatus     string
	sampleText    string
	chunkCount    int
}

type taxonomyPattern struct {
	label    string
	typ      string
	relation string
	keywords []string
	summary  string
}

var ehsTaxonomy = []taxonomyPattern{
	// 监管机构
	{label: "应急管理部", typ: TypeAuthority, relation: "主管监管", keywords: []string{"应急管理部", "应急管理部门", "安全生产监督管理部门"}, summary: "负责全国安全生产综合监管与应急管理工作"},
	{label: "市场监管总局", typ: TypeAuthority, relation: "主管监管", keywords: []string{"市场监督管理", "特种设备安全监督管理部门"}, summary: "负责特种设备安全与工业产品质量监管"},
	{label: "生态环境部", typ: TypeAuthority, relation: "主管监管", keywords: []string{"生态环境主管部门", "生态环境部", "环境保护主管部门"}, summary: "负责生态环境保护、排污许可与危废辐射监管"},
	{label: "住房城乡建设部门", typ: TypeAuthority, relation: "主管监管", keywords: []string{"住房和城乡建设", "建设行政主管部门", "城乡建设"}, summary: "负责建设工程施工安全与燃气安全监管"},
	{label: "交通运输部门", typ: TypeAuthority, relation: "主管监管", keywords: []string{"交通运输主管部门", "交通运输部", "海事管理机构", "铁路监督管理"}, summary: "负责道路、水路、铁路危货运输及交通安全监管"},
	{label: "卫生健康部门", typ: TypeAuthority, relation: "主管监管", keywords: []string{"卫生健康主管部门", "卫生行政部门", "职业病诊断"}, summary: "负责职业卫生监督与职业病防治管理"},
	{label: "公安消防机构", typ: TypeAuthority, relation: "主管监管", keywords: []string{"公安机关", "消防救援机构", "公安部"}, summary: "负责治安、民爆、烟花及消防安全监督"},
	{label: "能源与电力监管", typ: TypeAuthority, relation: "主管监管", keywords: []string{"电力监管机构", "能源主管部门", "国家发展和改革委员会"}, summary: "负责电力设施保护与电力安全事故监管"},

	// 责任主体
	{label: "生产经营单位", typ: TypeSubject, relation: "规范主体", keywords: []string{"生产经营单位", "企事业单位", "用人单位"}, summary: "安全生产与职业健康第一责任主体"},
	{label: "主要负责人", typ: TypeSubject, relation: "法定职责", keywords: []string{"主要负责人", "法定代表人", "实际控制人"}, summary: "对本单位安全生产工作全面负责"},
	{label: "安全管理人员", typ: TypeSubject, relation: "法定职责", keywords: []string{"安全生产管理人员", "安全生产管理机构", "安全总监"}, summary: "组织隐患排查、安全培训与现场监督"},
	{label: "特种作业人员", typ: TypeSubject, relation: "持证要求", keywords: []string{"特种作业人员", "特种作业操作证", "特种设备作业人员"}, summary: "须经专门安全技术培训考核合格持证上岗"},
	{label: "作业监护人", typ: TypeSubject, relation: "现场监护", keywords: []string{"监护人", "专人监护"}, summary: "特殊作业期间全程在岗监护，不得擅离"},
	{label: "从业人员", typ: TypeSubject, relation: "权利义务", keywords: []string{"从业人员", "劳动者", "职工"}, summary: "享有安全知情权、拒绝违章指挥权与工伤保障"},

	// 重点领域
	{label: "危险化学品", typ: TypeDomain, relation: "适用领域", keywords: []string{"危险化学品", "易制毒化学品", "监控化学品", "危险货物"}, summary: "生产、储存、使用、经营、运输全链条危化监管"},
	{label: "动火与特殊作业", typ: TypeDomain, relation: "适用领域", keywords: []string{"动火作业", "特殊作业", "受限空间", "GB 30871"}, summary: "特级/一级/二级动火及特殊高危作业许可管控"},
	{label: "特种设备", typ: TypeDomain, relation: "适用领域", keywords: []string{"特种设备", "锅炉", "压力容器", "压力管道", "电梯", "客运索道", "大型游乐设施"}, summary: "涉及生命安全、危险性较大的承压与机电类设备"},
	{label: "消防与粉尘防爆", typ: TypeDomain, relation: "适用领域", keywords: []string{"消防", "火灾", "粉尘防爆", "可燃性粉尘", "高层民用建筑"}, summary: "火灾预防、灭火救援与工贸粉尘爆炸防控"},
	{label: "矿山与煤矿安全", typ: TypeDomain, relation: "适用领域", keywords: []string{"煤矿", "矿山", "尾矿", "井下"}, summary: "煤矿及非煤矿山井下开采与尾矿库安全监管"},
	{label: "建设工程施工", typ: TypeDomain, relation: "适用领域", keywords: []string{"建设工程", "建筑施工", "施工单位"}, summary: "工程施工现场安全管理与质量安全责任"},
	{label: "生态环境与排污", typ: TypeDomain, relation: "适用领域", keywords: []string{"生态环境", "排污许可", "污染防治", "碳排放", "生态环境监测"}, summary: "污染防治、排污许可、监测数据真实性与双碳管控"},
	{label: "危险废物", typ: TypeDomain, relation: "适用领域", keywords: []string{"危险废物", "固体废物", "危废"}, summary: "危险废物名录分类、贮存、转移与经营许可"},
	{label: "职业健康与工伤", typ: TypeDomain, relation: "适用领域", keywords: []string{"职业病", "尘肺病", "有毒物品", "工伤", "女职工劳动保护"}, summary: "职业病危害防护、健康监护与工伤认定保障"},
	{label: "核安全与放射防护", typ: TypeDomain, relation: "适用领域", keywords: []string{"核安全", "放射性", "核设施", "核电厂", "射线装置"}, summary: "核设施安全许可、放射源分类与辐射防护"},
	{label: "民爆与烟花爆竹", typ: TypeDomain, relation: "适用领域", keywords: []string{"民用爆炸物品", "烟花爆竹"}, summary: "民爆物品与烟花爆竹生产、销售、爆破安全"},
	{label: "燃气与油气管道", typ: TypeDomain, relation: "适用领域", keywords: []string{"城镇燃气", "石油天然气管道", "燃气经营"}, summary: "油气长输管线及城镇燃气设施运行保护"},
	{label: "电力安全", typ: TypeDomain, relation: "适用领域", keywords: []string{"电力安全", "电力设施", "电力监控系统", "电力重大事故隐患"}, summary: "电网运行安全、电力监控防护与重大隐患治理"},
	{label: "交通运输安全", typ: TypeDomain, relation: "适用领域", keywords: []string{"道路交通", "海上交通", "内河交通", "铁路安全", "民用机场"}, summary: "水陆空交通运输与危险货物载运安全"},

	// 管控措施
	{label: "安全许可与审查", typ: TypeMeasure, relation: "管控要求", keywords: []string{"安全生产许可证", "经营许可证", "安全条件审查", "安全设施设计", "三同时"}, summary: "高危行业准入许可与建设项目安全设施审查"},
	{label: "隐患排查与重大隐患", typ: TypeMeasure, relation: "管控要求", keywords: []string{"隐患排查", "重大事故隐患", "事故隐患"}, summary: "建立风险分级管控与隐患排查治理双重预防机制"},
	{label: "应急预案与演练", typ: TypeMeasure, relation: "管控要求", keywords: []string{"应急预案", "应急救援", "演练", "突发事件"}, summary: "编制应急预案、定期组织演练并开展事故应急处置"},
	{label: "监测检测与分析", typ: TypeMeasure, relation: "管控要求", keywords: []string{"动火分析", "连续监测", "安全评价", "检测检验", "生态环境监测"}, summary: "作业前气体分析、定期检验检测与真实性保障"},
	{label: "教育培训与交底", typ: TypeMeasure, relation: "管控要求", keywords: []string{"安全教育培训", "安全技术培训", "安全交底", "风险辨识"}, summary: "从业人员三级安全培训、特种作业考核与现场交底"},
	{label: "安责险与工伤保障", typ: TypeMeasure, relation: "管控要求", keywords: []string{"安全生产责任保险", "工伤保险"}, summary: "高危行业投保安责险与职工工伤保险赔付机制"},

	// 法律责任
	{label: "行政处罚与罚款", typ: TypePenalty, relation: "处罚措施", keywords: []string{"罚款", "责令限期改正", "警告", "没收违法所得"}, summary: "对违法行为依法给予警告、罚款及没收违法所得"},
	{label: "停产停业与吊证", typ: TypePenalty, relation: "处罚措施", keywords: []string{"责令停产停业", "吊销", "关闭", "暂扣"}, summary: "重大违法或拒不整改时的停产整顿与吊销证照措施"},
	{label: "刑事责任追究", typ: TypePenalty, relation: "处罚措施", keywords: []string{"构成犯罪", "追究刑事责任"}, summary: "发生重大事故或严重违法涉嫌犯罪的移送司法追究"},
}

var (
	reBookRef       = regexp.MustCompile(`《([^《》\n]{3,32})》`)
	reUUIDPrefix    = regexp.MustCompile(`^[0-9a-fA-F-]{36}_`)
	reChapterPrefix = regexp.MustCompile(`^第[一二三四五六七八九十百千万零〇\d]+章`)
)

func cleanDocTitle(title string) string {
	t := strings.TrimSpace(title)
	t = reUUIDPrefix.ReplaceAllString(t, "")
	if idx := strings.Index(t, "--"); idx > 0 {
		t = t[:idx]
	}
	t = strings.TrimSuffix(t, filepath.Ext(t))
	return strings.TrimSpace(t)
}

func (s *Service) GetGraph(ctx context.Context, documentID, query string, maxNodes int) (GraphResponse, error) {
	if maxNodes <= 0 {
		maxNodes = 120
	}
	if maxNodes > 300 {
		maxNodes = 300
	}

	documentID = strings.TrimSpace(documentID)
	if documentID != "" {
		// Check if persisted AI fine-grained graph exists for this document.
		if aiGraph, ok, err := s.loadPersistedGraph(documentID); err == nil && ok {
			return finalizeGraph(aiGraph, query, maxNodes, "document", documentID, "ai", true), nil
		}
		docs, err := s.loadDocuments(ctx, documentID)
		if err != nil {
			return GraphResponse{}, err
		}
		if len(docs) == 0 {
			return GraphResponse{}, sql.ErrNoRows
		}
		allDocs, _ := s.loadAllDocIndex(ctx)
		g := s.buildRuleGraphForDocument(ctx, docs[0], allDocs)
		return finalizeGraph(g, query, maxNodes, "document", documentID, "rule", false), nil
	}

	// Full knowledge base panorama graph (hybrid: rule backbone + any persisted AI highlights merged cleanly).
	docs, err := s.loadDocuments(ctx, "")
	if err != nil {
		return GraphResponse{}, err
	}
	g := s.buildFullRuleGraph(docs)
	return finalizeGraph(g, query, maxNodes, "all", "", "rule", false), nil
}

func (s *Service) DeleteDocumentGraph(documentID string) error {
	_, err := s.DB.Exec(`DELETE FROM kg_document_graphs WHERE document_id = ?`, strings.TrimSpace(documentID))
	return err
}

func (s *Service) ExtractDocumentWithAI(ctx context.Context, documentID string) (GraphResponse, error) {
	if s.LLM == nil {
		return GraphResponse{}, errors.New("大模型服务未配置，无法执行 AI 深度图谱抽取")
	}
	docs, err := s.loadDocuments(ctx, documentID)
	if err != nil {
		return GraphResponse{}, err
	}
	if len(docs) == 0 {
		return GraphResponse{}, sql.ErrNoRows
	}
	doc := docs[0]

	excerpt, err := s.loadDocumentExcerpt(ctx, documentID, 12000)
	if err != nil {
		return GraphResponse{}, err
	}
	if strings.TrimSpace(excerpt) == "" {
		return GraphResponse{}, errors.New("该法规暂无可用切片文本，请先重新入库")
	}

	systemPrompt := `你是资深中国 EHS（安全、环保、职业健康）法规知识图谱构建专家。
请从用户提供的法规/标准原文中，提炼高价值的结构化知识图谱，严格输出合法 JSON 对象。

要求：
1. 节点数量控制在 22~38 个，关系数量控制在 26~50 条，确保图谱连通、无孤立节点、无重复实体。
2. 必须包含 1 个中心节点（即本法规/标准本身，type 为 "法规标准"）。
3. 每个节点的 type 只能取以下 7 个中文枚举之一：
   - "法规标准"（本法规及文中引用的上位法/配套标准）
   - "监管机构"（如应急管理部、市场监管总局、生态环境部、县级以上地方人民政府等）
   - "责任主体"（如生产经营单位、主要负责人、监护人、特种作业人员、从业人员等）
   - "重点领域"（如危险化学品、动火作业、特种设备、粉尘防爆、排污许可等）
   - "管控措施"（如安全条件审查、30分钟动火分析、半年应急演练、持证上岗等具体刚性要求）
   - "法律责任"（如罚款区间、责令停产停业、吊销许可证、追究刑事责任等）
   - "核心条款"（文中极具代表性的关键条号，如"第三条"、"5.3.1"、"第二十一条"）
4. 节点 label 简洁规范（2~16个汉字），summary 用一句话（15~45字）说明要点。
5. 边 relation 用简洁中文动词短语（2~6字），如："制定依据"、"主管监管"、"规范主体"、"适用领域"、"核心要求"、"处罚措施"、"规定条款"、"须履行"。
6. 严格输出如下 JSON 格式（不要输出任何 Markdown 解释）：
{
  "nodes": [
    {"id": "n1", "label": "实体名称", "type": "法规标准", "summary": "简要说明"}
  ],
  "edges": [
    {"source": "n1", "target": "n2", "relation": "关系标签"}
  ]
}`

	userPrompt := fmt.Sprintf("法规名称：%s\n文号：%s\n施行日期：%s\n\n--- 法规节选原文 ---\n%s",
		doc.cleanTitle, doc.docCode, doc.effectiveDate, excerpt)

	rawJSON, _, err := s.LLM.ChatJSON(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	})
	if err != nil {
		return GraphResponse{}, err
	}

	var parsed struct {
		Nodes []struct {
			ID      string `json:"id"`
			Label   string `json:"label"`
			Type    string `json:"type"`
			Summary string `json:"summary"`
		} `json:"nodes"`
		Edges []struct {
			Source   string `json:"source"`
			Target   string `json:"target"`
			Relation string `json:"relation"`
		} `json:"edges"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		return GraphResponse{}, fmt.Errorf("解析图谱 JSON 失败: %w", err)
	}
	if len(parsed.Nodes) == 0 {
		return GraphResponse{}, errors.New("模型未抽取出有效实体节点")
	}

	idRemap := make(map[string]string, len(parsed.Nodes))
	labelToID := make(map[string]string, len(parsed.Nodes))
	nodes := make([]Node, 0, len(parsed.Nodes))
	nodeByID := make(map[string]Node, len(parsed.Nodes))

	for i, n := range parsed.Nodes {
		label := strings.TrimSpace(n.Label)
		if label == "" {
			continue
		}
		typ := normalizeNodeType(n.Type)
		normKey := typ + "|" + label
		if existID, ok := labelToID[normKey]; ok {
			idRemap[strings.TrimSpace(n.ID)] = existID
			continue
		}
		nid := fmt.Sprintf("ai:%s:%d", documentID[:minInt(8, len(documentID))], i+1)
		origID := strings.TrimSpace(n.ID)
		if origID != "" {
			idRemap[origID] = nid
		}
		labelToID[normKey] = nid
		nodeDocID := ""
		nodeDocCode := ""
		if typ == TypeLaw && (strings.Contains(label, doc.cleanTitle) || strings.Contains(doc.cleanTitle, label)) {
			nodeDocID = doc.id
			nodeDocCode = doc.docCode
		}
		node := Node{
			ID:         nid,
			Label:      label,
			Type:       typ,
			DocumentID: nodeDocID,
			DocCode:    nodeDocCode,
			Summary:    strings.TrimSpace(n.Summary),
			Source:     "ai",
		}
		nodes = append(nodes, node)
		nodeByID[nid] = node
	}

	edges := make([]Edge, 0, len(parsed.Edges))
	seenEdge := make(map[string]bool)
	for i, e := range parsed.Edges {
		src := resolveRemapped(e.Source, idRemap, nodeByID)
		dst := resolveRemapped(e.Target, idRemap, nodeByID)
		rel := strings.TrimSpace(e.Relation)
		if src == "" || dst == "" || src == dst || rel == "" {
			continue
		}
		ekey := src + "|" + dst + "|" + rel
		if seenEdge[ekey] {
			continue
		}
		seenEdge[ekey] = true
		edges = append(edges, Edge{
			ID:         fmt.Sprintf("ae:%d", i+1),
			Source:     src,
			Target:     dst,
			Relation:   rel,
			DocumentID: documentID,
			Weight:     2,
		})
	}

	nodesBytes, _ := json.Marshal(nodes)
	edgesBytes, _ := json.Marshal(edges)
	_, err = s.DB.Exec(`INSERT INTO kg_document_graphs(document_id, mode, nodes_json, edges_json, updated_at)
		VALUES(?, 'ai', ?, ?, CURRENT_TIMESTAMP)
		ON CONFLICT(document_id) DO UPDATE SET
			mode='ai',
			nodes_json=excluded.nodes_json,
			edges_json=excluded.edges_json,
			updated_at=CURRENT_TIMESTAMP`,
		documentID, string(nodesBytes), string(edgesBytes))
	if err != nil {
		return GraphResponse{}, err
	}

	g := GraphResponse{Nodes: nodes, Edges: edges}
	return finalizeGraph(g, "", 200, "document", documentID, "ai", true), nil
}

func resolveRemapped(raw string, remap map[string]string, valid map[string]Node) string {
	raw = strings.TrimSpace(raw)
	if id, ok := remap[raw]; ok {
		return id
	}
	if _, ok := valid[raw]; ok {
		return raw
	}
	return ""
}

func normalizeNodeType(raw string) string {
	t := strings.TrimSpace(raw)
	switch {
	case strings.Contains(t, "法") || strings.Contains(t, "标") || strings.Contains(t, "规"):
		return TypeLaw
	case strings.Contains(t, "机构") || strings.Contains(t, "部门") || strings.Contains(t, "政府") || strings.Contains(t, "监管"):
		return TypeAuthority
	case strings.Contains(t, "主体") || strings.Contains(t, "人员") || strings.Contains(t, "单位") || strings.Contains(t, "对象"):
		return TypeSubject
	case strings.Contains(t, "领域") || strings.Contains(t, "场景") || strings.Contains(t, "作业") || strings.Contains(t, "行业"):
		return TypeDomain
	case strings.Contains(t, "措施") || strings.Contains(t, "要求") || strings.Contains(t, "管控") || strings.Contains(t, "制度"):
		return TypeMeasure
	case strings.Contains(t, "罚") || strings.Contains(t, "责任") || strings.Contains(t, "后果"):
		return TypePenalty
	case strings.Contains(t, "条"):
		return TypeClause
	default:
		return TypeMeasure
	}
}

func (s *Service) loadPersistedGraph(documentID string) (GraphResponse, bool, error) {
	var nodesRaw, edgesRaw, updatedAt string
	err := s.DB.QueryRow(`SELECT nodes_json, edges_json, COALESCE(updated_at,'') FROM kg_document_graphs WHERE document_id=?`, documentID).
		Scan(&nodesRaw, &edgesRaw, &updatedAt)
	if err == sql.ErrNoRows {
		return GraphResponse{}, false, nil
	}
	if err != nil {
		return GraphResponse{}, false, err
	}
	var nodes []Node
	var edges []Edge
	if err := json.Unmarshal([]byte(nodesRaw), &nodes); err != nil {
		return GraphResponse{}, false, err
	}
	if err := json.Unmarshal([]byte(edgesRaw), &edges); err != nil {
		return GraphResponse{}, false, err
	}
	return GraphResponse{Nodes: nodes, Edges: edges, UpdatedAt: updatedAt}, true, nil
}

func (s *Service) loadAllDocIndex(ctx context.Context) (map[string]docRow, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, title, COALESCE(doc_code,''), COALESCE(effective_date,''), COALESCE(law_status,'active') FROM documents`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]docRow)
	for rows.Next() {
		var d docRow
		if err := rows.Scan(&d.id, &d.title, &d.docCode, &d.effectiveDate, &d.lawStatus); err != nil {
			continue
		}
		d.cleanTitle = cleanDocTitle(d.title)
		out[d.cleanTitle] = d
		short := strings.TrimPrefix(d.cleanTitle, "中华人民共和国")
		if short != "" && short != d.cleanTitle {
			out[short] = d
		}
	}
	return out, rows.Err()
}

func (s *Service) loadDocuments(ctx context.Context, onlyDocID string) ([]docRow, error) {
	query := `SELECT d.id, d.title, COALESCE(d.doc_code,''), COALESCE(d.effective_date,''), COALESCE(d.law_status,'active'),
		(SELECT COUNT(*) FROM chunks c WHERE c.document_id = d.id) AS chunk_count
		FROM documents d`
	args := []any{}
	if onlyDocID != "" {
		query += ` WHERE d.id = ?`
		args = append(args, onlyDocID)
	}
	query += ` ORDER BY d.created_at DESC`

	rows, err := s.DB.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var docs []docRow
	for rows.Next() {
		var d docRow
		if err := rows.Scan(&d.id, &d.title, &d.docCode, &d.effectiveDate, &d.lawStatus, &d.chunkCount); err != nil {
			return nil, err
		}
		d.cleanTitle = cleanDocTitle(d.title)
		docs = append(docs, d)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Sample first 12 + last 4 chunks per document for fast zero-token entity & cross-reference extraction.
	for i := range docs {
		sample, err := s.loadSampleChunks(ctx, docs[i].id)
		if err == nil {
			docs[i].sampleText = sample
		}
	}
	return docs, nil
}

func (s *Service) loadSampleChunks(ctx context.Context, docID string) (string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT content FROM (
		SELECT content, chunk_index FROM chunks WHERE document_id=? ORDER BY chunk_index ASC LIMIT 12
	) UNION ALL SELECT content FROM (
		SELECT content, chunk_index FROM chunks WHERE document_id=? ORDER BY chunk_index DESC LIMIT 4
	)`, docID, docID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var sb strings.Builder
	for rows.Next() {
		var c string
		if err := rows.Scan(&c); err == nil {
			sb.WriteString(c)
			sb.WriteByte('\n')
		}
	}
	return sb.String(), rows.Err()
}

func (s *Service) loadDocumentExcerpt(ctx context.Context, docID string, maxRunes int) (string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT COALESCE(breadcrumb,''), content FROM chunks WHERE document_id=? ORDER BY chunk_index ASC`, docID)
	if err != nil {
		return "", err
	}
	defer rows.Close()

	type rowItem struct {
		bc      string
		content string
	}
	var all []rowItem
	for rows.Next() {
		var it rowItem
		if err := rows.Scan(&it.bc, &it.content); err == nil {
			all = append(all, it)
		}
	}
	if len(all) == 0 {
		return "", nil
	}

	// Select representative chunks: head (general provisions) + evenly spaced middle + tail (legal liability).
	selected := make([]rowItem, 0, 32)
	if len(all) <= 24 {
		selected = all
	} else {
		selected = append(selected, all[:10]...)
		midStart := 10
		midEnd := len(all) - 6
		step := maxInt(1, (midEnd-midStart)/8)
		for i := midStart; i < midEnd && len(selected) < 20; i += step {
			selected = append(selected, all[i])
		}
		selected = append(selected, all[midEnd:]...)
	}

	var sb strings.Builder
	total := 0
	for _, it := range selected {
		block := it.content
		if it.bc != "" {
			block = it.bc + "\n" + block
		}
		rs := []rune(block)
		if total+len(rs) > maxRunes {
			rem := maxRunes - total
			if rem > 100 {
				sb.WriteString(string(rs[:rem]))
			}
			break
		}
		sb.WriteString(block)
		sb.WriteString("\n\n")
		total += len(rs)
	}
	return sb.String(), nil
}

func (s *Service) buildFullRuleGraph(docs []docRow) GraphResponse {
	nodeMap := make(map[string]Node)
	edgeMap := make(map[string]Edge)

	byName := make(map[string]docRow, len(docs)*2)
	for _, d := range docs {
		byName[d.cleanTitle] = d
		short := strings.TrimPrefix(d.cleanTitle, "中华人民共和国")
		if short != "" {
			byName[short] = d
		}
	}

	addNode := func(n Node) {
		if _, exists := nodeMap[n.ID]; !exists {
			nodeMap[n.ID] = n
		}
	}
	addEdge := func(src, dst, rel, docID string) {
		if src == dst || src == "" || dst == "" {
			return
		}
		key := src + "|" + dst + "|" + rel
		if existing, ok := edgeMap[key]; ok {
			existing.Weight++
			edgeMap[key] = existing
			return
		}
		edgeMap[key] = Edge{
			ID:         fmt.Sprintf("e:%d", len(edgeMap)+1),
			Source:     src,
			Target:     dst,
			Relation:   rel,
			DocumentID: docID,
			Weight:     1,
		}
	}

	for _, d := range docs {
		lawNodeID := "law:" + d.id
		summaryParts := []string{}
		if d.docCode != "" {
			summaryParts = append(summaryParts, d.docCode)
		}
		if d.effectiveDate != "" {
			summaryParts = append(summaryParts, "施行："+d.effectiveDate)
		}
		summaryParts = append(summaryParts, fmt.Sprintf("%d 个条文切片", d.chunkCount))
		addNode(Node{
			ID:         lawNodeID,
			Label:      shortLabel(d.cleanTitle),
			Type:       TypeLaw,
			DocumentID: d.id,
			DocCode:    d.docCode,
			Summary:    strings.Join(summaryParts, " · "),
			Source:     "rule",
		})

		hay := d.cleanTitle + " " + d.docCode + "\n" + d.sampleText

		// 1. Cross-law citation edges (e.g. "根据《中华人民共和国安全生产法》制定本条例")
		refs := reBookRef.FindAllStringSubmatch(d.sampleText, 20)
		refCount := 0
		for _, m := range refs {
			if refCount >= 4 {
				break
			}
			refName := strings.TrimSpace(m[1])
			targetDoc, ok := byName[refName]
			if !ok {
				targetDoc, ok = byName[strings.TrimPrefix(refName, "中华人民共和国")]
			}
			if !ok || targetDoc.id == d.id {
				continue
			}
			targetID := "law:" + targetDoc.id
			addNode(Node{
				ID:         targetID,
				Label:      shortLabel(targetDoc.cleanTitle),
				Type:       TypeLaw,
				DocumentID: targetDoc.id,
				DocCode:    targetDoc.docCode,
				Source:     "rule",
			})
			addEdge(lawNodeID, targetID, "制定依据", d.id)
			refCount++
		}

		// 2. Taxonomy entity links (limit per type per law to keep full-KB graph clean & readable)
		typeHits := make(map[string]int)
		for _, pat := range ehsTaxonomy {
			maxPerType := 2
			if pat.typ == TypeDomain {
				maxPerType = 2
			}
			if typeHits[pat.typ] >= maxPerType {
				continue
			}
			matched := false
			for _, kw := range pat.keywords {
				if strings.Contains(hay, kw) {
					matched = true
					break
				}
			}
			if !matched {
				continue
			}
			typeHits[pat.typ]++
			tid := "tax:" + pat.typ + ":" + pat.label
			addNode(Node{
				ID:      tid,
				Label:   pat.label,
				Type:    pat.typ,
				Summary: pat.summary,
				Source:  "rule",
			})
			addEdge(lawNodeID, tid, pat.relation, d.id)
		}
	}

	return mapToGraphResponse(nodeMap, edgeMap)
}

func (s *Service) buildRuleGraphForDocument(ctx context.Context, d docRow, allDocs map[string]docRow) GraphResponse {
	nodeMap := make(map[string]Node)
	edgeMap := make(map[string]Edge)

	lawNodeID := "law:" + d.id
	summaryParts := []string{}
	if d.docCode != "" {
		summaryParts = append(summaryParts, d.docCode)
	}
	if d.effectiveDate != "" {
		summaryParts = append(summaryParts, "施行："+d.effectiveDate)
	}
	summaryParts = append(summaryParts, fmt.Sprintf("%d 个条文切片", d.chunkCount))

	nodeMap[lawNodeID] = Node{
		ID:         lawNodeID,
		Label:      shortLabel(d.cleanTitle),
		Type:       TypeLaw,
		DocumentID: d.id,
		DocCode:    d.docCode,
		Summary:    strings.Join(summaryParts, " · "),
		Source:     "rule",
	}

	addEdge := func(src, dst, rel string) {
		if src == dst {
			return
		}
		key := src + "|" + dst + "|" + rel
		if _, exists := edgeMap[key]; exists {
			return
		}
		edgeMap[key] = Edge{
			ID:         fmt.Sprintf("e:%d", len(edgeMap)+1),
			Source:     src,
			Target:     dst,
			Relation:   rel,
			DocumentID: d.id,
			Weight:     1,
		}
	}

	hay := d.cleanTitle + " " + d.docCode + "\n" + d.sampleText

	// 1. Referenced laws
	refs := reBookRef.FindAllStringSubmatch(d.sampleText, 24)
	for _, m := range refs {
		refName := strings.TrimSpace(m[1])
		if refName == d.cleanTitle || refName == strings.TrimPrefix(d.cleanTitle, "中华人民共和国") {
			continue
		}
		refDoc, found := allDocs[refName]
		if !found {
			refDoc, found = allDocs[strings.TrimPrefix(refName, "中华人民共和国")]
		}
		refID := "ref:" + refName
		refDocID := ""
		refCode := ""
		if found {
			refID = "law:" + refDoc.id
			refDocID = refDoc.id
			refCode = refDoc.docCode
		}
		if _, ok := nodeMap[refID]; !ok {
			nodeMap[refID] = Node{
				ID:         refID,
				Label:      shortLabel(refName),
				Type:       TypeLaw,
				DocumentID: refDocID,
				DocCode:    refCode,
				Summary:    "本法规条文引用的上位法或配套规范",
				Source:     "rule",
			}
		}
		addEdge(lawNodeID, refID, "制定依据")
	}

	// 2. Taxonomy entities matched in this document
	for _, pat := range ehsTaxonomy {
		for _, kw := range pat.keywords {
			if strings.Contains(hay, kw) {
				tid := "tax:" + pat.typ + ":" + pat.label
				nodeMap[tid] = Node{
					ID:      tid,
					Label:   pat.label,
					Type:    pat.typ,
					Summary: pat.summary,
					Source:  "rule",
				}
				addEdge(lawNodeID, tid, pat.relation)
				break
			}
		}
	}

	// 3. Extract distinct chapter / top clause nodes from chunks breadcrumbs (up to 10)
	rows, err := s.DB.QueryContext(ctx, `SELECT DISTINCT COALESCE(breadcrumb,''), COALESCE(clause_id,'') FROM chunks WHERE document_id=? ORDER BY chunk_index ASC LIMIT 80`, d.id)
	if err == nil {
		defer rows.Close()
		seenChap := make(map[string]bool)
		chapCount := 0
		for rows.Next() && chapCount < 10 {
			var bc, cid string
			if err := rows.Scan(&bc, &cid); err != nil {
				continue
			}
			chap := extractChapterFromBreadcrumb(bc)
			if chap == "" {
				chap = cid
			}
			if chap == "" || seenChap[chap] {
				continue
			}
			seenChap[chap] = true
			chapCount++
			nid := fmt.Sprintf("ch:%s:%d", d.id[:minInt(8, len(d.id))], chapCount)
			nodeMap[nid] = Node{
				ID:         nid,
				Label:      chap,
				Type:       TypeClause,
				DocumentID: d.id,
				Summary:    bc,
				Source:     "rule",
			}
			addEdge(lawNodeID, nid, "包含章节")
		}
	}

	return mapToGraphResponse(nodeMap, edgeMap)
}

func extractChapterFromBreadcrumb(bc string) string {
	bc = strings.Trim(strings.TrimSpace(bc), "[]")
	if bc == "" {
		return ""
	}
	parts := strings.Split(bc, ">")
	for _, p := range parts {
		t := strings.TrimSpace(p)
		if reChapterPrefix.MatchString(t) {
			return t
		}
	}
	if len(parts) >= 2 {
		return strings.TrimSpace(parts[1])
	}
	return ""
}

func mapToGraphResponse(nodeMap map[string]Node, edgeMap map[string]Edge) GraphResponse {
	nodes := make([]Node, 0, len(nodeMap))
	for _, n := range nodeMap {
		nodes = append(nodes, n)
	}
	edges := make([]Edge, 0, len(edgeMap))
	for _, e := range edgeMap {
		edges = append(edges, e)
	}
	return GraphResponse{Nodes: nodes, Edges: edges}
}

func finalizeGraph(g GraphResponse, query string, maxNodes int, scope, docID, mode string, hasAI bool) GraphResponse {
	// Compute degrees
	deg := make(map[string]int, len(g.Nodes))
	for _, e := range g.Edges {
		deg[e.Source]++
		deg[e.Target]++
	}
	for i := range g.Nodes {
		g.Nodes[i].Degree = deg[g.Nodes[i].ID]
	}

	// Optional keyword focus filter (keep matching nodes + their 1-hop neighbors)
	q := strings.ToLower(strings.TrimSpace(query))
	if q != "" {
		keep := make(map[string]bool)
		for _, n := range g.Nodes {
			if strings.Contains(strings.ToLower(n.Label+" "+n.Summary+" "+n.DocCode+" "+n.Type), q) {
				keep[n.ID] = true
			}
		}
		neighbors := make(map[string]bool)
		for _, e := range g.Edges {
			if keep[e.Source] {
				neighbors[e.Target] = true
			}
			if keep[e.Target] {
				neighbors[e.Source] = true
			}
		}
		for id := range neighbors {
			keep[id] = true
		}
		var fn []Node
		for _, n := range g.Nodes {
			if keep[n.ID] {
				fn = append(fn, n)
			}
		}
		g.Nodes = fn
	}

	// Rank & cap nodes if exceeding maxNodes (keep highest-degree hubs & key laws)
	sort.Slice(g.Nodes, func(i, j int) bool {
		if g.Nodes[i].Degree != g.Nodes[j].Degree {
			return g.Nodes[i].Degree > g.Nodes[j].Degree
		}
		return g.Nodes[i].Label < g.Nodes[j].Label
	})
	if maxNodes > 0 && len(g.Nodes) > maxNodes {
		g.Nodes = g.Nodes[:maxNodes]
	}

	kept := make(map[string]bool, len(g.Nodes))
	for _, n := range g.Nodes {
		kept[n.ID] = true
	}
	filteredEdges := make([]Edge, 0, len(g.Edges))
	newDeg := make(map[string]int, len(g.Nodes))
	for _, e := range g.Edges {
		if kept[e.Source] && kept[e.Target] {
			filteredEdges = append(filteredEdges, e)
			newDeg[e.Source]++
			newDeg[e.Target]++
		}
	}
	for i := range g.Nodes {
		g.Nodes[i].Degree = newDeg[g.Nodes[i].ID]
	}
	g.Edges = filteredEdges

	typeCounts := make(map[string]int)
	for _, n := range g.Nodes {
		typeCounts[n.Type]++
	}
	stats := make([]TypeStat, 0, len(typeCounts))
	for t, c := range typeCounts {
		stats = append(stats, TypeStat{Type: t, Count: c})
	}
	sort.Slice(stats, func(i, j int) bool {
		if stats[i].Count != stats[j].Count {
			return stats[i].Count > stats[j].Count
		}
		return stats[i].Type < stats[j].Type
	})

	g.Scope = scope
	g.DocumentID = docID
	g.Mode = mode
	g.HasAIGraph = hasAI
	g.TypeStats = stats
	g.EntityCount = len(g.Nodes)
	g.EdgeCount = len(g.Edges)
	return g
}

func shortLabel(title string) string {
	t := strings.TrimPrefix(strings.TrimSpace(title), "中华人民共和国")
	rs := []rune(t)
	if len(rs) > 18 {
		return string(rs[:18]) + "…"
	}
	if t == "" {
		return title
	}
	return t
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}
