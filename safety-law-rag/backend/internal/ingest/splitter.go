package ingest

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

type Chunk struct {
	Content    string
	Page       int
	ChunkIndex int
	ClauseID   string
	Breadcrumb string
}

var (
	reChapterHeading = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(第[一二三四五六七八九十百千万零〇\d]+章(?:\s+.*)?)(?:\*\*)?$`)
	reSectionHeading = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(第[一二三四五六七八九十百千万零〇\d]+节(?:\s+.*)?)(?:\*\*)?$`)
	reAppendix       = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(附[录则][A-Za-z一二三四五六七八九十\d]*(?:\s+.*)?)(?:\*\*)?$`)
	reArticleStart   = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(第[一二三四五六七八九十百千万零〇\d]+条)(?:\*\*)?(?:\s*(.*))?$`)

	// Strict GB national standard headings at start of line:
	// e.g. "5 动火作业", "5.1 作业分级", "5.1.5 动火分析..."
	reGBTopHeading = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(\d{1,2})\s+([\p{Han}A-Za-z][^\n]{1,40})(?:\*\*)?$`)
	reGBSubClause  = regexp.MustCompile(`^(?:#{1,4}\s*)?(?:\*\*)?(\d{1,2}\.\d{1,2}(?:\.\d{1,2}){0,2})(?:\*\*)?(?:\s+(.*))?$`)
)

func SplitText(text string, size, overlap int) []Chunk {
	return SplitTextWithContext("", "", text, size, overlap)
}

// SplitTextWithContext splits statutory laws ("第X章/节/条") or GB standards ("5 / 5.1 / 5.1.5")
// while keeping Content clean (no injected prefixes) and storing structural path in Breadcrumb.
func SplitTextWithContext(docTitle, docCode, text string, size, overlap int) []Chunk {
	text = normalizeNewlines(strings.TrimSpace(text))
	if text == "" {
		return nil
	}
	if size <= 0 {
		size = 1000
	}
	if overlap < 0 {
		overlap = 0
	}
	if size <= overlap {
		overlap = size / 5
	}

	rootLabel := strings.TrimSpace(docCode)
	if rootLabel == "" {
		cleanTitle := strings.TrimSpace(docTitle)
		cleanTitle = strings.TrimSuffix(cleanTitle, filepath.Ext(cleanTitle))
		rootLabel = cleanTitle
	}

	if chunks := splitByStatuteArticles(rootLabel, text, size, overlap); len(chunks) > 0 {
		return chunks
	}
	if chunks := splitByGBClauses(rootLabel, text, size, overlap); len(chunks) > 0 {
		return chunks
	}
	return splitByWindow(rootLabel, "", text, size, overlap)
}

func splitByStatuteArticles(rootLabel, text string, size, overlap int) []Chunk {
	lines := strings.Split(text, "\n")
	articleCount := 0
	for _, raw := range lines {
		if reArticleStart.MatchString(strings.TrimSpace(raw)) {
			articleCount++
		}
	}
	if articleCount < 2 {
		return nil
	}

	var (
		chunks         []Chunk
		chapter        string
		section        string
		currentClause  string
		currentLines   []string
		preambleLines  []string
		startedArticle bool
	)

	flush := func(clauseID string, bodyLines []string, chap, sec string) {
		body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
		if body == "" {
			return
		}
		bc := buildBreadcrumb(rootLabel, chap, sec, clauseID)
		subChunks := subdivideClause(body, clauseID, bc, size, overlap)
		for _, sc := range subChunks {
			sc.ChunkIndex = len(chunks)
			chunks = append(chunks, sc)
		}
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if m := reChapterHeading.FindStringSubmatch(trimmed); len(m) > 1 {
			if startedArticle {
				flush(currentClause, currentLines, chapter, section)
				currentClause = ""
				currentLines = nil
			} else if len(preambleLines) > 0 {
				flush("前言", preambleLines, "", "")
				preambleLines = nil
			}
			chapter = cleanHeading(m[1])
			section = ""
			continue
		}
		if m := reSectionHeading.FindStringSubmatch(trimmed); len(m) > 1 {
			if startedArticle {
				flush(currentClause, currentLines, chapter, section)
				currentClause = ""
				currentLines = nil
			}
			section = cleanHeading(m[1])
			continue
		}
		if m := reAppendix.FindStringSubmatch(trimmed); len(m) > 1 {
			if startedArticle {
				flush(currentClause, currentLines, chapter, section)
				currentClause = ""
				currentLines = nil
			}
			chapter = cleanHeading(m[1])
			section = ""
			continue
		}
		if m := reArticleStart.FindStringSubmatch(trimmed); len(m) > 1 {
			if !startedArticle && len(preambleLines) > 0 {
				flush("前言", preambleLines, "", "")
				preambleLines = nil
			}
			if startedArticle {
				flush(currentClause, currentLines, chapter, section)
			}
			startedArticle = true
			currentClause = strings.TrimSpace(m[1])
			currentLines = []string{raw}
			continue
		}

		if startedArticle {
			currentLines = append(currentLines, raw)
		} else {
			preambleLines = append(preambleLines, raw)
		}
	}

	if startedArticle {
		flush(currentClause, currentLines, chapter, section)
	}
	return chunks
}

func splitByGBClauses(rootLabel, text string, size, overlap int) []Chunk {
	lines := strings.Split(text, "\n")
	subClauseCount := 0
	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if isGBClauseLine(trimmed) {
			subClauseCount++
		}
	}
	if subClauseCount < 2 {
		return nil
	}

	var (
		chunks        []Chunk
		level1        string
		level2        string
		currentClause string
		currentLines  []string
		preambleLines []string
		startedClause bool
	)

	flush := func(clauseID string, bodyLines []string, l1, l2 string) {
		body := strings.TrimSpace(strings.Join(bodyLines, "\n"))
		if body == "" {
			return
		}
		bc := buildBreadcrumb(rootLabel, l1, l2, clauseID)
		subChunks := subdivideClause(body, clauseID, bc, size, overlap)
		for _, sc := range subChunks {
			sc.ChunkIndex = len(chunks)
			chunks = append(chunks, sc)
		}
	}

	for _, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		if m := reAppendix.FindStringSubmatch(trimmed); len(m) > 1 {
			if startedClause {
				flush(currentClause, currentLines, level1, level2)
				currentClause = ""
				currentLines = nil
			}
			level1 = cleanHeading(m[1])
			level2 = ""
			startedClause = true
			currentClause = cleanHeading(m[1])
			currentLines = []string{raw}
			continue
		}
		if m := reGBTopHeading.FindStringSubmatch(trimmed); len(m) > 2 && !looksLikeBodySentence(m[2]) {
			if startedClause {
				flush(currentClause, currentLines, level1, level2)
				currentClause = ""
				currentLines = nil
			} else if len(preambleLines) > 0 {
				flush("前言", preambleLines, "", "")
				preambleLines = nil
			}
			level1 = cleanHeading(m[1] + " " + m[2])
			level2 = ""
			continue
		}
		if m := reGBSubClause.FindStringSubmatch(trimmed); len(m) > 1 && isGBClauseLine(trimmed) {
			if !startedClause && len(preambleLines) > 0 {
				flush("前言", preambleLines, "", "")
				preambleLines = nil
			}
			if startedClause {
				flush(currentClause, currentLines, level1, level2)
			}
			clauseNo := m[1]
			rest := strings.TrimSpace(m[2])
			depth := strings.Count(clauseNo, ".") + 1
			if depth == 2 && rest != "" && !looksLikeBodySentence(rest) && len([]rune(rest)) <= 32 {
				level2 = cleanHeading(clauseNo + " " + rest)
			}
			startedClause = true
			currentClause = clauseNo
			currentLines = []string{raw}
			continue
		}

		if startedClause {
			currentLines = append(currentLines, raw)
		} else {
			preambleLines = append(preambleLines, raw)
		}
	}

	if startedClause {
		flush(currentClause, currentLines, level1, level2)
	}
	return chunks
}

func isGBClauseLine(trimmed string) bool {
	m := reGBSubClause.FindStringSubmatch(trimmed)
	if len(m) < 2 {
		return false
	}
	clauseNo := m[1]
	// Reject date-like patterns such as "2022.10.1" (first segment > 30).
	parts := strings.Split(clauseNo, ".")
	if len(parts) < 2 || len(parts[0]) > 2 {
		return false
	}
	return true
}

func looksLikeBodySentence(text string) bool {
	return strings.ContainsAny(text, "。；！？")
}

func subdivideClause(body, clauseID, breadcrumb string, size, overlap int) []Chunk {
	rs := []rune(body)
	if len(rs) <= size {
		return []Chunk{{
			Content:    body,
			Page:       0,
			ClauseID:   clauseID,
			Breadcrumb: breadcrumb,
		}}
	}

	// Prefer splitting along newline/paragraph boundaries first so clauses don't break mid-sentence.
	paras := strings.Split(body, "\n")
	var chunks []Chunk
	var cur strings.Builder
	for _, p := range paras {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if cur.Len() > 0 && len([]rune(cur.String()))+len([]rune(p))+1 > size {
			chunks = append(chunks, Chunk{
				Content:    strings.TrimSpace(cur.String()),
				Page:       0,
				ClauseID:   clauseID,
				Breadcrumb: breadcrumb,
			})
			cur.Reset()
		}
		if len([]rune(p)) > size {
			if cur.Len() > 0 {
				chunks = append(chunks, Chunk{
					Content:    strings.TrimSpace(cur.String()),
					Page:       0,
					ClauseID:   clauseID,
					Breadcrumb: breadcrumb,
				})
				cur.Reset()
			}
			win := splitByWindow("", clauseID, p, size, overlap)
			for _, w := range win {
				w.Breadcrumb = breadcrumb
				chunks = append(chunks, w)
			}
			continue
		}
		if cur.Len() > 0 {
			cur.WriteString("\n")
		}
		cur.WriteString(p)
	}
	if cur.Len() > 0 {
		chunks = append(chunks, Chunk{
			Content:    strings.TrimSpace(cur.String()),
			Page:       0,
			ClauseID:   clauseID,
			Breadcrumb: breadcrumb,
		})
	}
	return chunks
}

func splitByWindow(rootLabel, clauseID, text string, size, overlap int) []Chunk {
	rs := []rune(text)
	if len(rs) == 0 {
		return nil
	}
	bc := buildBreadcrumb(rootLabel, "", "", clauseID)
	var chunks []Chunk
	start := 0
	index := 0
	for start < len(rs) {
		end := start + size
		if end > len(rs) {
			end = len(rs)
		}
		content := strings.TrimSpace(string(rs[start:end]))
		if content != "" {
			chunks = append(chunks, Chunk{
				Content:    content,
				Page:       0,
				ChunkIndex: index,
				ClauseID:   clauseID,
				Breadcrumb: bc,
			})
			index++
		}
		if end >= len(rs) {
			break
		}
		next := end - overlap
		if next <= start {
			next = end
		}
		start = next
	}
	return chunks
}

func buildBreadcrumb(parts ...string) string {
	clean := make([]string, 0, len(parts))
	seen := map[string]bool{}
	for _, p := range parts {
		p = cleanHeading(p)
		if p == "" || seen[p] {
			continue
		}
		seen[p] = true
		clean = append(clean, p)
	}
	if len(clean) == 0 {
		return ""
	}
	return fmt.Sprintf("[%s]", strings.Join(clean, " > "))
}

func cleanHeading(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimLeft(s, "#")
	s = strings.Trim(s, "* ")
	return strings.TrimSpace(s)
}

func normalizeNewlines(text string) string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	return text
}
