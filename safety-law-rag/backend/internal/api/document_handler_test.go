package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/vectordb"
)

type toggleEmbedder struct {
	fail bool
}

func (e *toggleEmbedder) Embed(context.Context, string) ([]float32, error) {
	if e.fail {
		return nil, errors.New("upstream embedding outage")
	}
	return []float32{0.1, 0.2, 0.3}, nil
}

func TestAtomicReindexPreservesOldChunksOnFailureAndUpdatesMetadata(t *testing.T) {
	var payloadUpdated bool
	qdrantSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/collections/test/points/payload" {
			payloadUpdated = true
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}))
	defer qdrantSrv.Close()

	tmpDir := t.TempDir()
	database, err := db.Open(filepath.Join(tmpDir, "doc.db"))
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}

	cfg := config.Config{
		UploadDir:    tmpDir,
		ChunkSize:    1000,
		ChunkOverlap: 150,
		RagTopK:      5,
	}
	embedder := &toggleEmbedder{}
	ragSvc := rag.NewService(database, cfg, embedder, stubLLM{}, vectordb.NewQdrant(qdrantSrv.URL, "test", 3))
	dh := NewDocumentHandler(cfg, database, ragSvc)

	filePath := filepath.Join(tmpDir, "doc-1_law.md")
	content := "第一章 总则\n第一条 安全生产坚持安全第一。\n第二条 生产经营单位应当遵守本法。"
	if err := os.WriteFile(filePath, []byte(content), 0644); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}
	_, err = database.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,law_status) VALUES('doc-1','law.md',?,'md','uploaded','GB 30871-2022','active')`, filePath)
	if err != nil {
		t.Fatalf("insert doc error = %v", err)
	}

	// 1. Initial index succeeds
	status, err := dh.indexDocument(context.Background(), "doc-1")
	if err != nil || status != "indexed" {
		t.Fatalf("initial indexDocument = (%q, %v), want (indexed, nil)", status, err)
	}
	var chunkCountBefore int
	_ = database.QueryRow(`SELECT COUNT(*) FROM chunks WHERE document_id='doc-1'`).Scan(&chunkCountBefore)
	if chunkCountBefore != 2 {
		t.Fatalf("chunkCountBefore = %d, want 2", chunkCountBefore)
	}

	// 2. Subsequent re-index fails during embedding -> old chunks & indexed status MUST stay intact!
	embedder.fail = true
	status, err = dh.indexDocument(context.Background(), "doc-1")
	if err == nil {
		t.Fatal("expected embedding error during failed re-index")
	}
	if status != "indexed" {
		t.Fatalf("status after failed re-index = %q, want indexed (preserved)", status)
	}
	var chunkCountAfter int
	_ = database.QueryRow(`SELECT COUNT(*) FROM chunks WHERE document_id='doc-1'`).Scan(&chunkCountAfter)
	if chunkCountAfter != chunkCountBefore {
		t.Fatalf("old chunks lost on failed re-index: got %d, want %d", chunkCountAfter, chunkCountBefore)
	}

	// 3. UpdateMetadata updates SQLite and syncs Qdrant payload
	app := fiber.New()
	app.Put("/api/documents/:id/metadata", dh.UpdateMetadata)
	body, _ := json.Marshal(map[string]string{
		"doc_code":       "GB 30871-2014",
		"effective_date": "2015-06-01",
		"law_status":     "abolished",
	})
	req := httptest.NewRequest(http.MethodPut, "/api/documents/doc-1/metadata", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("UpdateMetadata app.Test error = %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("UpdateMetadata status = %d, want 200", resp.StatusCode)
	}
	var lawStatus string
	_ = database.QueryRow(`SELECT law_status FROM documents WHERE id='doc-1'`).Scan(&lawStatus)
	if lawStatus != "abolished" || !payloadUpdated {
		t.Fatalf("expected law_status=abolished and qdrant payload sync, got status=%q synced=%v", lawStatus, payloadUpdated)
	}
}
