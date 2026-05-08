package api

import (
	"database/sql"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/ingest"
	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/vectordb"
)

var uuidFilenamePrefix = regexp.MustCompile(`^[0-9a-fA-F-]{36}_`)

type DocumentHandler struct {
	Config config.Config
	DB     *sql.DB
	Rag    *rag.Service
}

func NewDocumentHandler(cfg config.Config, database *sql.DB, ragService *rag.Service) *DocumentHandler {
	return &DocumentHandler{Config: cfg, DB: database, Rag: ragService}
}

func (h *DocumentHandler) Upload(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "file is required")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(fh.Filename), "."))
	if ext == "pdf" {
		return fiber.NewError(400, "PDF parsing is not implemented yet")
	}
	if ext != "txt" && ext != "md" {
		return fiber.NewError(400, "only txt/md files are supported")
	}

	id := uuid.NewString()
	filename := id + "_" + filepath.Base(fh.Filename)
	path := filepath.Join(h.Config.UploadDir, filename)
	if err := c.SaveFile(fh, path); err != nil {
		return err
	}
	_, err = h.DB.Exec(`INSERT INTO documents(id,title,file_path,file_type,status) VALUES(?,?,?,?,?)`, id, fh.Filename, path, ext, "uploaded")
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"id": id, "title": fh.Filename, "file_type": ext, "status": "uploaded"})
}

func (h *DocumentHandler) List(c *fiber.Ctx) error {
	rows, err := h.DB.Query(`SELECT id,title,file_path,file_type,status,created_at FROM documents ORDER BY created_at DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	var docs []fiber.Map
	for rows.Next() {
		var id, title, path, typ, status, created string
		if err := rows.Scan(&id, &title, &path, &typ, &status, &created); err != nil {
			return err
		}
		title = recoverTitle(title, path)
		docs = append(docs, fiber.Map{"id": id, "title": title, "file_type": typ, "status": status, "created_at": created})
	}
	return c.JSON(docs)
}

func (h *DocumentHandler) Ingest(c *fiber.Ctx) error {
	id := c.Params("id")
	var title, path string
	if err := h.DB.QueryRow(`SELECT title,file_path FROM documents WHERE id=?`, id).Scan(&title, &path); err != nil {
		return fiber.NewError(404, "document not found")
	}
	title = recoverTitle(title, path)
	_, _ = h.DB.Exec(`UPDATE documents SET status='indexing' WHERE id=?`, id)
	text, err := ingest.ParseFile(path)
	if err != nil {
		_, _ = h.DB.Exec(`UPDATE documents SET status='failed' WHERE id=?`, id)
		return err
	}
	chunks := ingest.SplitText(text, h.Config.ChunkSize, h.Config.ChunkOverlap)
	points := make([]vectordb.Point, 0, len(chunks))
	for _, ch := range chunks {
		chunkID := uuid.NewString()
		_, err := h.DB.Exec(`INSERT INTO chunks(id,document_id,content,page,chunk_index,metadata) VALUES(?,?,?,?,?,?)`,
			chunkID, id, ch.Content, ch.Page, ch.ChunkIndex, "{}")
		if err != nil {
			h.fail(id)
			return err
		}
		vec, err := h.Rag.Embedder.Embed(c.UserContext(), ch.Content)
		if err != nil {
			h.fail(id)
			return err
		}
		points = append(points, vectordb.Point{ID: chunkID, Vector: vec, Payload: map[string]interface{}{
			"chunk_id": chunkID, "document_id": id, "title": title, "page": ch.Page, "chunk_index": ch.ChunkIndex,
		}})
	}
	if len(points) > 0 {
		if err := h.Rag.VectorDB.Upsert(c.UserContext(), points); err != nil {
			h.fail(id)
			return err
		}
	}
	_, _ = h.DB.Exec(`UPDATE documents SET status='indexed' WHERE id=?`, id)
	return c.JSON(fiber.Map{"document_id": id, "chunk_count": len(chunks), "status": "indexed"})
}

func (h *DocumentHandler) fail(id string) {
	_, _ = h.DB.Exec(`UPDATE documents SET status='failed' WHERE id=?`, id)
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
