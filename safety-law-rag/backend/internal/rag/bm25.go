package rag

import (
	"database/sql"
	"math"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"

	"safety-law-rag/backend/internal/db"
)

type bm25Doc struct {
	chunk  db.Chunk
	tf     map[string]int
	length int
}

type bm25Result struct {
	chunk db.Chunk
	score float64
}

type bm25Index struct {
	mu     sync.RWMutex
	dirty  bool
	docs   []bm25Doc
	df     map[string]int
	avgLen float64
}

func newBM25Index() *bm25Index {
	return &bm25Index{dirty: true}
}

func (idx *bm25Index) Invalidate() {
	idx.mu.Lock()
	idx.dirty = true
	idx.mu.Unlock()
}

func (idx *bm25Index) ensureBuilt(database *sql.DB) error {
	idx.mu.RLock()
	if !idx.dirty {
		idx.mu.RUnlock()
		return nil
	}
	idx.mu.RUnlock()

	idx.mu.Lock()
	defer idx.mu.Unlock()
	if !idx.dirty {
		return nil
	}

	rows, err := database.Query(`SELECT c.id, c.document_id, c.content, c.page, c.chunk_index,
		COALESCE(c.clause_id,''), COALESCE(c.breadcrumb,''), COALESCE(c.metadata,''),
		d.title, d.file_path, COALESCE(d.doc_code,''), COALESCE(d.effective_date,''), COALESCE(d.law_status,'active')
		FROM chunks c JOIN documents d ON d.id = c.document_id`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var docs []bm25Doc
	df := make(map[string]int)
	totalLen := 0

	for rows.Next() {
		var c db.Chunk
		var filePath string
		if err := rows.Scan(
			&c.ID, &c.DocumentID, &c.Content, &c.Page, &c.ChunkIndex,
			&c.ClauseID, &c.Breadcrumb, &c.Metadata,
			&c.Title, &filePath, &c.DocCode, &c.EffectiveDate, &c.LawStatus,
		); err != nil {
			return err
		}
		c.Title = recoverTitle(c.Title, filePath)
		text := strings.TrimSpace(c.DocCode + " " + c.ClauseID + " " + c.Breadcrumb + " " + c.Content)
		tokens := tokenizeForBM25(text)
		tf := make(map[string]int, len(tokens))
		for _, tok := range tokens {
			tf[tok]++
		}
		for tok := range tf {
			df[tok]++
		}
		docs = append(docs, bm25Doc{chunk: c, tf: tf, length: len(tokens)})
		totalLen += len(tokens)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	avgLen := 1.0
	if len(docs) > 0 && totalLen > 0 {
		avgLen = float64(totalLen) / float64(len(docs))
	}
	idx.docs = docs
	idx.df = df
	idx.avgLen = avgLen
	idx.dirty = false
	return nil
}

func (idx *bm25Index) Search(database *sql.DB, query string, topK int, includeAbolished bool) ([]bm25Result, error) {
	if err := idx.ensureBuilt(database); err != nil {
		return nil, err
	}
	qTokens := tokenizeForBM25(query)
	if len(qTokens) == 0 {
		return nil, nil
	}

	idx.mu.RLock()
	defer idx.mu.RUnlock()

	n := float64(len(idx.docs))
	if n == 0 {
		return nil, nil
	}

	// Deduplicate query terms while keeping term weight for repeated exact identifiers.
	qFreq := make(map[string]int, len(qTokens))
	for _, t := range qTokens {
		qFreq[t]++
	}

	const k1 = 1.5
	const b = 0.75

	results := make([]bm25Result, 0, topK)
	for _, doc := range idx.docs {
		if !includeAbolished && strings.EqualFold(doc.chunk.LawStatus, "abolished") {
			continue
		}
		var score float64
		dl := float64(doc.length)
		for term := range qFreq {
			tf := float64(doc.tf[term])
			if tf == 0 {
				continue
			}
			df := float64(idx.df[term])
			idf := math.Log(1.0 + (n-df+0.5)/(df+0.5))
			denom := tf + k1*(1.0-b+b*(dl/idx.avgLen))
			score += idf * (tf * (k1 + 1.0)) / denom
		}
		if score > 0 {
			results = append(results, bm25Result{chunk: doc.chunk, score: score})
		}
	}

	sort.Slice(results, func(i, j int) bool {
		if results[i].score == results[j].score {
			return results[i].chunk.ID < results[j].chunk.ID
		}
		return results[i].score > results[j].score
	})
	if topK > 0 && len(results) > topK {
		results = results[:topK]
	}
	return results, nil
}

var (
	reSpecialClauseToken = regexp.MustCompile(`第[一二三四五六七八九十百千万零〇\d]+条|\b\d{1,2}\.\d{1,2}(?:\.\d{1,2}){0,2}\b|(?i)\b(?:GB|AQ|HG|SY|JB|JT|JGJ|DL|SH|XF)(?:/[TZ])?\s*\d{3,5}(?:-\d{4})?\b`)
	reASCIIWord          = regexp.MustCompile(`[a-z0-9]+(?:[./-][a-z0-9]+)*`)
)

// tokenizeForBM25 produces high-precision tokens for Chinese EHS regulations:
// exact clause/standard tokens + ASCII words + CJK bigrams (with unigram fallback for single chars).
func tokenizeForBM25(text string) []string {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return nil
	}

	var tokens []string
	// Preserve high-value regulatory identifiers verbatim.
	for _, m := range reSpecialClauseToken.FindAllString(lower, -1) {
		norm := strings.ReplaceAll(m, " ", "")
		tokens = append(tokens, norm, norm) // Slight boost for exact clause/standard identifiers
	}

	for _, w := range reASCIIWord.FindAllString(lower, -1) {
		if len(w) >= 2 {
			tokens = append(tokens, w)
		}
	}

	var hanRun []rune
	flushHan := func() {
		if len(hanRun) == 0 {
			return
		}
		if len(hanRun) == 1 {
			if !isStopHan(hanRun[0]) {
				tokens = append(tokens, string(hanRun))
			}
		} else {
			for i := 0; i < len(hanRun)-1; i++ {
				bg := string(hanRun[i : i+2])
				if !isStopBigram(bg) {
					tokens = append(tokens, bg)
				}
			}
		}
		hanRun = hanRun[:0]
	}

	for _, r := range lower {
		if unicode.Is(unicode.Han, r) {
			hanRun = append(hanRun, r)
		} else {
			flushHan()
		}
	}
	flushHan()
	return tokens
}

func isStopHan(r rune) bool {
	switch r {
	case '的', '了', '和', '与', '或', '在', '是', '有', '为', '对', '及', '等', '吗', '呢', '吧', '啊', '么':
		return true
	default:
		return false
	}
}

func isStopBigram(bg string) bool {
	switch bg {
	case "什么", "哪些", "如何", "怎么", "请问", "一下", "可以", "是否", "规定", "要求", "相关":
		return true
	default:
		return false
	}
}
