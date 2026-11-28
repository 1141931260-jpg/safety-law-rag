package rag

import (
	"context"
	"database/sql"
	"encoding/json"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/embedding"
	"safety-law-rag/backend/internal/llm"
	"safety-law-rag/backend/internal/rerank"
	"safety-law-rag/backend/internal/vectordb"
)

var (
	uuidFilenamePrefix = regexp.MustCompile(`^[0-9a-fA-F-]{36}_`)
	reArticleLookup    = regexp.MustCompile(`第[一二三四五六七八九十百千万零〇\d]+条`)
	reGBClauseLookup   = regexp.MustCompile(`\b([1-9]\d?\.\d{1,2}(?:\.\d{1,2}){0,2})\b`)
	reWhitespace       = regexp.MustCompile(`\s+`)
)

type Citation struct {
	DocumentID     string  `json:"document_id"`
	Title          string  `json:"title"`
	DocCode        string  `json:"doc_code,omitempty"`
	ClauseID       string  `json:"clause_id,omitempty"`
	Breadcrumb     string  `json:"breadcrumb,omitempty"`
	EffectiveDate  string  `json:"effective_date,omitempty"`
	LawStatus      string  `json:"law_status,omitempty"`
	Page           int     `json:"page"`
	ChunkID        string  `json:"chunk_id"`
	ChunkIndex     int     `json:"chunk_index"`
	Content        string  `json:"content,omitempty"`
	ContentPreview string  `json:"content_preview"`
	Score          float64 `json:"score,omitempty"`
	DenseScore     float64 `json:"dense_score,omitempty"`
	BM25Score      float64 `json:"bm25_score,omitempty"`
	RRFScore       float64 `json:"rrf_score,omitempty"`
	RerankScore    float64 `json:"rerank_score,omitempty"`
	ScoreSource    string  `json:"score_source,omitempty"`
}

type AskResult struct {
	ConversationID string
	Answer         string
	Citations      []Citation
	Trace          RetrievalTrace
	Verification   VerificationResult
}

type Service struct {
	DB       *sql.DB
	Config   config.Config
	Embedder embedding.Client
	LLM      llm.Client
	VectorDB *vectordb.Qdrant
	Reranker rerank.Client
	bm25     *bm25Index
}

func NewService(database *sql.DB, cfg config.Config, embedder embedding.Client, llmClient llm.Client, vectorDB *vectordb.Qdrant) *Service {
	return &Service{
		DB:       database,
		Config:   cfg,
		Embedder: embedder,
		LLM:      llmClient,
		VectorDB: vectorDB,
		Reranker: rerank.NewHTTPClient(cfg.RerankBaseURL, cfg.RerankAPIKey, cfg.RerankModel),
		bm25:     newBM25Index(),
	}
}

func (s *Service) SetReranker(r rerank.Client) {
	s.Reranker = r
}

func (s *Service) InvalidateIndex() {
	if s.bm25 != nil {
		s.bm25.Invalidate()
	}
}

func (s *Service) Ask(ctx context.Context, conversationID, question string) (AskResult, error) {
	conversationID, err := s.ensureConversation(conversationID, question)
	if err != nil {
		return AskResult{}, err
	}
	analysis := s.analyzeQuestion(conversationID, question)
	_ = s.saveMessage(conversationID, "user", question, nil, nil, nil)

	chunks, citations, trace, err := s.retrieve(ctx, analysis)
	if err != nil {
		return AskResult{ConversationID: conversationID, Trace: trace}, err
	}

	if trace.Rejected {
		verification := VerifyAnswer(RefusalAnswer, citations, true)
		_ = s.saveMessage(conversationID, "assistant", RefusalAnswer, citations, &trace, &verification)
		return AskResult{
			ConversationID: conversationID,
			Answer:         RefusalAnswer,
			Citations:      citations,
			Trace:          trace,
			Verification:   verification,
		}, nil
	}

	answer, err := s.LLM.Chat(ctx, []llm.Message{{Role: "user", Content: BuildPrompt(analysis, chunks)}})
	if err != nil {
		return AskResult{ConversationID: conversationID, Trace: trace}, err
	}
	verification := VerifyAnswer(answer, citations, false)
	_ = s.saveMessage(conversationID, "assistant", answer, citations, &trace, &verification)
	return AskResult{
		ConversationID: conversationID,
		Answer:         answer,
		Citations:      citations,
		Trace:          trace,
		Verification:   verification,
	}, nil
}

func (s *Service) AskStream(ctx context.Context, conversationID, question string, onToken func(string) error) (AskResult, error) {
	conversationID, err := s.ensureConversation(conversationID, question)
	if err != nil {
		return AskResult{}, err
	}
	analysis := s.analyzeQuestion(conversationID, question)
	_ = s.saveMessage(conversationID, "user", question, nil, nil, nil)

	chunks, citations, trace, err := s.retrieve(ctx, analysis)
	if err != nil {
		return AskResult{ConversationID: conversationID, Trace: trace}, err
	}

	if trace.Rejected {
		if err := onToken(RefusalAnswer); err != nil {
			return AskResult{ConversationID: conversationID, Trace: trace}, err
		}
		verification := VerifyAnswer(RefusalAnswer, citations, true)
		_ = s.saveMessage(conversationID, "assistant", RefusalAnswer, citations, &trace, &verification)
		return AskResult{
			ConversationID: conversationID,
			Answer:         RefusalAnswer,
			Citations:      citations,
			Trace:          trace,
			Verification:   verification,
		}, nil
	}

	var answer strings.Builder
	err = s.LLM.ChatStream(ctx, []llm.Message{{Role: "user", Content: BuildPrompt(analysis, chunks)}}, func(token string) error {
		answer.WriteString(token)
		return onToken(token)
	})
	if err != nil {
		return AskResult{ConversationID: conversationID, Trace: trace}, err
	}
	finalAnswer := answer.String()
	verification := VerifyAnswer(finalAnswer, citations, false)
	_ = s.saveMessage(conversationID, "assistant", finalAnswer, citations, &trace, &verification)
	return AskResult{
		ConversationID: conversationID,
		Answer:         finalAnswer,
		Citations:      citations,
		Trace:          trace,
		Verification:   verification,
	}, nil
}

func citationContentKey(c db.Chunk) string {
	text := reWhitespace.ReplaceAllString(c.Content, "")
	rs := []rune(text)
	if len(rs) > 120 {
		text = string(rs[:120])
	}
	return c.DocumentID + "|" + text
}

func extractArticleNo(question string) string {
	if match := reArticleLookup.FindString(question); match != "" {
		return strings.TrimSpace(match)
	}
	if match := reGBClauseLookup.FindStringSubmatch(question); len(match) > 1 {
		return strings.TrimSpace(match[1])
	}
	return ""
}

func (s *Service) matchDocumentTitle(question string) string {
	rows, err := s.DB.Query(`SELECT title, file_path, COALESCE(doc_code,'') FROM documents ORDER BY created_at DESC`)
	if err != nil {
		return ""
	}
	defer rows.Close()

	lowerQ := strings.ToLower(question)
	for rows.Next() {
		var title, filePath, docCode string
		if err := rows.Scan(&title, &filePath, &docCode); err != nil {
			continue
		}
		if docCode != "" && strings.Contains(lowerQ, strings.ToLower(docCode)) {
			return docCode
		}
		recovered := recoverTitle(title, filePath)
		clean := strings.TrimSuffix(recovered, filepath.Ext(recovered))
		if clean != "" && strings.Contains(question, clean) {
			return clean
		}
	}
	return ""
}

func recoverTitle(title, filePath string) string {
	if !strings.Contains(title, "???") {
		return title
	}
	base := filepath.Base(filePath)
	if base == "." || base == string(filepath.Separator) {
		return title
	}
	return uuidFilenamePrefix.ReplaceAllString(base, "")
}

func (s *Service) ensureConversation(id, question string) (string, error) {
	if id != "" {
		return id, nil
	}
	id = uuid.NewString()
	title := question
	if len([]rune(title)) > 40 {
		title = string([]rune(title)[:40])
	}
	_, err := s.DB.Exec(`INSERT INTO conversations(id,title) VALUES(?,?)`, id, title)
	return id, err
}

func (s *Service) saveMessage(conversationID, role, content string, citations any, trace *RetrievalTrace, verification *VerificationResult) error {
	var c, a, v string
	if citations != nil {
		b, _ := json.Marshal(citations)
		c = string(b)
	}
	if trace != nil {
		b, _ := json.Marshal(trace)
		a = string(b)
	}
	if verification != nil {
		b, _ := json.Marshal(verification)
		v = string(b)
	}
	_, err := s.DB.Exec(`INSERT INTO messages(id,conversation_id,role,content,citations,analysis_json,verification_json) VALUES(?,?,?,?,?,?,?)`,
		uuid.NewString(), conversationID, role, content, c, a, v)
	return err
}
