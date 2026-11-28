package rag

import (
	"database/sql"
	"regexp"
	"strings"
)

const (
	IntentArticleLookup        = "article_lookup"
	IntentPenaltyLookup        = "penalty_lookup"
	IntentResponsibilityLookup = "responsibility_lookup"
	IntentComplianceJudgement  = "compliance_judgement"
	IntentProcedureChecklist   = "procedure_checklist"
	IntentComparison           = "comparison"
	IntentGeneral              = "general"
)

type QueryAnalysis struct {
	Intent            string   `json:"intent"`
	IntentLabel       string   `json:"intent_label"`
	OriginalQuestion  string   `json:"original_question"`
	RewrittenQuestion string   `json:"rewritten_question"`
	ArticleNo         string   `json:"article_no,omitempty"`
	DocumentHint      string   `json:"document_hint,omitempty"`
	SubjectHint       string   `json:"subject_hint,omitempty"`
	IncludeAbolished  bool     `json:"include_abolished,omitempty"`
	Signals           []string `json:"signals,omitempty"`
}

type RetrievalTrace struct {
	Query            QueryAnalysis `json:"query"`
	ExactCount       int           `json:"exact_count"`
	BM25Count        int           `json:"bm25_count"`
	VectorCount      int           `json:"vector_count"`
	FinalCount       int           `json:"final_count"`
	RerankUsed       bool          `json:"rerank_used"`
	RerankModel      string        `json:"rerank_model,omitempty"`
	TopScore         float64       `json:"top_score,omitempty"`
	TopDenseScore    float64       `json:"top_dense_score,omitempty"`
	TopBM25Score     float64       `json:"top_bm25_score,omitempty"`
	TopRerankScore   float64       `json:"top_rerank_score,omitempty"`
	IncludeAbolished bool          `json:"include_abolished,omitempty"`
	VectorDegraded   bool          `json:"vector_degraded,omitempty"`
	Rejected         bool          `json:"rejected"`
	RejectReason     string        `json:"reject_reason,omitempty"`
}

func (s *Service) analyzeQuestion(conversationID, question string) QueryAnalysis {
	rewritten := s.rewriteFollowup(conversationID, question)
	article := extractArticleNo(rewritten)
	intent, signals := classifyIntent(rewritten, article)
	includeAbolished := shouldIncludeAbolished(rewritten, intent)
	if includeAbolished {
		signals = append(signals, "include_abolished")
	}
	return QueryAnalysis{
		Intent:            intent,
		IntentLabel:       intentLabel(intent),
		OriginalQuestion:  strings.TrimSpace(question),
		RewrittenQuestion: rewritten,
		ArticleNo:         article,
		DocumentHint:      s.matchDocumentTitle(rewritten),
		SubjectHint:       detectSubjectHint(rewritten),
		IncludeAbolished:  includeAbolished,
		Signals:           signals,
	}
}

func shouldIncludeAbolished(question, intent string) bool {
	if intent == IntentComparison {
		return true
	}
	return containsAny(question, []string{"旧版", "废止", "作废", "修订前", "历史版本", "2014版", "2014年", "老标准"})
}

func (s *Service) rewriteFollowup(conversationID, question string) string {
	question = strings.TrimSpace(question)
	if conversationID == "" || question == "" || !looksLikeFollowup(question) {
		return question
	}
	lastUser := s.lastUserQuestion(conversationID)
	if lastUser == "" {
		return question
	}
	return strings.TrimSpace(lastUser) + "\n追问：" + question
}

func (s *Service) lastUserQuestion(conversationID string) string {
	var content string
	err := s.DB.QueryRow(`SELECT content FROM messages WHERE conversation_id=? AND role='user' ORDER BY created_at DESC,id DESC LIMIT 1`, conversationID).
		Scan(&content)
	if err == sql.ErrNoRows || err != nil {
		return ""
	}
	return content
}

func looksLikeFollowup(question string) bool {
	if len([]rune(question)) > 60 {
		return false
	}
	return containsAny(question, []string{
		"这个", "这条", "该条", "上述", "上面", "前面", "刚才", "它", "其",
		"那", "那么", "这种", "这里", "怎么办", "怎么做", "要怎么", "如何处理",
	})
}

func classifyIntent(question, article string) (string, []string) {
	signals := []string{}
	lower := strings.ToLower(question)
	add := func(signal string) {
		signals = append(signals, signal)
	}

	if containsAny(lower, []string{"比较", "区别", "差异", "不同", "异同", "对比"}) {
		add("comparison_keyword")
		return IntentComparison, signals
	}
	if containsAny(lower, []string{"罚", "处罚", "罚款", "违法", "法律责任", "停产", "停业", "吊销", "没收", "拘留"}) {
		add("penalty_keyword")
		return IntentPenaltyLookup, signals
	}
	if containsAny(lower, []string{"是否合规", "合不合规", "有没有风险", "能不能", "是否可以", "违规吗", "合法吗", "判断"}) {
		add("compliance_keyword")
		return IntentComplianceJudgement, signals
	}
	if containsAny(lower, []string{"整改", "怎么做", "如何处理", "流程", "步骤", "清单", "报备", "报告", "检查", "排查"}) {
		add("procedure_keyword")
		return IntentProcedureChecklist, signals
	}
	if containsAny(lower, []string{"职责", "责任", "义务", "权利", "应当", "需要做什么", "负责什么"}) {
		add("responsibility_keyword")
		return IntentResponsibilityLookup, signals
	}
	if article != "" {
		add("article_number")
		return IntentArticleLookup, signals
	}
	return IntentGeneral, signals
}

func intentLabel(intent string) string {
	switch intent {
	case IntentArticleLookup:
		return "条文查询"
	case IntentPenaltyLookup:
		return "处罚后果查询"
	case IntentResponsibilityLookup:
		return "职责义务查询"
	case IntentComplianceJudgement:
		return "合规判断"
	case IntentProcedureChecklist:
		return "流程清单"
	case IntentComparison:
		return "法规对比"
	default:
		return "一般问答"
	}
}

func detectSubjectHint(question string) string {
	subjects := []string{
		"主要负责人", "生产经营单位", "从业人员", "安全生产管理人员", "特种设备",
		"危险化学品", "动火作业", "受限空间", "建设工程", "消防", "事故报告", "隐患排查", "应急救援",
	}
	for _, subject := range subjects {
		if strings.Contains(question, subject) {
			return subject
		}
	}
	return ""
}

func containsAny(text string, words []string) bool {
	for _, word := range words {
		if strings.Contains(text, word) {
			return true
		}
	}
	return false
}

func normalizeForSearch(text string) string {
	text = regexp.MustCompile(`\s+`).ReplaceAllString(strings.TrimSpace(text), " ")
	return text
}
