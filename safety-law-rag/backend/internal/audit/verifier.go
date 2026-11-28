package audit

import (
	"fmt"
	"strings"
	"unicode"
)

type modelFindingOutput struct {
	RuleID      string `json:"rule_id"`
	Verdict     string `json:"verdict"`
	Severity    string `json:"severity"`
	SOPAnchor   string `json:"sop_anchor"`
	SOPQuote    string `json:"sop_quote"`
	GapAnalysis string `json:"gap_analysis"`
	Suggestion  string `json:"suggestion"`
}

// VerifyAndNormalizeFinding enforces the two hard code-level guardrails:
// 1. Zero hallucinated regulations: StandardCode, ClauseID, RuleTitle, OfficialText are ALWAYS
//    overwritten from the local checklist rule by rule_id.
// 2. Anti-tampering SOP quote check: verifies sop_quote actually appears in the cited [Pxxxx]/[TxxRxx]
//    block (exact normalized substring or bigram Dice similarity >= 0.85), otherwise marks unverified.
func VerifyAndNormalizeFinding(rule ChecklistRule, raw modelFindingOutput, blocks []AnchoredBlock) AuditFinding {
	verdict := normalizeVerdict(raw.Verdict)
	severity := normalizeSeverity(raw.Severity, rule.DefaultSeverity)
	anchor := normalizeAnchor(raw.SOPAnchor)
	quote := strings.TrimSpace(raw.SOPQuote)

	quoteStatus, quoteNote := verifySOPQuote(verdict, anchor, quote, blocks)

	return AuditFinding{
		RuleID:       rule.RuleID,
		SortOrder:    rule.SortOrder,
		StandardCode: rule.StandardCode,
		ClauseID:     rule.ClauseID,
		RuleTitle:    rule.Title,
		OfficialText: rule.OfficialText, // Hard guardrail 1: strictly from DB checklist
		Verdict:      verdict,
		Severity:     severity,
		SOPAnchor:    anchor,
		SOPQuote:     quote,
		QuoteStatus:  quoteStatus, // Hard guardrail 2: verified by code
		QuoteNote:    quoteNote,
		GapAnalysis:  strings.TrimSpace(raw.GapAnalysis),
		Suggestion:   strings.TrimSpace(raw.Suggestion),
		ReviewStatus: ReviewPending,
	}
}

func verifySOPQuote(verdict, anchor, quote string, blocks []AnchoredBlock) (string, string) {
	// Missing requirements naturally have no SOP text to cite; do not falsely mark unverified.
	if quote == "" && anchor == "" {
		if verdict == VerdictGap || verdict == VerdictNotApplicable || verdict == VerdictNeedsReview {
			return QuoteNotApplicable, "SOP 未涉及该项要求，无对应原文引述"
		}
		return QuoteUnverified, "模型判定合规/部分合规但未提供 SOP 锚点与原句"
	}

	if anchor == "" {
		return QuoteUnverified, "缺少 SOP 段落锚点（如 P0001）"
	}

	byAnchor := make(map[string]AnchoredBlock, len(blocks))
	for _, blk := range blocks {
		byAnchor[strings.ToUpper(blk.Anchor)] = blk
	}

	target, exists := byAnchor[anchor]
	if !exists {
		return QuoteUnverified, fmt.Sprintf("引用的锚点 [%s] 不存在于解析后的 SOP 文本中", anchor)
	}

	if quote == "" {
		return QuoteVerified, ""
	}

	normTarget := normalizeForQuoteMatch(target.Text)
	normQuote := normalizeForQuoteMatch(quote)
	if normQuote == "" {
		return QuoteVerified, ""
	}

	if strings.Contains(normTarget, normQuote) {
		return QuoteVerified, ""
	}

	sim := bestWindowDiceSimilarity(normTarget, normQuote)
	if sim >= 0.85 {
		return QuoteVerified, ""
	}

	// Check if quote actually lives in a different block to give a helpful diagnostic note.
	for _, blk := range blocks {
		if strings.EqualFold(blk.Anchor, anchor) {
			continue
		}
		if strings.Contains(normalizeForQuoteMatch(blk.Text), normQuote) {
			return QuoteUnverified, fmt.Sprintf("引文未出现在 [%s]，但疑似位于 [%s]", anchor, blk.Anchor)
		}
	}

	return QuoteUnverified, fmt.Sprintf("引文与 [%s] 原文相似度偏低 (%.0f%%)，请人工核对", anchor, sim*100)
}

func normalizeAnchor(anchor string) string {
	anchor = strings.TrimSpace(anchor)
	anchor = strings.Trim(anchor, "[]【】 ")
	return strings.ToUpper(anchor)
}

func normalizeVerdict(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case VerdictCompliant:
		return VerdictCompliant
	case VerdictPartial:
		return VerdictPartial
	case VerdictGap, "non_compliant", "missing", "violation":
		return VerdictGap
	case VerdictNotApplicable, "n/a", "na":
		return VerdictNotApplicable
	default:
		return VerdictNeedsReview
	}
}

func normalizeSeverity(sev, fallback string) string {
	switch strings.ToLower(strings.TrimSpace(sev)) {
	case "high", "critical":
		return "high"
	case "medium", "moderate":
		return "medium"
	case "low", "info":
		return "low"
	default:
		if fallback != "" {
			return fallback
		}
		return "medium"
	}
}

func normalizeForQuoteMatch(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsSpace(r) || unicode.IsPunct(r) || unicode.IsSymbol(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// bestWindowDiceSimilarity computes the max Dice coefficient over character bigrams
// between quote and sliding windows of target (for partial-sentence quotes inside long paragraphs).
func bestWindowDiceSimilarity(target, quote string) float64 {
	qRunes := []rune(quote)
	tRunes := []rune(target)
	if len(qRunes) == 0 || len(tRunes) == 0 {
		return 0
	}
	if len(qRunes) == 1 {
		if strings.ContainsRune(target, qRunes[0]) {
			return 1
		}
		return 0
	}
	if len(tRunes) <= len(qRunes)+4 {
		return bigramDice(tRunes, qRunes)
	}

	qBigrams := runeBigrams(qRunes)
	winLen := len(qRunes)
	best := 0.0
	step := 1
	if len(tRunes) > 300 {
		step = 2
	}
	for start := 0; start <= len(tRunes)-winLen; start += step {
		score := bigramDiceWithPrecomputed(tRunes[start:start+winLen], qBigrams)
		if score > best {
			best = score
			if best >= 0.98 {
				return best
			}
		}
	}
	return best
}

func runeBigrams(rs []rune) map[string]int {
	m := make(map[string]int, len(rs))
	for i := 0; i < len(rs)-1; i++ {
		m[string(rs[i:i+2])]++
	}
	return m
}

func bigramDice(a, b []rune) float64 {
	return bigramDiceWithPrecomputed(a, runeBigrams(b))
}

func bigramDiceWithPrecomputed(a []rune, bMap map[string]int) float64 {
	if len(a) < 2 || len(bMap) == 0 {
		return 0
	}
	aMap := runeBigrams(a)
	inter := 0
	aTotal := 0
	for k, c := range aMap {
		aTotal += c
		if bc, ok := bMap[k]; ok {
			if c < bc {
				inter += c
			} else {
				inter += bc
			}
		}
	}
	bTotal := 0
	for _, c := range bMap {
		bTotal += c
	}
	if aTotal+bTotal == 0 {
		return 0
	}
	return float64(2*inter) / float64(aTotal+bTotal)
}
