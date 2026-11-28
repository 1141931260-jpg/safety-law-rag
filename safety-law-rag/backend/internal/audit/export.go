package audit

import (
	"fmt"
	"strings"

	"github.com/xuri/excelize/v2"
)

// ExportXLSX generates a two-sheet compliance gap workbook ("体检总览" + "合规差距明细")
// with formula-injection protection on all user/SOP-derived cells.
func ExportXLSX(job AuditJob, findings []AuditFinding) ([]byte, error) {
	f := excelize.NewFile()
	defer f.Close()

	summarySheet := "体检总览"
	detailSheet := "合规差距明细"

	defaultSheet := f.GetSheetName(0)
	if err := f.SetSheetName(defaultSheet, summarySheet); err != nil {
		return nil, err
	}
	if _, err := f.NewSheet(detailSheet); err != nil {
		return nil, err
	}

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#FFFFFF", Size: 11},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#2B220D"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	wrapStyle, _ := f.NewStyle(&excelize.Style{
		Alignment: &excelize.Alignment{Vertical: "top", WrapText: true},
	})
	gapStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#991B1B"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#FEE2E2"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	partialStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#9A3412"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#FFEDD5"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})
	okStyle, _ := f.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "#166534"},
		Fill:      excelize.Fill{Type: "pattern", Color: []string{"#DCFCE7"}, Pattern: 1},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center"},
	})

	// Sheet 1: Summary
	var accepted, falsePos, pending, unverifiedQuotes int
	for _, item := range findings {
		switch item.ReviewStatus {
		case ReviewAccepted:
			accepted++
		case ReviewFalsePositive:
			falsePos++
		default:
			pending++
		}
		if item.QuoteStatus == QuoteUnverified {
			unverifiedQuotes++
		}
	}

	summaryRows := [][]string{
		{"体检项目", "结果"},
		{"SOP 文件名", safeExcelText(job.Filename)},
		{"对标标准与范围", safeExcelText(fmt.Sprintf("%s · %s重点规则（版本 %s）", job.StandardCode, job.Category, job.ChecklistVersion))},
		{"任务状态", job.Status},
		{"核查规则总数", fmt.Sprintf("%d", job.TotalRules)},
		{"合规率（合规数 / 适用规则数）", fmt.Sprintf("%.1f%%", job.ComplianceRate*100)},
		{"合规项（compliant）", fmt.Sprintf("%d", job.CompliantCount)},
		{"部分合规（partial）", fmt.Sprintf("%d", job.PartialCount)},
		{"严重缺失/冲突（gap）", fmt.Sprintf("%d", job.GapCount)},
		{"不适用（not_applicable）", fmt.Sprintf("%d", job.NotApplicableCount)},
		{"待人工复核异常项（needs_review）", fmt.Sprintf("%d", job.NeedsReviewCount)},
		{"引文核验告警数（unverified）", fmt.Sprintf("%d", unverifiedQuotes)},
		{"人工复核状态（已采纳 / 误报 / 待复核）", fmt.Sprintf("%d / %d / %d", accepted, falsePos, pending)},
		{"审核耗时（秒）", fmt.Sprintf("%.2f", float64(job.DurationMS)/1000.0)},
		{"Token 消耗（Prompt / Completion）", fmt.Sprintf("%d / %d", job.PromptTokens, job.CompletionTokens)},
		{"创建时间", job.CreatedAt},
	}

	for rIdx, row := range summaryRows {
		rowNum := rIdx + 1
		_ = f.SetCellStr(summarySheet, fmt.Sprintf("A%d", rowNum), row[0])
		_ = f.SetCellStr(summarySheet, fmt.Sprintf("B%d", rowNum), row[1])
		if rowNum == 1 {
			_ = f.SetCellStyle(summarySheet, "A1", "B1", headerStyle)
		} else {
			_ = f.SetCellStyle(summarySheet, fmt.Sprintf("A%d", rowNum), fmt.Sprintf("B%d", rowNum), wrapStyle)
		}
	}
	_ = f.SetColWidth(summarySheet, "A", "A", 36)
	_ = f.SetColWidth(summarySheet, "B", "B", 56)

	// Sheet 2: Findings Detail
	headers := []string{
		"规则编号", "国标条款", "核查项", "判定结论", "风险等级",
		"国标权威原文（系统回填）", "SOP 锚点", "SOP 原句", "引文核验",
		"差距分析", "修订建议", "人工复核", "复核备注",
	}
	for cIdx, h := range headers {
		col, _ := excelize.ColumnNumberToName(cIdx + 1)
		cell := fmt.Sprintf("%s1", col)
		_ = f.SetCellStr(detailSheet, cell, h)
		_ = f.SetCellStyle(detailSheet, cell, cell, headerStyle)
	}
	_ = f.SetRowHeight(detailSheet, 1, 28)

	for rIdx, item := range findings {
		rowNum := rIdx + 2
		vals := []string{
			safeExcelText(item.RuleID),
			safeExcelText(item.StandardCode + " " + item.ClauseID),
			safeExcelText(item.RuleTitle),
			verdictLabelCN(item.Verdict),
			severityLabelCN(item.Severity),
			safeExcelText(item.OfficialText),
			safeExcelText(item.SOPAnchor),
			safeExcelText(item.SOPQuote),
			quoteStatusLabelCN(item.QuoteStatus, item.QuoteNote),
			safeExcelText(item.GapAnalysis),
			safeExcelText(item.Suggestion),
			reviewStatusLabelCN(item.ReviewStatus),
			safeExcelText(item.ReviewNote),
		}
		for cIdx, val := range vals {
			col, _ := excelize.ColumnNumberToName(cIdx + 1)
			cell := fmt.Sprintf("%s%d", col, rowNum)
			_ = f.SetCellStr(detailSheet, cell, val)
			_ = f.SetCellStyle(detailSheet, cell, cell, wrapStyle)
		}
		verdictCell := fmt.Sprintf("D%d", rowNum)
		switch item.Verdict {
		case VerdictGap:
			_ = f.SetCellStyle(detailSheet, verdictCell, verdictCell, gapStyle)
		case VerdictPartial, VerdictNeedsReview:
			_ = f.SetCellStyle(detailSheet, verdictCell, verdictCell, partialStyle)
		case VerdictCompliant:
			_ = f.SetCellStyle(detailSheet, verdictCell, verdictCell, okStyle)
		}
	}

	colWidths := map[string]float64{
		"A": 16, "B": 18, "C": 26, "D": 14, "E": 10,
		"F": 42, "G": 12, "H": 34, "I": 18, "J": 38, "K": 40, "L": 12, "M": 22,
	}
	for col, w := range colWidths {
		_ = f.SetColWidth(detailSheet, col, col, w)
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// safeExcelText neutralizes spreadsheet formula injection (CSV/XLSX cells starting with =, +, -, @, tab, cr).
func safeExcelText(s string) string {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" {
		return ""
	}
	switch trimmed[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + trimmed
	default:
		return trimmed
	}
}

func verdictLabelCN(v string) string {
	switch v {
	case VerdictCompliant:
		return "合规"
	case VerdictPartial:
		return "部分合规"
	case VerdictGap:
		return "严重缺失/冲突"
	case VerdictNotApplicable:
		return "不适用"
	default:
		return "需人工复核"
	}
}

func severityLabelCN(s string) string {
	switch s {
	case "high":
		return "高"
	case "medium":
		return "中"
	default:
		return "低"
	}
}

func quoteStatusLabelCN(status, note string) string {
	var base string
	switch status {
	case QuoteVerified:
		base = "已核验 (verified)"
	case QuoteUnverified:
		base = "未通过 (unverified)"
	default:
		base = "无原文引述"
	}
	if note != "" {
		return base + "：" + safeExcelText(note)
	}
	return base
}

func reviewStatusLabelCN(status string) string {
	switch status {
	case ReviewAccepted:
		return "已采纳建议"
	case ReviewFalsePositive:
		return "已标记误报"
	default:
		return "待复核"
	}
}
