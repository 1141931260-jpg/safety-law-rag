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
	"safety-law-rag/backend/internal/vectordb"
)

var uuidFilenamePrefix = regexp.MustCompile(`^[0-9a-fA-F-]{36}_`)

type Citation struct {
	DocumentID     string  `json:"document_id"`
	Title          string  `json:"title"`
	Page           int     `json:"page"`
	ChunkID        string  `json:"chunk_id"`
	ChunkIndex     int     `json:"chunk_index"`
	ContentPreview string  `json:"content_preview"`
	Score          float64 `json:"score,omitempty"`
}

type Service struct {
	DB       *sql.DB
	Config   config.Config
	Embedder embedding.Client
	LLM      llm.Client
	VectorDB *vectordb.Qdrant
}

func NewService(database *sql.DB, cfg config.Config, embedder embedding.Client, llmClient llm.Client, vectorDB *vectordb.Qdrant) *Service {
	return &Service{DB: database, Config: cfg, Embedder: embedder, LLM: llmClient, VectorDB: vectorDB}
}

func (s *Service) Ask(ctx context.Context, conversationID, question string) (string, []Citation, string, error) {
	conversationID, err := s.ensureConversation(conversationID, question)
	if err != nil {
		return "", nil, "", err
	}
	_ = s.saveMessage(conversationID, "user", question, nil)

	chunks, citations, err := s.retrieve(ctx, question)
	if err != nil {
		return "", nil, conversationID, err
	}

	answer, err := s.LLM.Chat(ctx, []llm.Message{{Role: "user", Content: BuildPrompt(question, chunks)}})
	if err != nil {
		return "", nil, conversationID, err
	}
	_ = s.saveMessage(conversationID, "assistant", answer, citations)
	return answer, citations, conversationID, nil
}

func (s *Service) AskStream(ctx context.Context, conversationID, question string, onToken func(string) error) ([]Citation, string, error) {
	conversationID, err := s.ensureConversation(conversationID, question)
	if err != nil {
		return nil, "", err
	}
	_ = s.saveMessage(conversationID, "user", question, nil)

	chunks, citations, err := s.retrieve(ctx, question)
	if err != nil {
		return nil, conversationID, err
	}

	var answer strings.Builder
	err = s.LLM.ChatStream(ctx, []llm.Message{{Role: "user", Content: BuildPrompt(question, chunks)}}, func(token string) error {
		answer.WriteString(token)
		return onToken(token)
	})
	if err != nil {
		return nil, conversationID, err
	}
	_ = s.saveMessage(conversationID, "assistant", answer.String(), citations)
	return citations, conversationID, nil
}

func (s *Service) retrieve(ctx context.Context, question string) ([]db.Chunk, []Citation, error) {
	vector, err := s.Embedder.Embed(ctx, question)
	if err != nil {
		return nil, nil, err
	}
	results, err := s.VectorDB.Search(ctx, vector, s.Config.RagTopK)
	if err != nil {
		return nil, nil, err
	}
	chunks := make([]db.Chunk, 0, len(results))
	citations := make([]Citation, 0, len(results))
	for _, r := range results {
		var c db.Chunk
		var filePath string
		err := s.DB.QueryRow(`SELECT c.id,c.document_id,c.content,c.page,c.chunk_index,c.metadata,d.title,d.file_path
			FROM chunks c JOIN documents d ON d.id=c.document_id WHERE c.id=?`, r.ChunkID).
			Scan(&c.ID, &c.DocumentID, &c.Content, &c.Page, &c.ChunkIndex, &c.Metadata, &c.Title, &filePath)
		if err != nil {
			continue
		}
		c.Title = recoverTitle(c.Title, filePath)
		chunks = append(chunks, c)
		preview := []rune(c.Content)
		if len(preview) > 220 {
			preview = preview[:220]
		}
		citations = append(citations, Citation{
			DocumentID: c.DocumentID, Title: c.Title, Page: c.Page, ChunkID: c.ID,
			ChunkIndex: c.ChunkIndex, ContentPreview: string(preview), Score: r.Score,
		})
	}
	return chunks, citations, nil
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

func (s *Service) saveMessage(conversationID, role, content string, citations any) error {
	var c string
	if citations != nil {
		b, _ := json.Marshal(citations)
		c = string(b)
	}
	_, err := s.DB.Exec(`INSERT INTO messages(id,conversation_id,role,content,citations) VALUES(?,?,?,?,?)`,
		uuid.NewString(), conversationID, role, content, c)
	return err
}
