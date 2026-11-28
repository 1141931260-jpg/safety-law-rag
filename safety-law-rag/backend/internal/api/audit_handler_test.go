package api

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gofiber/fiber/v2"

	"safety-law-rag/backend/internal/audit"
	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/llm"
)

type apiStubAuditLLM struct{}

func (apiStubAuditLLM) ChatJSON(_ context.Context, messages []llm.Message) (string, llm.Usage, error) {
	userMsg := messages[len(messages)-1].Content
	type item struct {
		RuleID      string `json:"rule_id"`
		Verdict     string `json:"verdict"`
		Severity    string `json:"severity"`
		SOPAnchor   string `json:"sop_anchor"`
		SOPQuote    string `json:"sop_quote"`
		GapAnalysis string `json:"gap_analysis"`
		Suggestion  string `json:"suggestion"`
	}
	var findings []item
	for _, r := range audit.GB30871HotWorkRules() {
		if !strings.Contains(userMsg, r.RuleID) {
			continue
		}
		findings = append(findings, item{
			RuleID:      r.RuleID,
			Verdict:     "gap",
			Severity:    r.DefaultSeverity,
			SOPAnchor:   "P0001",
			SOPQuote:    "动火分析间隔不超过60分钟",
			GapAnalysis: "未符合30分钟要求",
			Suggestion:  "改为30分钟",
		})
	}
	b, _ := json.Marshal(map[string]any{"findings": findings})
	return string(b), llm.Usage{PromptTokens: 50, CompletionTokens: 30, TotalTokens: 80}, nil
}

func TestAuditEndToEndUploadStreamReviewAndExport(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.Open(filepath.Join(tmpDir, "api_audit.db"))
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}
	if err := audit.SeedChecklists(database); err != nil {
		t.Fatalf("SeedChecklists() error = %v", err)
	}

	auditSvc := audit.NewService(database, tmpDir, apiStubAuditLLM{})
	ah := NewAuditHandler(auditSvc, tmpDir)
	app := fiber.New()
	app.Get("/api/audit/checklists", ah.ListChecklists)
	app.Post("/api/audit/jobs", ah.CreateJob)
	app.Get("/api/audit/jobs/:id", ah.GetJob)
	app.Get("/api/audit/jobs/:id/stream", ah.StreamJob)
	app.Patch("/api/audit/findings/:id/review", ah.UpdateFindingReview)
	app.Get("/api/audit/jobs/:id/export", ah.ExportJob)

	// 1. Upload SOP
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "hotwork_sop.md")
	_, _ = fw.Write([]byte("动火分析间隔不超过60分钟。\n二级动火票有效期7天。"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/api/audit/jobs", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	resp, err := app.Test(req, 5000)
	if err != nil {
		t.Fatalf("upload app.Test error = %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		t.Fatalf("upload status=%d body=%s", resp.StatusCode, string(b))
	}
	var job audit.AuditJob
	_ = json.NewDecoder(resp.Body).Decode(&job)
	resp.Body.Close()
	if job.ID == "" || job.ParagraphCount != 2 {
		t.Fatalf("unexpected created job: %+v", job)
	}

	// 2. Stream audit findings
	streamReq := httptest.NewRequest(http.MethodGet, "/api/audit/jobs/"+job.ID+"/stream", nil)
	streamResp, err := app.Test(streamReq, 10000)
	if err != nil {
		t.Fatalf("stream app.Test error = %v", err)
	}
	streamBytes, _ := io.ReadAll(streamResp.Body)
	streamResp.Body.Close()
	if !strings.Contains(string(streamBytes), "event: finding") || !strings.Contains(string(streamBytes), "event: done") {
		t.Fatalf("missing expected SSE events: %s", string(streamBytes))
	}

	// 3. Get job detail & PATCH finding review
	detailResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/audit/jobs/"+job.ID, nil), 5000)
	if err != nil {
		t.Fatalf("get detail error = %v", err)
	}
	var detail struct {
		Job      audit.AuditJob       `json:"job"`
		Findings []audit.AuditFinding `json:"findings"`
	}
	_ = json.NewDecoder(detailResp.Body).Decode(&detail)
	detailResp.Body.Close()
	if len(detail.Findings) != 18 {
		t.Fatalf("expected 18 findings, got %d", len(detail.Findings))
	}

	patchBody, _ := json.Marshal(map[string]string{
		"review_status": "accepted",
		"review_note":   "已列入下周修订计划",
	})
	patchReq := httptest.NewRequest(http.MethodPatch, "/api/audit/findings/"+detail.Findings[0].ID+"/review", bytes.NewReader(patchBody))
	patchReq.Header.Set("Content-Type", "application/json")
	patchResp, err := app.Test(patchReq, 5000)
	if err != nil || patchResp.StatusCode != http.StatusOK {
		t.Fatalf("patch review failed: status=%d err=%v", patchResp.StatusCode, err)
	}
	patchResp.Body.Close()

	// 4. Export XLSX
	exportResp, err := app.Test(httptest.NewRequest(http.MethodGet, "/api/audit/jobs/"+job.ID+"/export", nil), 5000)
	if err != nil {
		t.Fatalf("export error = %v", err)
	}
	xlsxBytes, _ := io.ReadAll(exportResp.Body)
	exportResp.Body.Close()
	if exportResp.StatusCode != http.StatusOK || len(xlsxBytes) < 1000 {
		t.Fatalf("unexpected export response: status=%d bytes=%d", exportResp.StatusCode, len(xlsxBytes))
	}
}
