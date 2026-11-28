package rag

import (
	"context"
	"log"
	"sort"
	"strings"

	"safety-law-rag/backend/internal/config"
	"safety-law-rag/backend/internal/db"
)

const RefusalAnswer = "知识库中未找到明确依据。当前问题在现行有效法规库中的检索相关性低于安全阈值，为避免编造条款，系统已停止生成。请补充相关法规文件或换用更具体的条款名称重试。"

type candidate struct {
	chunk       db.Chunk
	exactRank   int
	bm25Rank    int
	denseRank   int
	bm25Score   float64
	denseScore  float64
	rrfScore    float64
	rerankScore float64
}

func (s *Service) retrieve(ctx context.Context, analysis QueryAnalysis) ([]db.Chunk, []Citation, RetrievalTrace, error) {
	trace := RetrievalTrace{
		Query:            analysis,
		IncludeAbolished: analysis.IncludeAbolished,
	}
	query := normalizeForSearch(analysis.RewrittenQuestion)

	topK := s.Config.RagTopK
	if topK <= 0 {
		topK = 5
	}
	candidateK := s.Config.RagCandidateK
	if candidateK < topK*2 {
		candidateK = 20
	}

	byID := make(map[string]*candidate)
	upsertCand := func(c db.Chunk) *candidate {
		if existing, ok := byID[c.ID]; ok {
			return existing
		}
		cand := &candidate{chunk: c}
		byID[c.ID] = cand
		return cand
	}

	// 1. Exact article/clause lookup in SQLite
	exactChunks, err := s.exactRetrieve(query, analysis.IncludeAbolished)
	if err != nil {
		return nil, nil, trace, err
	}
	trace.ExactCount = len(exactChunks)
	for i, c := range exactChunks {
		cand := upsertCand(c)
		cand.exactRank = i + 1
	}

	// 2. Pure-Go BM25 retrieval over SQLite chunks
	bm25Hits, err := s.bm25.Search(s.DB, query, candidateK, analysis.IncludeAbolished)
	if err != nil {
		log.Printf("bm25 search warning: %v", err)
	}
	trace.BM25Count = len(bm25Hits)
	for i, hit := range bm25Hits {
		cand := upsertCand(hit.chunk)
		cand.bm25Rank = i + 1
		cand.bm25Score = hit.score
		if hit.score > trace.TopBM25Score {
			trace.TopBM25Score = hit.score
		}
	}

	// 3. Dense vector search in Qdrant (with SQLite law_status truth verification).
	// If embedding/Qdrant is unconfigured or temporarily unavailable, degrade gracefully to Exact + BM25.
	denseRank := 0
	if s.Embedder != nil && s.VectorDB != nil {
		vector, embedErr := s.Embedder.Embed(ctx, query)
		if embedErr != nil {
			log.Printf("embedding unavailable, falling back to exact+BM25: %v", embedErr)
			trace.VectorDegraded = true
		} else {
			vectorResults, searchErr := s.VectorDB.SearchWithFilter(ctx, vector, candidateK, analysis.IncludeAbolished)
			if searchErr != nil {
				log.Printf("qdrant search unavailable, falling back to exact+BM25: %v", searchErr)
				trace.VectorDegraded = true
			} else {
				for _, r := range vectorResults {
					c, ok := s.loadChunkByID(r.ChunkID, analysis.IncludeAbolished)
					if !ok {
						continue
					}
					denseRank++
					cand := upsertCand(c)
					cand.denseRank = denseRank
					cand.denseScore = r.Score
					if r.Score > trace.TopDenseScore {
						trace.TopDenseScore = r.Score
					}
				}
			}
		}
	} else {
		trace.VectorDegraded = true
	}
	trace.VectorCount = denseRank

	if len(byID) == 0 {
		trace.Rejected = true
		trace.RejectReason = "empty_retrieval"
		return nil, []Citation{}, trace, nil
	}

	// 4. RRF fusion (k = 60) with deduplication by normalized content
	const rrfK = 60.0
	fused := make([]*candidate, 0, len(byID))
	for _, cand := range byID {
		var rrf float64
		if cand.exactRank > 0 {
			rrf += 2.0 / (rrfK + float64(cand.exactRank))
		}
		if cand.bm25Rank > 0 {
			rrf += 1.0 / (rrfK + float64(cand.bm25Rank))
		}
		if cand.denseRank > 0 {
			rrf += 1.2 / (rrfK + float64(cand.denseRank))
		}
		cand.rrfScore = rrf
		fused = append(fused, cand)
	}

	sort.Slice(fused, func(i, j int) bool {
		if fused[i].rrfScore == fused[j].rrfScore {
			return fused[i].denseScore > fused[j].denseScore
		}
		return fused[i].rrfScore > fused[j].rrfScore
	})

	deduped := make([]*candidate, 0, len(fused))
	seenContent := make(map[string]bool)
	for _, cand := range fused {
		key := citationContentKey(cand.chunk)
		if seenContent[key] {
			continue
		}
		seenContent[key] = true
		deduped = append(deduped, cand)
	}

	// Cap candidates fed into optional Reranker
	rerankPoolLimit := 15
	if rerankPoolLimit < topK {
		rerankPoolLimit = topK
	}
	if len(deduped) > rerankPoolLimit {
		deduped = deduped[:rerankPoolLimit]
	}

	// 5. Optional Rerank API
	selected := deduped
	if s.Reranker != nil && s.Reranker.Enabled() && len(deduped) > 0 {
		docs := make([]string, len(deduped))
		for i, cand := range deduped {
			if cand.chunk.Breadcrumb != "" {
				docs[i] = cand.chunk.Breadcrumb + "\n" + cand.chunk.Content
			} else {
				docs[i] = cand.chunk.Content
			}
		}
		rerankResults, rErr := s.Reranker.Rerank(ctx, query, docs, topK)
		if rErr != nil {
			log.Printf("rerank api warning (falling back to RRF): %v", rErr)
		} else if len(rerankResults) > 0 {
			trace.RerankUsed = true
			trace.RerankModel = s.Reranker.ModelName()
			reranked := make([]*candidate, 0, len(rerankResults))
			for _, rr := range rerankResults {
				if rr.Index < 0 || rr.Index >= len(deduped) {
					continue
				}
				cand := deduped[rr.Index]
				cand.rerankScore = rr.Score
				if rr.Score > trace.TopRerankScore {
					trace.TopRerankScore = rr.Score
				}
				reranked = append(reranked, cand)
			}
			sort.Slice(reranked, func(i, j int) bool {
				return reranked[i].rerankScore > reranked[j].rerankScore
			})
			selected = reranked
		}
	}

	if len(selected) > topK {
		selected = selected[:topK]
	}

	// 6. Low-score Refusal Gate (calibrated across exact / rerank / dense / bm25)
	if trace.RerankUsed {
		trace.TopScore = trace.TopRerankScore
	} else if trace.TopDenseScore > 0 {
		trace.TopScore = trace.TopDenseScore
	} else {
		trace.TopScore = trace.TopBM25Score
	}

	if shouldRefuse(trace, s.Config) {
		trace.Rejected = true
		if trace.RerankUsed {
			trace.RejectReason = "low_rerank_score"
		} else {
			trace.RejectReason = "low_hybrid_score"
		}
		return nil, []Citation{}, trace, nil
	}

	chunks := make([]db.Chunk, 0, len(selected))
	citations := make([]Citation, 0, len(selected))
	for _, cand := range selected {
		c := cand.chunk
		chunks = append(chunks, c)

		primaryScore := cand.denseScore
		scoreSource := "rrf"
		if trace.RerankUsed {
			primaryScore = cand.rerankScore
			scoreSource = "rerank"
		} else if cand.exactRank > 0 {
			primaryScore = 1.0
			scoreSource = "exact"
		} else if primaryScore == 0 && cand.bm25Score > 0 {
			primaryScore = cand.rrfScore
			scoreSource = "bm25"
		}

		preview := []rune(c.Content)
		if len(preview) > 220 {
			preview = preview[:220]
		}
		citations = append(citations, Citation{
			DocumentID:     c.DocumentID,
			Title:          c.Title,
			DocCode:        c.DocCode,
			ClauseID:       c.ClauseID,
			Breadcrumb:     c.Breadcrumb,
			EffectiveDate:  c.EffectiveDate,
			LawStatus:      c.LawStatus,
			Page:           c.Page,
			ChunkID:        c.ID,
			ChunkIndex:     c.ChunkIndex,
			Content:        c.Content,
			ContentPreview: string(preview),
			Score:          primaryScore,
			DenseScore:     cand.denseScore,
			BM25Score:      cand.bm25Score,
			RRFScore:       cand.rrfScore,
			RerankScore:    cand.rerankScore,
			ScoreSource:    scoreSource,
		})
	}
	trace.FinalCount = len(chunks)
	return chunks, citations, trace, nil
}

func shouldRefuse(trace RetrievalTrace, cfg config.Config) bool {
	if trace.ExactCount > 0 {
		return false
	}
	if trace.RerankUsed {
		if cfg.RagMinRerankScore > 0 && trace.TopRerankScore < cfg.RagMinRerankScore {
			return true
		}
		return false
	}
	minVec := cfg.RagMinVectorScore
	minBM25 := cfg.RagMinBM25Score
	if minVec <= 0 && minBM25 <= 0 {
		return false
	}
	vecWeak := minVec > 0 && trace.TopDenseScore < minVec
	bm25Weak := minBM25 > 0 && trace.TopBM25Score < minBM25
	// Refuse only when BOTH semantic similarity and lexical BM25 fail their thresholds.
	return vecWeak && bm25Weak
}

func (s *Service) loadChunkByID(chunkID string, includeAbolished bool) (db.Chunk, bool) {
	var c db.Chunk
	var filePath string
	err := s.DB.QueryRow(`SELECT c.id, c.document_id, c.content, c.page, c.chunk_index,
		COALESCE(c.clause_id,''), COALESCE(c.breadcrumb,''), COALESCE(c.metadata,''),
		d.title, d.file_path, COALESCE(d.doc_code,''), COALESCE(d.effective_date,''), COALESCE(d.law_status,'active')
		FROM chunks c JOIN documents d ON d.id = c.document_id WHERE c.id = ?`, chunkID).
		Scan(
			&c.ID, &c.DocumentID, &c.Content, &c.Page, &c.ChunkIndex,
			&c.ClauseID, &c.Breadcrumb, &c.Metadata,
			&c.Title, &filePath, &c.DocCode, &c.EffectiveDate, &c.LawStatus,
		)
	if err != nil {
		return db.Chunk{}, false
	}
	if !includeAbolished && strings.EqualFold(c.LawStatus, "abolished") {
		return db.Chunk{}, false
	}
	c.Title = recoverTitle(c.Title, filePath)
	return c, true
}

func (s *Service) exactRetrieve(question string, includeAbolished bool) ([]db.Chunk, error) {
	clause := extractArticleNo(question)
	if clause == "" {
		return nil, nil
	}
	docTitle := s.matchDocumentTitle(question)

	query := `SELECT c.id, c.document_id, c.content, c.page, c.chunk_index,
		COALESCE(c.clause_id,''), COALESCE(c.breadcrumb,''), COALESCE(c.metadata,''),
		d.title, d.file_path, COALESCE(d.doc_code,''), COALESCE(d.effective_date,''), COALESCE(d.law_status,'active')
		FROM chunks c JOIN documents d ON d.id = c.document_id
		WHERE (c.clause_id = ? OR c.content LIKE ?)`
	args := []any{clause, "%" + clause + "%"}
	if !includeAbolished {
		query += ` AND COALESCE(d.law_status,'active') != 'abolished'`
	}
	if docTitle != "" {
		query += ` AND (d.title LIKE ? OR d.doc_code LIKE ?)`
		args = append(args, "%"+docTitle+"%", "%"+docTitle+"%")
	}
	query += ` ORDER BY CASE WHEN c.clause_id = ? THEN 0 ELSE 1 END, instr(c.content, ?), d.created_at DESC, c.chunk_index LIMIT 5`
	args = append(args, clause, clause)

	rows, err := s.DB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var chunks []db.Chunk
	for rows.Next() {
		var c db.Chunk
		var filePath string
		if err := rows.Scan(
			&c.ID, &c.DocumentID, &c.Content, &c.Page, &c.ChunkIndex,
			&c.ClauseID, &c.Breadcrumb, &c.Metadata,
			&c.Title, &filePath, &c.DocCode, &c.EffectiveDate, &c.LawStatus,
		); err != nil {
			return nil, err
		}
		c.Title = recoverTitle(c.Title, filePath)
		chunks = append(chunks, c)
	}
	return chunks, rows.Err()
}
