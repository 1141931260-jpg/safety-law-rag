package rag

import (
	"regexp"
	"sort"
	"strconv"
	"strings"
)

type VerificationResult struct {
	HasCitations      bool     `json:"has_citations"`
	CitedIndices      []int    `json:"cited_indices"`
	UnverifiedRefs    []int    `json:"unverified_refs"`
	UnverifiedClauses []string `json:"unverified_clauses"`
	Verified          bool     `json:"verified"`
}

var (
	reInlineRefBracket = regexp.MustCompile(`\[\s*(?:来源)?\s*(\d+)\s*\]`)
	reInlineRefParen   = regexp.MustCompile(`[（(]来源\s*(\d+)`)
	reAnswerArticle    = regexp.MustCompile(`第[一二三四五六七八九十百千万零〇\d]+条`)
	reAnswerGBClause   = regexp.MustCompile(`\b(\d{1,2}\.\d{1,2}(?:\.\d{1,2}){0,2})\b`)
)

// VerifyAnswer performs post-hoc verification on LLM output:
// 1. Validates every [N] / (来源N) reference is within [1, len(citations)].
// 2. Checks that specific article/clause numbers cited in the answer actually exist in the retrieved evidence.
func VerifyAnswer(answer string, citations []Citation, rejected bool) VerificationResult {
	if rejected {
		return VerificationResult{
			HasCitations:      false,
			CitedIndices:      []int{},
			UnverifiedRefs:    []int{},
			UnverifiedClauses: []string{},
			Verified:          true,
		}
	}

	validSet := map[int]bool{}
	invalidSet := map[int]bool{}
	collectRef := func(raw string) {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return
		}
		if n <= len(citations) {
			validSet[n] = true
		} else {
			invalidSet[n] = true
		}
	}

	for _, m := range reInlineRefBracket.FindAllStringSubmatch(answer, -1) {
		if len(m) > 1 {
			collectRef(m[1])
		}
	}
	for _, m := range reInlineRefParen.FindAllStringSubmatch(answer, -1) {
		if len(m) > 1 {
			collectRef(m[1])
		}
	}

	cited := make([]int, 0, len(validSet))
	for n := range validSet {
		cited = append(cited, n)
	}
	sort.Ints(cited)

	unverifiedRefs := make([]int, 0, len(invalidSet))
	for n := range invalidSet {
		unverifiedRefs = append(unverifiedRefs, n)
	}
	sort.Ints(unverifiedRefs)

	// Build corpus string from retrieved citations to verify mentioned clause/article numbers.
	var evidenceBuf strings.Builder
	for _, c := range citations {
		evidenceBuf.WriteString(c.Title)
		evidenceBuf.WriteString(" ")
		evidenceBuf.WriteString(c.DocCode)
		evidenceBuf.WriteString(" ")
		evidenceBuf.WriteString(c.ClauseID)
		evidenceBuf.WriteString(" ")
		evidenceBuf.WriteString(c.Breadcrumb)
		evidenceBuf.WriteString(" ")
		evidenceBuf.WriteString(c.Content)
		evidenceBuf.WriteString("\n")
	}
	evidence := evidenceBuf.String()

	unverifiedClauseSet := map[string]bool{}
	for _, art := range reAnswerArticle.FindAllString(answer, -1) {
		if !strings.Contains(evidence, art) {
			unverifiedClauseSet[art] = true
		}
	}
	for _, m := range reAnswerGBClause.FindAllStringSubmatch(answer, -1) {
		if len(m) < 2 {
			continue
		}
		clause := m[1]
		// Avoid flagging decimal quantities like "0.5" (requires at least 2 dots or leading non-zero section with >=1 dot in GB style)
		if strings.HasPrefix(clause, "0.") {
			continue
		}
		if !strings.Contains(evidence, clause) {
			unverifiedClauseSet[clause] = true
		}
	}

	unverifiedClauses := make([]string, 0, len(unverifiedClauseSet))
	for cl := range unverifiedClauseSet {
		unverifiedClauses = append(unverifiedClauses, cl)
	}
	sort.Strings(unverifiedClauses)

	hasCitations := len(cited) > 0
	verified := hasCitations && len(unverifiedRefs) == 0 && len(unverifiedClauses) == 0
	return VerificationResult{
		HasCitations:      hasCitations,
		CitedIndices:      cited,
		UnverifiedRefs:    unverifiedRefs,
		UnverifiedClauses: unverifiedClauses,
		Verified:          verified,
	}
}
