package api

import (
	"context"
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/embedding"
	"safety-law-rag/backend/internal/ingest"
	"safety-law-rag/backend/internal/rag"
	"safety-law-rag/backend/internal/vectordb"
)

var uuidFilenamePrefix = regexp.MustCompile(`^[0-9a-fA-F-]{36}_`)
var unsafeFilenameChars = regexp.MustCompile(`[<>:"/\\|?*\x00-\x1f]`)

type DocumentHandler struct {
	Config   config.Config
	DB       *sql.DB
	Rag      *rag.Service
	docLocks sync.Map // documentID -> *sync.Mutex
}

func NewDocumentHandler(cfg config.Config, database *sql.DB, ragService *rag.Service) *DocumentHandler {
	return &DocumentHandler{Config: cfg, DB: database, Rag: ragService}
}

func (h *DocumentHandler) lockDocument(id string) func() {
	actual, _ := h.docLocks.LoadOrStore(id, &sync.Mutex{})
	mu := actual.(*sync.Mutex)
	mu.Lock()
	return mu.Unlock
}

func (h *DocumentHandler) Upload(c *fiber.Ctx) error {
	fh, err := c.FormFile("file")
	if err != nil {
		return fiber.NewError(400, "file is required")
	}
	ext := strings.ToLower(strings.TrimPrefix(filepath.Ext(fh.Filename), "."))
	if ext != "txt" && ext != "md" && ext != "pdf" {
		return fiber.NewError(400, "only txt/md/pdf files are supported")
	}

	id := uuid.NewString()
	filename := id + "_" + filepath.Base(fh.Filename)
	path := filepath.Join(h.Config.UploadDir, filename)
	if err := c.SaveFile(fh, path); err != nil {
		return err
	}

	parsedPreview, _ := ingest.ParseFile(path)
	autoMeta := ingest.ExtractMetadata(fh.Filename, parsedPreview)
	docCode := strings.TrimSpace(c.FormValue("doc_code"))
	if docCode == "" {
		docCode = autoMeta.DocCode
	}
	effectiveDate := strings.TrimSpace(c.FormValue("effective_date"))
	if effectiveDate == "" {
		effectiveDate = autoMeta.EffectiveDate
	}
	lawStatusRaw := strings.TrimSpace(c.FormValue("law_status"))
	lawStatus := autoMeta.LawStatus
	if lawStatusRaw != "" {
		if !ingest.IsValidLawStatus(lawStatusRaw) {
			return fiber.NewError(400, "invalid law_status: must be active/abolished/future/unknown")
		}
		lawStatus = ingest.NormalizeLawStatus(lawStatusRaw)
	}

	_, err = h.DB.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,effective_date,law_status) VALUES(?,?,?,?,?,?,?,?)`,
		id, fh.Filename, path, ext, "uploaded", docCode, effectiveDate, lawStatus)
	if err != nil {
		return err
	}
	status, indexErr := h.indexDocument(c.UserContext(), id)
	resp := fiber.Map{
		"id":             id,
		"title":          fh.Filename,
		"file_type":      ext,
		"status":         status,
		"doc_code":       docCode,
		"effective_date": effectiveDate,
		"law_status":     lawStatus,
	}
	if indexErr != nil {
		resp["error"] = indexErr.Error()
	}
	return c.JSON(resp)
}

func (h *DocumentHandler) CreateManual(c *fiber.Ctx) error {
	var req struct {
		Title         string `json:"title"`
		Content       string `json:"content"`
		DocCode       string `json:"doc_code"`
		EffectiveDate string `json:"effective_date"`
		LawStatus     string `json:"law_status"`
	}
	if err := c.BodyParser(&req); err != nil {
		return err
	}
	title := strings.TrimSpace(req.Title)
	content := strings.TrimSpace(req.Content)
	if title == "" {
		return fiber.NewError(400, "title is required")
	}
	if content == "" {
		return fiber.NewError(400, "content is required")
	}

	id := uuid.NewString()
	filename := id + "_" + safeFilename(title) + ".md"
	path := filepath.Join(h.Config.UploadDir, filename)
	formatted := formatManualMarkdown(title, content)
	if err := os.WriteFile(path, []byte(formatted), 0644); err != nil {
		return err
	}

	autoMeta := ingest.ExtractMetadata(title, formatted)
	docCode := strings.TrimSpace(req.DocCode)
	if docCode == "" {
		docCode = autoMeta.DocCode
	}
	effectiveDate := strings.TrimSpace(req.EffectiveDate)
	if effectiveDate == "" {
		effectiveDate = autoMeta.EffectiveDate
	}
	lawStatus := autoMeta.LawStatus
	if strings.TrimSpace(req.LawStatus) != "" {
		if !ingest.IsValidLawStatus(req.LawStatus) {
			return fiber.NewError(400, "invalid law_status: must be active/abolished/future/unknown")
		}
		lawStatus = ingest.NormalizeLawStatus(req.LawStatus)
	}

	_, err := h.DB.Exec(`INSERT INTO documents(id,title,file_path,file_type,status,doc_code,effective_date,law_status) VALUES(?,?,?,?,?,?,?,?)`,
		id, title+".md", path, "md", "uploaded", docCode, effectiveDate, lawStatus)
	if err != nil {
		return err
	}
	status, indexErr := h.indexDocument(c.UserContext(), id)
	resp := fiber.Map{
		"id":             id,
		"title":          title + ".md",
		"file_type":      "md",
		"status":         status,
		"doc_code":       docCode,
		"effective_date": effectiveDate,
		"law_status":     lawStatus,
	}
	if indexErr != nil {
		resp["error"] = indexErr.Error()
	}
	return c.JSON(resp)
}

func (h *DocumentHandler) List(c *fiber.Ctx) error {
	rows, err := h.DB.Query(`SELECT d.id,d.title,d.file_path,d.file_type,d.status,
		COALESCE(d.doc_code,''),COALESCE(d.effective_date,''),COALESCE(d.law_status,'active'),d.created_at,
		(SELECT COUNT(*) FROM chunks c WHERE c.document_id = d.id) AS chunk_count,
		EXISTS(SELECT 1 FROM kg_document_graphs g WHERE g.document_id = d.id) AS has_ai_graph
		FROM documents d ORDER BY d.created_at DESC`)
	if err != nil {
		return err
	}
	docs := make([]fiber.Map, 0)
	var autoIndexIDs []string
	for rows.Next() {
		var id, title, path, typ, status, docCode, effectiveDate, lawStatus, created string
		var chunkCount int
		var hasAIGraph int
		if err := rows.Scan(&id, &title, &path, &typ, &status, &docCode, &effectiveDate, &lawStatus, &created, &chunkCount, &hasAIGraph); err != nil {
			rows.Close()
			return err
		}
		if status == "uploaded" {
			status = "indexing"
			autoIndexIDs = append(autoIndexIDs, id)
		}
		title = recoverTitle(title, path)
		docs = append(docs, fiber.Map{
			"id":             id,
			"title":          title,
			"file_type":      typ,
			"status":         status,
			"doc_code":       docCode,
			"effective_date": effectiveDate,
			"law_status":     lawStatus,
			"created_at":     created,
			"chunk_count":    chunkCount,
			"has_ai_graph":   hasAIGraph > 0,
		})
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	for _, id := range autoIndexIDs {
		res, _ := h.DB.Exec(`UPDATE documents SET status='indexing' WHERE id=? AND status='uploaded'`, id)
		if res != nil {
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
		}
		go func(documentID string) {
			_, _ = h.indexDocument(context.Background(), documentID)
		}(id)
	}
	return c.JSON(docs)
}

func (h *DocumentHandler) Detail(c *fiber.Ctx) error {
	id := c.Params("id")
	var title, path, typ, status, docCode, effectiveDate, lawStatus, created string
	if err := h.DB.QueryRow(`SELECT title,file_path,file_type,status,COALESCE(doc_code,''),COALESCE(effective_date,''),COALESCE(law_status,'active'),created_at FROM documents WHERE id=?`, id).
		Scan(&title, &path, &typ, &status, &docCode, &effectiveDate, &lawStatus, &created); err != nil {
		return fiber.NewError(404, "document not found")
	}
	title = recoverTitle(title, path)
	content, err := ingest.ParseFile(path)
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{
		"id":             id,
		"title":          title,
		"file_type":      typ,
		"status":         status,
		"doc_code":       docCode,
		"effective_date": effectiveDate,
		"law_status":     lawStatus,
		"created_at":     created,
		"content":        content,
	})
}

func (h *DocumentHandler) UpdateMetadata(c *fiber.Ctx) error {
	id := c.Params("id")
	var req struct {
		DocCode       string `json:"doc_code"`
		EffectiveDate string `json:"effective_date"`
		LawStatus     string `json:"law_status"`
	}
	if err := c.BodyParser(&req); err != nil {
		return err
	}
	lawStatus := ingest.NormalizeLawStatus(req.LawStatus)
	if strings.TrimSpace(req.LawStatus) != "" && !ingest.IsValidLawStatus(req.LawStatus) {
		return fiber.NewError(400, "invalid law_status: must be active/abolished/future/unknown")
	}

	unlock := h.lockDocument(id)
	defer unlock()

	res, err := h.DB.Exec(`UPDATE documents SET doc_code=?, effective_date=?, law_status=? WHERE id=?`,
		strings.TrimSpace(req.DocCode), strings.TrimSpace(req.EffectiveDate), lawStatus, id)
	if err != nil {
		return err
	}
	affected, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fiber.NewError(404, "document not found")
	}

	if err := h.Rag.VectorDB.SetPayloadByDocumentID(c.UserContext(), id, map[string]interface{}{
		"doc_code":       strings.TrimSpace(req.DocCode),
		"effective_date": strings.TrimSpace(req.EffectiveDate),
		"law_status":     lawStatus,
	}); err != nil {
		log.Printf("qdrant set payload warning for document %s: %v", id, err)
	}
	h.Rag.InvalidateIndex()

	return c.JSON(fiber.Map{
		"id":             id,
		"doc_code":       strings.TrimSpace(req.DocCode),
		"effective_date": strings.TrimSpace(req.EffectiveDate),
		"law_status":     lawStatus,
	})
}

func (h *DocumentHandler) UpdateContent(c *fiber.Ctx) error {
	id := c.Params("id")
	var req struct {
		Content string `json:"content"`
	}
	if err := c.BodyParser(&req); err != nil {
		return err
	}
	if strings.TrimSpace(req.Content) == "" {
		return fiber.NewError(400, "content is required")
	}

	var title, path, typ string
	if err := h.DB.QueryRow(`SELECT title,file_path,file_type FROM documents WHERE id=?`, id).Scan(&title, &path, &typ); err != nil {
		return fiber.NewError(404, "document not found")
	}

	nextPath := path
	nextType := typ
	if typ == "pdf" {
		base := strings.TrimSuffix(filepath.Base(recoverTitle(title, path)), filepath.Ext(recoverTitle(title, path)))
		if base == "" {
			base = id
		}
		nextPath = filepath.Join(h.Config.UploadDir, id+"_"+base+".md")
		nextType = "md"
	}

	if err := os.WriteFile(nextPath, []byte(req.Content), 0644); err != nil {
		return err
	}
	if _, err := h.DB.Exec(`UPDATE documents SET file_path=?,file_type=? WHERE id=?`, nextPath, nextType, id); err != nil {
		return err
	}

	status, indexErr := h.indexDocument(c.UserContext(), id)
	resp := fiber.Map{"id": id, "file_type": nextType, "status": status}
	if indexErr != nil {
		resp["error"] = indexErr.Error()
	}
	return c.JSON(resp)
}

func (h *DocumentHandler) Delete(c *fiber.Ctx) error {
	id := c.Params("id")
	unlock := h.lockDocument(id)
	defer unlock()

	var path string
	if err := h.DB.QueryRow(`SELECT file_path FROM documents WHERE id=?`, id).Scan(&path); err != nil {
		return fiber.NewError(404, "document not found")
	}

	if err := h.Rag.VectorDB.DeleteByDocumentID(c.UserContext(), id); err != nil {
		log.Printf("qdrant delete warning for document %s: %v", id, err)
	}
	tx, err := h.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM chunks WHERE document_id=?`, id); err != nil {
		return err
	}
	result, err := tx.Exec(`DELETE FROM documents WHERE id=?`, id)
	if err != nil {
		return err
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return fiber.NewError(404, "document not found")
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	h.Rag.InvalidateIndex()
	if path != "" {
		_ = os.Remove(path)
	}

	return c.JSON(fiber.Map{"id": id, "deleted": true})
}

func (h *DocumentHandler) Ingest(c *fiber.Ctx) error {
	status, err := h.indexDocument(c.UserContext(), c.Params("id"))
	if err != nil {
		return err
	}
	return c.JSON(fiber.Map{"document_id": c.Params("id"), "status": status})
}

// indexDocument performs atomic staged re-indexing:
// 1. Parse, split, and embed ALL new chunks first without touching existing data.
// 2. Upsert new UUID points into Qdrant.
// 3. Atomically swap SQLite chunks inside a transaction.
// 4. Delete old point IDs from Qdrant and invalidate BM25 cache.
// If any step before commit fails, previous indexed chunks remain intact.
func (h *DocumentHandler) indexDocument(ctx context.Context, id string) (string, error) {
	unlock := h.lockDocument(id)
	defer unlock()

	var title, path, prevStatus, docCode, effectiveDate, lawStatus string
	if err := h.DB.QueryRow(`SELECT title,file_path,status,COALESCE(doc_code,''),COALESCE(effective_date,''),COALESCE(law_status,'active') FROM documents WHERE id=?`, id).
		Scan(&title, &path, &prevStatus, &docCode, &effectiveDate, &lawStatus); err != nil {
		return "failed", fiber.NewError(404, "document not found")
	}
	title = recoverTitle(title, path)

	oldChunkIDs, err := h.listChunkIDs(id)
	if err != nil {
		return prevStatus, err
	}

	_, _ = h.DB.Exec(`UPDATE documents SET status='indexing' WHERE id=?`, id)
	restoreOnFailure := func(indexErr error) (string, error) {
		if len(oldChunkIDs) > 0 && prevStatus == "indexed" {
			_, _ = h.DB.Exec(`UPDATE documents SET status='indexed' WHERE id=?`, id)
			return "indexed", indexErr
		}
		h.fail(id)
		return "failed", indexErr
	}

	text, err := ingest.ParseFile(path)
	if err != nil {
		return restoreOnFailure(err)
	}

	// Fill missing metadata from content on re-index if still blank.
	if docCode == "" || effectiveDate == "" {
		extracted := ingest.ExtractMetadata(title, text)
		if docCode == "" {
			docCode = extracted.DocCode
		}
		if effectiveDate == "" {
			effectiveDate = extracted.EffectiveDate
		}
	}

	chunks := ingest.SplitTextWithContext(title, docCode, text, h.Config.ChunkSize, h.Config.ChunkOverlap)
	type stagedChunk struct {
		id         string
		content    string
		page       int
		chunkIndex int
		clauseID   string
		breadcrumb string
	}
	staged := make([]stagedChunk, 0, len(chunks))
	points := make([]vectordb.Point, 0, len(chunks))
	newPointIDs := make([]string, 0, len(chunks))

	useEmbedding := strings.TrimSpace(h.Config.EmbeddingBaseURL) != "" && strings.TrimSpace(h.Config.EmbeddingModel) != ""
	for _, ch := range chunks {
		chunkID := uuid.NewString()
		staged = append(staged, stagedChunk{
			id:         chunkID,
			content:    ch.Content,
			page:       ch.Page,
			chunkIndex: ch.ChunkIndex,
			clauseID:   ch.ClauseID,
			breadcrumb: ch.Breadcrumb,
		})
		if !useEmbedding && h.Rag.Embedder == nil {
			continue
		}
		if h.Config.EmbeddingBaseURL == "" && h.Config.EmbeddingModel == "" {
			// Check if embedder is the real OpenAIEmbedding (unconfigured) vs a test stub
			if _, isReal := h.Rag.Embedder.(*embedding.OpenAIEmbedding); isReal {
				continue
			}
		}
		embedText := ch.Content
		if ch.Breadcrumb != "" {
			embedText = ch.Breadcrumb + "\n" + ch.Content
		}
		vec, err := h.Rag.Embedder.Embed(ctx, embedText)
		if err != nil {
			return restoreOnFailure(err)
		}
		newPointIDs = append(newPointIDs, chunkID)
		points = append(points, vectordb.Point{
			ID:     chunkID,
			Vector: vec,
			Payload: map[string]interface{}{
				"chunk_id":       chunkID,
				"document_id":    id,
				"title":          title,
				"doc_code":       docCode,
				"clause_id":      ch.ClauseID,
				"breadcrumb":     ch.Breadcrumb,
				"effective_date": effectiveDate,
				"law_status":     lawStatus,
				"page":           ch.Page,
				"chunk_index":    ch.ChunkIndex,
			},
		})
	}

	if len(points) > 0 {
		if err := h.Rag.VectorDB.Upsert(ctx, points); err != nil {
			return restoreOnFailure(err)
		}
	}

	tx, err := h.DB.Begin()
	if err != nil {
		_ = h.Rag.VectorDB.DeleteByPointIDs(ctx, newPointIDs)
		return restoreOnFailure(err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM chunks WHERE document_id=?`, id); err != nil {
		_ = h.Rag.VectorDB.DeleteByPointIDs(ctx, newPointIDs)
		return restoreOnFailure(err)
	}
	for _, sc := range staged {
		if _, err := tx.Exec(
			`INSERT INTO chunks(id,document_id,content,page,chunk_index,clause_id,breadcrumb,metadata) VALUES(?,?,?,?,?,?,?,?)`,
			sc.id, id, sc.content, sc.page, sc.chunkIndex, sc.clauseID, sc.breadcrumb, "{}",
		); err != nil {
			_ = h.Rag.VectorDB.DeleteByPointIDs(ctx, newPointIDs)
			return restoreOnFailure(err)
		}
	}
	if _, err := tx.Exec(`UPDATE documents SET status='indexed', doc_code=?, effective_date=? WHERE id=?`, docCode, effectiveDate, id); err != nil {
		_ = h.Rag.VectorDB.DeleteByPointIDs(ctx, newPointIDs)
		return restoreOnFailure(err)
	}
	if err := tx.Commit(); err != nil {
		_ = h.Rag.VectorDB.DeleteByPointIDs(ctx, newPointIDs)
		return restoreOnFailure(err)
	}

	// Best-effort cleanup of superseded Qdrant points after SQLite commit succeeds.
	if len(oldChunkIDs) > 0 {
		if err := h.Rag.VectorDB.DeleteByPointIDs(ctx, oldChunkIDs); err != nil {
			log.Printf("qdrant old point cleanup warning for document %s: %v", id, err)
		}
	}
	h.Rag.InvalidateIndex()
	return "indexed", nil
}

func (h *DocumentHandler) listChunkIDs(documentID string) ([]string, error) {
	rows, err := h.DB.Query(`SELECT id FROM chunks WHERE document_id=?`, documentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var ids []string
	for rows.Next() {
		var chunkID string
		if err := rows.Scan(&chunkID); err != nil {
			return nil, err
		}
		ids = append(ids, chunkID)
	}
	return ids, rows.Err()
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

func safeFilename(name string) string {
	name = unsafeFilenameChars.ReplaceAllString(strings.TrimSpace(name), "_")
	name = strings.Trim(name, ". ")
	if name == "" {
		return "manual-document"
	}
	if len([]rune(name)) > 80 {
		name = string([]rune(name)[:80])
	}
	return name
}

func formatManualMarkdown(title, content string) string {
	lines := strings.Split(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	out := []string{"# " + strings.TrimSpace(title)}
	lastBlank := false
	for _, raw := range lines {
		line := cleanManualLine(raw)
		if line == "" {
			if !lastBlank && len(out) > 1 {
				out = append(out, "")
				lastBlank = true
			}
			continue
		}
		if strings.EqualFold(line, title) || strings.EqualFold(strings.TrimPrefix(line, "# "), title) {
			continue
		}

		switch {
		case regexp.MustCompile(`^第[一二三四五六七八九十百千万零〇\d]+章`).MatchString(line):
			out = appendBlock(out, "## "+line)
		case regexp.MustCompile(`^第[一二三四五六七八九十百千万零〇\d]+条`).MatchString(line):
			parts := regexp.MustCompile(`^(第[一二三四五六七八九十百千万零〇\d]+条)\s*(.*)$`).FindStringSubmatch(line)
			out = appendBlock(out, "### "+parts[1])
			if len(parts) > 2 && strings.TrimSpace(parts[2]) != "" {
				out = append(out, strings.TrimSpace(parts[2]))
			}
		case regexp.MustCompile(`^[一二三四五六七八九十]+[、.．]\s*`).MatchString(line):
			out = appendBlock(out, "## "+line)
		case regexp.MustCompile(`^（[一二三四五六七八九十]+）\s*`).MatchString(line):
			out = append(out, "- "+line)
		case regexp.MustCompile(`^\d+[、.．)]\s*`).MatchString(line):
			out = append(out, line)
		default:
			out = append(out, line)
		}
		lastBlank = false
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

func appendBlock(lines []string, text string) []string {
	if len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) != "" {
		lines = append(lines, "")
	}
	return append(lines, text, "")
}

func cleanManualLine(line string) string {
	line = strings.TrimSpace(line)
	line = regexp.MustCompile(`\[!\[[^\]]*\]\([^)]+\)\]\([^)]+\)`).ReplaceAllString(line, "")
	line = regexp.MustCompile(`!\[[^\]]*\]\([^)]+\)\]?`).ReplaceAllString(line, "")
	line = regexp.MustCompile(`\[([^\]]+)\]\((?:https?://|javascript:)[^)]+\)`).ReplaceAllString(line, "$1")
	line = regexp.MustCompile(`(?:https?://|javascript:)[^\s)）]+`).ReplaceAllString(line, "")
	line = regexp.MustCompile(`\[\s*Image\s*\d+\s*\]`).ReplaceAllString(line, "")
	line = regexp.MustCompile(`[ \t]{2,}`).ReplaceAllString(line, " ")
	return strings.TrimSpace(line)
}
