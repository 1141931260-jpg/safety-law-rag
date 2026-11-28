package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/llm"
	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/vectordb"
)

type stubEmbedder struct{}

func (stubEmbedder) Embed(context.Context, string) ([]float32, error) {
	return []float32{0.1, 0.2, 0.3}, nil
}

type stubLLM struct {
	tokens []string
}

func (s stubLLM) Chat(context.Context, []llm.Message) (string, error) {
	return strings.Join(s.tokens, ""), nil
}

func (s stubLLM) ChatStream(_ context.Context, _ []llm.Message, onToken func(string) error) error {
	for _, tok := range s.tokens {
		if err := onToken(tok); err != nil {
			return err
		}
	}
	return nil
}

func TestChatStreamPreservesNewlinesAndPercentQuery(t *testing.T) {
	qdrantSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"result":[{"score":0.88,"payload":{"chunk_id":"c1","document_id":"d1"}}]}`))
	}))
	defer qdrantSrv.Close()

	database, err := db.Open(filepath.Join(t.TempDir(), "chat.db"))
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}
	_, _ = database.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,law_status) VALUES('d1','GB 30871-2022.md','/tmp/a.md','md','indexed','GB 30871-2022','active')`)
	_, _ = database.Exec(`INSERT INTO chunks(id,document_id,content,page,chunk_index,clause_id,breadcrumb,metadata) VALUES('c1','d1','5.3.2 动火分析气体浓度不得超过0.5%。',0,0,'5.3.2','[GB 30871-2022 > 5.3.2]','{}')`)

	cfg := config.Config{RagTopK: 5, RagCandidateK: 20, RagMinVectorScore: 0.42, RagMinBM25Score: 2.0}
	qdrant := vectordb.NewQdrant(qdrantSrv.URL, "test_collection", 3)
	ragSvc := rag.NewService(database, cfg, stubEmbedder{}, stubLLM{
		tokens: []string{"结论：\n", "1. 浓度应低于 0.5% [1]\n\n", "2. 需持证上岗 [1]"},
	}, qdrant)

	app := fiber.New()
	ch := NewChatHandler(ragSvc, database)
	app.Get("/api/chat/stream", ch.Stream)

	question := "动火分析气体浓度不得超过0.5%吗？"
	req := httptest.NewRequest(http.MethodGet, "/api/chat/stream?question="+url.QueryEscape(question), nil)
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("app.Test() error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}

	bodyBytes, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("ReadAll() error = %v", err)
	}
	frames := strings.Split(strings.TrimSpace(string(bodyBytes)), "\n\n")
	var assembled strings.Builder
	var sawDone, sawVerification bool
	var savedQuestion string
	for _, frame := range frames {
		lines := strings.Split(frame, "\n")
		if len(lines) != 2 {
			t.Fatalf("invalid SSE frame (expected 2 lines): %q", frame)
		}
		eventName := strings.TrimPrefix(lines[0], "event: ")
		rawData := strings.TrimPrefix(lines[1], "data: ")
		switch eventName {
		case "token":
			var payload struct {
				Delta string `json:"delta"`
			}
			if err := json.Unmarshal([]byte(rawData), &payload); err != nil {
				t.Fatalf("invalid token JSON %q: %v", rawData, err)
			}
			assembled.WriteString(payload.Delta)
		case "analysis":
			var trace rag.RetrievalTrace
			if err := json.Unmarshal([]byte(rawData), &trace); err != nil {
				t.Fatalf("invalid analysis JSON %q: %v", rawData, err)
			}
			savedQuestion = trace.Query.OriginalQuestion
		case "verification":
			var ver rag.VerificationResult
			if err := json.Unmarshal([]byte(rawData), &ver); err != nil {
				t.Fatalf("invalid verification JSON %q: %v", rawData, err)
			}
			if !ver.Verified {
				t.Fatalf("expected verified=true, got %+v", ver)
			}
			sawVerification = true
		case "done":
			sawDone = true
		}
	}

	if !sawDone || !sawVerification {
		t.Fatalf("expected done and verification events, body = %q", string(bodyBytes))
	}
	wantAnswer := "结论：\n1. 浓度应低于 0.5% [1]\n\n2. 需持证上岗 [1]"
	if assembled.String() != wantAnswer {
		t.Fatalf("assembled answer = %q, want %q", assembled.String(), wantAnswer)
	}
	if savedQuestion != question {
		t.Fatalf("savedQuestion = %q, want %q", savedQuestion, question)
	}
}
