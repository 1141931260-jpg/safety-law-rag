package audit

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/xuri/excelize/v2"

	"safety-law-rag/backend/internal/db"
	"safety-law-rag/backend/internal/llm"
)

func createTestDOCX(t *testing.T, xmlBody string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sample_sop.docx")
	f, err := os.Create(path)
	if err != nil {
		t.Fatalf("create docx file error = %v", err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("zip create error = %v", err)
	}
	docXML := `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>` + xmlBody + `</w:body>
</w:document>`
	if _, err := w.Write([]byte(docXML)); err != nil {
		t.Fatalf("zip write error = %v", err)
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip close error = %v", err)
	}
	return path
}

func TestParseDOCXParagraphsTablesAndTrackedDeletions(t *testing.T) {
	body := `
<w:p>
  <w:pPr><w:pStyle w:val="Heading1"/></w:pPr>
  <w:r><w:t>1 动火作业安全管理制度</w:t></w:r>
</w:p>
<w:p>
  <w:r><w:t>动火分析与动火作业间隔一般不超过</w:t></w:r>
  <w:del><w:r><w:delText>120分钟</w:delText></w:r></w:del>
  <w:r><w:t>60分钟。</w:t></w:r>
</w:p>
<w:tbl>
  <w:tr>
    <w:tc><w:p><w:r><w:t>作业级别</w:t></w:r></w:p></w:tc>
    <w:tc><w:p><w:r><w:t>有效期</w:t></w:r></w:p></w:tc>
  </w:tr>
  <w:tr>
    <w:tc><w:p><w:r><w:t>特级动火</w:t></w:r></w:p></w:tc>
    <w:tc><w:p><w:r><w:t>不超过8小时</w:t></w:r></w:p></w:tc>
  </w:tr>
</w:tbl>`

	path := createTestDOCX(t, body)
	blocks, err := ParseSOPFile(path)
	if err != nil {
		t.Fatalf("ParseSOPFile(.docx) error = %v", err)
	}
	if len(blocks) != 4 {
		t.Fatalf("len(blocks) = %d, want 4: %+v", len(blocks), blocks)
	}
	if blocks[0].Anchor != "P0001" || blocks[0].Kind != "heading" {
		t.Fatalf("block[0] = %+v, want P0001 heading", blocks[0])
	}
	if blocks[1].Anchor != "P0002" || strings.Contains(blocks[1].Text, "120分钟") || !strings.Contains(blocks[1].Text, "60分钟") {
		t.Fatalf("block[1] tracked deletion not skipped properly: %+v", blocks[1])
	}
	if blocks[3].Anchor != "T01R02" || blocks[3].Kind != "table_row" || blocks[3].Text != "特级动火 | 不超过8小时" {
		t.Fatalf("block[3] table row = %+v", blocks[3])
	}
}

func TestVerifyAndNormalizeFindingHardGuardrails(t *testing.T) {
	rule := GB30871HotWorkRules()[3] // GB30871-HW-04 (5.3.1 30min)
	blocks := []AnchoredBlock{
		{Anchor: "P0001", Kind: "paragraph", Text: "动火分析与动火作业间隔不超过60分钟即可开工。"},
		{Anchor: "P0002", Kind: "paragraph", Text: "氧气瓶与乙炔瓶间距不小于5米。"},
	}

	// 1. Exact substring match -> verified, and OfficialText must be backfilled from rule.
	okFinding := VerifyAndNormalizeFinding(rule, modelFindingOutput{
		RuleID:      rule.RuleID,
		Verdict:     "gap",
		Severity:    "high",
		SOPAnchor:   "[P0001]",
		SOPQuote:    "动火分析与动火作业间隔不超过60分钟",
		GapAnalysis: "沿用了60分钟旧要求，未体现一般不超过30min。",
		Suggestion:  "改为一般不超过30min，特殊情况不超过60min。",
	}, blocks)
	if okFinding.OfficialText != rule.OfficialText || okFinding.ClauseID != "5.3.1" {
		t.Fatalf("official text/clause not backfilled: %+v", okFinding)
	}
	if okFinding.QuoteStatus != QuoteVerified || okFinding.SOPAnchor != "P0001" {
		t.Fatalf("expected verified P0001, got status=%q anchor=%q note=%q", okFinding.QuoteStatus, okFinding.SOPAnchor, okFinding.QuoteNote)
	}

	// 2. Fabricated quote -> unverified.
	tampered := VerifyAndNormalizeFinding(rule, modelFindingOutput{
		RuleID:    rule.RuleID,
		Verdict:   "compliant",
		SOPAnchor: "P0001",
		SOPQuote:  "动火分析与动火作业间隔严格控制在15分钟以内",
	}, blocks)
	if tampered.QuoteStatus != QuoteUnverified {
		t.Fatalf("expected unverified for fabricated quote, got %+v", tampered)
	}

	// 3. Missing requirement (gap + empty quote/anchor) -> not_applicable (NOT unverified).
	missing := VerifyAndNormalizeFinding(rule, modelFindingOutput{
		RuleID:      rule.RuleID,
		Verdict:     "gap",
		SOPAnchor:   "",
		SOPQuote:    "",
		GapAnalysis: "SOP 未提及该项要求",
	}, blocks)
	if missing.QuoteStatus != QuoteNotApplicable {
		t.Fatalf("expected not_applicable for missing clause gap, got %+v", missing)
	}
}

type mockAuditLLM struct {
	failBatchOnce atomic.Int32
}

func (m *mockAuditLLM) ChatJSON(_ context.Context, messages []llm.Message) (string, llm.Usage, error) {
	userMsg := messages[len(messages)-1].Content
	// Fail one batch intentionally to verify batch isolation (other batches must still succeed).
	if strings.Contains(userMsg, "GB30871-HW-06") && m.failBatchOnce.Add(1) == 1 {
		return "", llm.Usage{}, errors.New("simulated batch timeout")
	}

	var findings []modelFindingOutput
	for _, r := range GB30871HotWorkRules() {
		if !strings.Contains(userMsg, r.RuleID) {
			continue
		}
		if r.RuleID == "GB30871-HW-04" {
			findings = append(findings, modelFindingOutput{
				RuleID:      r.RuleID,
				Verdict:     "gap",
				Severity:    "high",
				SOPAnchor:   "P0002",
				SOPQuote:    "=SUM(1,2) 动火分析与动火作业间隔不超过60分钟",
				GapAnalysis: "沿用60分钟旧标准",
				Suggestion:  "修改为一般不超过30min",
			})
		} else {
			findings = append(findings, modelFindingOutput{
				RuleID:      r.RuleID,
				Verdict:     "compliant",
				Severity:    r.DefaultSeverity,
				SOPAnchor:   "P0001",
				SOPQuote:    "企业动火作业管理制度",
				GapAnalysis: "已覆盖要求",
				Suggestion:  "无需修订",
			})
		}
	}
	b, _ := json.Marshal(map[string]any{"findings": findings})
	return string(b), llm.Usage{PromptTokens: 100, CompletionTokens: 50, TotalTokens: 150}, nil
}

func TestAuditRunnerBatchIsolationAndXLSXFormulaProtection(t *testing.T) {
	tmpDir := t.TempDir()
	database, err := db.Open(filepath.Join(tmpDir, "audit.db"))
	if err != nil {
		t.Fatalf("db.Open() error = %v", err)
	}
	defer database.Close()
	if err := db.Migrate(database); err != nil {
		t.Fatalf("db.Migrate() error = %v", err)
	}
	if err := SeedChecklists(database); err != nil {
		t.Fatalf("SeedChecklists() error = %v", err)
	}

	sopPath := filepath.Join(tmpDir, "sop.md")
	sopText := "企业动火作业管理制度\n=SUM(1,2) 动火分析与动火作业间隔不超过60分钟。"
	if err := os.WriteFile(sopPath, []byte(sopText), 0644); err != nil {
		t.Fatalf("WriteFile error = %v", err)
	}

	svc := NewService(database, tmpDir, &mockAuditLLM{})
	job, err := svc.CreateJob("sop.md", sopPath, "md", DefaultStandardCode, DefaultCategory)
	if err != nil {
		t.Fatalf("CreateJob() error = %v", err)
	}
	if job.TotalRules != 18 {
		t.Fatalf("TotalRules = %d, want 18", job.TotalRules)
	}

	_, _, ch, unsub, err := svc.Subscribe(job.ID)
	if err != nil {
		t.Fatalf("Subscribe() error = %v", err)
	}
	defer unsub()

	var sawDone bool
	for ev := range ch {
		if ev.Type == "done" {
			sawDone = true
		}
	}
	if !sawDone {
		t.Fatal("expected done event from audit job")
	}

	finalJob, findings, err := svc.GetJobDetail(job.ID)
	if err != nil {
		t.Fatalf("GetJobDetail() error = %v", err)
	}
	if finalJob.Status != JobCompleted {
		t.Fatalf("finalJob.Status = %q, want completed", finalJob.Status)
	}
	if len(findings) != 18 {
		t.Fatalf("len(findings) = %d, want 18", len(findings))
	}
	// Batch containing HW-06..HW-10 failed -> 5 needs_review; HW-04 is gap; remaining 12 compliant.
	if finalJob.NeedsReviewCount != 5 || finalJob.GapCount != 1 || finalJob.CompliantCount != 12 {
		t.Fatalf("unexpected counts: needs_review=%d gap=%d compliant=%d",
			finalJob.NeedsReviewCount, finalJob.GapCount, finalJob.CompliantCount)
	}

	// Verify XLSX export and formula injection neutralization.
	xlsxBytes, err := ExportXLSX(finalJob, findings)
	if err != nil {
		t.Fatalf("ExportXLSX() error = %v", err)
	}
	xf, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("excelize.OpenReader() error = %v", err)
	}
	defer xf.Close()

	// Find HW-04 row (sort_order 4 -> row 5 in detail sheet) and verify leading '=' was neutralized.
	val, err := xf.GetCellValue("合规差距明细", "H5")
	if err != nil {
		t.Fatalf("GetCellValue error = %v", err)
	}
	if !strings.HasPrefix(val, "'=SUM") {
		t.Fatalf("expected formula-injection neutralization prefix, got %q", val)
	}
}
