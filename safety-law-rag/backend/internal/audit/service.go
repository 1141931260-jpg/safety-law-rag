package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"safety-law-rag/backend/internal/llm"
)

const (
	defaultBatchSize      = 5
	defaultMaxConcurrency = 4
	defaultMaxSOPRunes    = 28000
	defaultBatchTimeout   = 120 * time.Second
)

type jobBroker struct {
	mu   sync.Mutex
	subs map[chan AuditEvent]struct{}
	done bool
}

func newJobBroker() *jobBroker {
	return &jobBroker{
		subs: make(map[chan AuditEvent]struct{}),
	}
}

func (b *jobBroker) subscribe() (<-chan AuditEvent, func()) {
	ch := make(chan AuditEvent, 64)
	b.mu.Lock()
	if b.done {
		close(ch)
		b.mu.Unlock()
		return ch, func() {}
	}
	b.subs[ch] = struct{}{}
	b.mu.Unlock()

	return ch, func() {
		b.mu.Lock()
		if _, ok := b.subs[ch]; ok {
			delete(b.subs, ch)
			close(ch)
		}
		b.mu.Unlock()
	}
}

func (b *jobBroker) publish(ev AuditEvent) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return
	}
	for ch := range b.subs {
		// Non-blocking send guarantees a slow SSE client can never stall background workers.
		select {
		case ch <- ev:
		default:
		}
	}
}

func (b *jobBroker) closeAll() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.done {
		return
	}
	b.done = true
	for ch := range b.subs {
		close(ch)
		delete(b.subs, ch)
	}
}

type Service struct {
	DB             *sql.DB
	UploadDir      string
	LLM            llm.JSONClient
	BatchSize      int
	MaxConcurrency int
	BatchTimeout   time.Duration

	mu      sync.Mutex
	brokers map[string]*jobBroker
}

func NewService(database *sql.DB, uploadDir string, llmClient llm.JSONClient) *Service {
	return &Service{
		DB:             database,
		UploadDir:      uploadDir,
		LLM:            llmClient,
		BatchSize:      defaultBatchSize,
		MaxConcurrency: defaultMaxConcurrency,
		BatchTimeout:   defaultBatchTimeout,
		brokers:        make(map[string]*jobBroker),
	}
}

func (s *Service) ListChecklists() ([]ChecklistSummary, error) {
	rows, err := s.DB.Query(`SELECT standard_code, category, MAX(checklist_version), COUNT(*)
		FROM audit_checklists
		GROUP BY standard_code, category
		ORDER BY standard_code, category`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items := make([]ChecklistSummary, 0)
	for rows.Next() {
		var item ChecklistSummary
		if err := rows.Scan(&item.StandardCode, &item.Category, &item.ChecklistVersion, &item.RuleCount); err != nil {
			return nil, err
		}
		item.Description = fmt.Sprintf("%s %s核心刚性条款自查（共 %d 条重点规则）", item.StandardCode, item.Category, item.RuleCount)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *Service) LoadChecklistRules(standardCode, category string) ([]ChecklistRule, error) {
	if strings.TrimSpace(standardCode) == "" {
		standardCode = DefaultStandardCode
	}
	if strings.TrimSpace(category) == "" {
		category = DefaultCategory
	}
	rows, err := s.DB.Query(`SELECT rule_id, checklist_version, standard_code, category, clause_id, title,
		official_text, check_points, legacy_traps, default_severity, sort_order
		FROM audit_checklists
		WHERE standard_code=? AND category=?
		ORDER BY sort_order ASC, rule_id ASC`, standardCode, category)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var rules []ChecklistRule
	for rows.Next() {
		var r ChecklistRule
		var cpRaw, ltRaw string
		if err := rows.Scan(
			&r.RuleID, &r.ChecklistVersion, &r.StandardCode, &r.Category, &r.ClauseID, &r.Title,
			&r.OfficialText, &cpRaw, &ltRaw, &r.DefaultSeverity, &r.SortOrder,
		); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(cpRaw), &r.CheckPoints)
		_ = json.Unmarshal([]byte(ltRaw), &r.LegacyTraps)
		rules = append(rules, r)
	}
	return rules, rows.Err()
}

func (s *Service) CreateJob(filename, filePath, fileType, standardCode, category string) (AuditJob, error) {
	if strings.TrimSpace(standardCode) == "" {
		standardCode = DefaultStandardCode
	}
	if strings.TrimSpace(category) == "" {
		category = DefaultCategory
	}

	rules, err := s.LoadChecklistRules(standardCode, category)
	if err != nil {
		return AuditJob{}, err
	}
	if len(rules) == 0 {
		return AuditJob{}, fmt.Errorf("未找到标准 %s (%s) 对应的合规核查清单", standardCode, category)
	}

	blocks, err := ParseSOPFile(filePath)
	if err != nil {
		return AuditJob{}, err
	}
	paragraphsJSON, err := json.Marshal(blocks)
	if err != nil {
		return AuditJob{}, err
	}

	jobID := uuid.NewString()
	version := rules[0].ChecklistVersion
	_, err = s.DB.Exec(`INSERT INTO audit_jobs(
		id, filename, file_path, file_type, standard_code, category, checklist_version,
		status, paragraphs_json, total_rules
	) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		jobID, filename, filePath, fileType, standardCode, category, version,
		JobQueued, string(paragraphsJSON), len(rules),
	)
	if err != nil {
		return AuditJob{}, err
	}

	job, _, err := s.GetJobDetail(jobID)
	return job, err
}

func (s *Service) ListJobs() ([]AuditJob, error) {
	rows, err := s.DB.Query(`SELECT id, filename, file_type, standard_code, category, checklist_version,
		status, paragraphs_json, total_rules, completed_rules,
		compliant_count, partial_count, gap_count, not_applicable_count, needs_review_count,
		compliance_rate, duration_ms, prompt_tokens, completion_tokens, error_message, created_at, updated_at
		FROM audit_jobs ORDER BY created_at DESC LIMIT 30`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	jobs := make([]AuditJob, 0)
	for rows.Next() {
		job, err := scanAuditJob(rows, false)
		if err != nil {
			return nil, err
		}
		jobs = append(jobs, job)
	}
	return jobs, rows.Err()
}

func (s *Service) GetJobDetail(jobID string) (AuditJob, []AuditFinding, error) {
	row := s.DB.QueryRow(`SELECT id, filename, file_type, standard_code, category, checklist_version,
		status, paragraphs_json, total_rules, completed_rules,
		compliant_count, partial_count, gap_count, not_applicable_count, needs_review_count,
		compliance_rate, duration_ms, prompt_tokens, completion_tokens, error_message, created_at, updated_at
		FROM audit_jobs WHERE id=?`, jobID)
	job, err := scanAuditJob(row, true)
	if err != nil {
		return AuditJob{}, nil, err
	}
	findings, err := s.ListFindings(jobID)
	if err != nil {
		return AuditJob{}, nil, err
	}
	return job, findings, nil
}

func (s *Service) ListFindings(jobID string) ([]AuditFinding, error) {
	rows, err := s.DB.Query(`SELECT id, job_id, rule_id, sort_order, standard_code, clause_id, rule_title,
		official_text, verdict, severity, sop_anchor, sop_quote, quote_status, quote_note,
		gap_analysis, suggestion, review_status, review_note, created_at
		FROM audit_findings WHERE job_id=? ORDER BY sort_order ASC, rule_id ASC`, jobID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	findings := make([]AuditFinding, 0)
	for rows.Next() {
		var f AuditFinding
		if err := rows.Scan(
			&f.ID, &f.JobID, &f.RuleID, &f.SortOrder, &f.StandardCode, &f.ClauseID, &f.RuleTitle,
			&f.OfficialText, &f.Verdict, &f.Severity, &f.SOPAnchor, &f.SOPQuote, &f.QuoteStatus, &f.QuoteNote,
			&f.GapAnalysis, &f.Suggestion, &f.ReviewStatus, &f.ReviewNote, &f.CreatedAt,
		); err != nil {
			return nil, err
		}
		findings = append(findings, f)
	}
	return findings, rows.Err()
}

func (s *Service) DeleteJob(jobID string) error {
	var filePath string
	if err := s.DB.QueryRow(`SELECT file_path FROM audit_jobs WHERE id=?`, jobID).Scan(&filePath); err != nil {
		return err
	}
	res, err := s.DB.Exec(`DELETE FROM audit_jobs WHERE id=?`, jobID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return sql.ErrNoRows
	}
	if filePath != "" {
		_ = os.Remove(filePath)
	}
	return nil
}

func (s *Service) UpdateFindingReview(findingID, reviewStatus, reviewNote string) (AuditFinding, error) {
	switch reviewStatus {
	case ReviewPending, ReviewAccepted, ReviewFalsePositive:
	default:
		return AuditFinding{}, errors.New("invalid review_status: must be pending/accepted/false_positive")
	}

	res, err := s.DB.Exec(`UPDATE audit_findings SET review_status=?, review_note=? WHERE id=?`,
		reviewStatus, strings.TrimSpace(reviewNote), findingID)
	if err != nil {
		return AuditFinding{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return AuditFinding{}, sql.ErrNoRows
	}

	var f AuditFinding
	err = s.DB.QueryRow(`SELECT id, job_id, rule_id, sort_order, standard_code, clause_id, rule_title,
		official_text, verdict, severity, sop_anchor, sop_quote, quote_status, quote_note,
		gap_analysis, suggestion, review_status, review_note, created_at
		FROM audit_findings WHERE id=?`, findingID).Scan(
		&f.ID, &f.JobID, &f.RuleID, &f.SortOrder, &f.StandardCode, &f.ClauseID, &f.RuleTitle,
		&f.OfficialText, &f.Verdict, &f.Severity, &f.SOPAnchor, &f.SOPQuote, &f.QuoteStatus, &f.QuoteNote,
		&f.GapAnalysis, &f.Suggestion, &f.ReviewStatus, &f.ReviewNote, &f.CreatedAt,
	)
	return f, err
}

// Subscribe ensures a queued/interrupted job is running in a detached background goroutine,
// returns the current DB snapshot (job + already-persisted findings), and attaches a live channel
// for incremental updates until completion.
func (s *Service) Subscribe(jobID string) (AuditJob, []AuditFinding, <-chan AuditEvent, func(), error) {
	job, findings, err := s.GetJobDetail(jobID)
	if err != nil {
		return AuditJob{}, nil, nil, func() {}, err
	}

	if job.Status == JobCompleted || job.Status == JobFailed {
		return job, findings, nil, func() {}, nil
	}

	s.mu.Lock()
	broker, exists := s.brokers[jobID]
	if !exists {
		broker = newJobBroker()
		s.brokers[jobID] = broker
		ch, unsub := broker.subscribe()
		s.mu.Unlock()

		// Launch detached from any HTTP request context so browser refresh/tab switch never kills the audit.
		go s.runJobBackground(jobID, broker)
		return job, findings, ch, unsub, nil
	}
	ch, unsub := broker.subscribe()
	s.mu.Unlock()
	return job, findings, ch, unsub, nil
}

func (s *Service) runJobBackground(jobID string, broker *jobBroker) {
	defer func() {
		broker.closeAll()
		s.mu.Lock()
		delete(s.brokers, jobID)
		s.mu.Unlock()
	}()

	start := time.Now()
	job, existingFindings, err := s.GetJobDetail(jobID)
	if err != nil {
		broker.publish(AuditEvent{Type: "app_error", Data: map[string]string{"error": err.Error()}})
		return
	}

	rules, err := s.LoadChecklistRules(job.StandardCode, job.Category)
	if err != nil || len(rules) == 0 {
		msg := "未找到核查清单"
		if err != nil {
			msg = err.Error()
		}
		_, _ = s.DB.Exec(`UPDATE audit_jobs SET status=?, error_message=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, JobFailed, msg, jobID)
		broker.publish(AuditEvent{Type: "app_error", Data: map[string]string{"error": msg}})
		return
	}

	_, _ = s.DB.Exec(`UPDATE audit_jobs SET status=?, error_message='', total_rules=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
		JobRunning, len(rules), jobID)

	// Skip rules that were already completed (supports resuming an interrupted job).
	doneRuleIDs := make(map[string]bool, len(existingFindings))
	for _, f := range existingFindings {
		doneRuleIDs[f.RuleID] = true
	}
	pendingRules := make([]ChecklistRule, 0, len(rules))
	for _, r := range rules {
		if !doneRuleIDs[r.RuleID] {
			pendingRules = append(pendingRules, r)
		}
	}

	sopText, truncated := RenderAnchoredSOP(job.Paragraphs, defaultMaxSOPRunes)
	if truncated {
		log.Printf("audit job %s SOP text truncated to %d runes", jobID, defaultMaxSOPRunes)
	}

	batchSize := s.BatchSize
	if batchSize <= 0 {
		batchSize = defaultBatchSize
	}
	maxConc := s.MaxConcurrency
	if maxConc <= 0 {
		maxConc = defaultMaxConcurrency
	}
	timeout := s.BatchTimeout
	if timeout <= 0 {
		timeout = defaultBatchTimeout
	}

	var batches [][]ChecklistRule
	for i := 0; i < len(pendingRules); i += batchSize {
		end := i + batchSize
		if end > len(pendingRules) {
			end = len(pendingRules)
		}
		batches = append(batches, pendingRules[i:end])
	}

	var (
		wg               sync.WaitGroup
		sem              = make(chan struct{}, maxConc)
		metricsMu        sync.Mutex
		completedCount   = len(existingFindings)
		totalPromptTok   = job.PromptTokens
		totalCompTok     = job.CompletionTokens
	)

	// Run batches concurrently with isolation: one batch error NEVER cancels other batches.
	for _, batch := range batches {
		wg.Add(1)
		sem <- struct{}{}
		go func(batchRules []ChecklistRule) {
			defer wg.Done()
			defer func() { <-sem }()

			batchCtx, cancel := context.WithTimeout(context.Background(), timeout)
			defer cancel()

			findings, usage, batchErr := s.evaluateBatch(batchCtx, job.StandardCode, job.Category, sopText, job.Paragraphs, batchRules)
			if batchErr != nil {
				log.Printf("audit job %s batch error: %v", jobID, batchErr)
				findings = make([]AuditFinding, 0, len(batchRules))
				for _, rule := range batchRules {
					findings = append(findings, AuditFinding{
						RuleID:       rule.RuleID,
						SortOrder:    rule.SortOrder,
						StandardCode: rule.StandardCode,
						ClauseID:     rule.ClauseID,
						RuleTitle:    rule.Title,
						OfficialText: rule.OfficialText,
						Verdict:      VerdictNeedsReview,
						Severity:     rule.DefaultSeverity,
						QuoteStatus:  QuoteNotApplicable,
						GapAnalysis:  fmt.Sprintf("自动核查该批次失败（%v），请人工复核。", batchErr),
						Suggestion:   "请人工对照上述国标原文核对 SOP 对应章节。",
						ReviewStatus: ReviewPending,
					})
				}
			}

			for i := range findings {
				findings[i].JobID = jobID
				saved, saveErr := s.saveFinding(findings[i], "")
				if saveErr != nil {
					log.Printf("save finding error (%s/%s): %v", jobID, findings[i].RuleID, saveErr)
					continue
				}
				broker.publish(AuditEvent{Type: "finding", Data: saved})
			}

			metricsMu.Lock()
			completedCount += len(batchRules)
			totalPromptTok += usage.PromptTokens
			totalCompTok += usage.CompletionTokens
			curCompleted := completedCount
			metricsMu.Unlock()

			_, _ = s.DB.Exec(`UPDATE audit_jobs SET completed_rules=?, prompt_tokens=?, completion_tokens=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`,
				curCompleted, totalPromptTok, totalCompTok, jobID)
			broker.publish(AuditEvent{
				Type: "progress",
				Data: map[string]int{"completed": curCompleted, "total": len(rules)},
			})
		}(batch)
	}

	wg.Wait()

	finalFindings, err := s.ListFindings(jobID)
	if err != nil {
		_, _ = s.DB.Exec(`UPDATE audit_jobs SET status=?, error_message=?, updated_at=CURRENT_TIMESTAMP WHERE id=?`, JobFailed, err.Error(), jobID)
		broker.publish(AuditEvent{Type: "app_error", Data: map[string]string{"error": err.Error()}})
		return
	}

	var compliant, partial, gap, notApplicable, needsReview int
	for _, f := range finalFindings {
		switch f.Verdict {
		case VerdictCompliant:
			compliant++
		case VerdictPartial:
			partial++
		case VerdictGap:
			gap++
		case VerdictNotApplicable:
			notApplicable++
		default:
			needsReview++
		}
	}
	applicable := len(finalFindings) - notApplicable
	complianceRate := 0.0
	if applicable > 0 {
		complianceRate = float64(compliant) / float64(applicable)
	}
	durationMS := job.DurationMS + time.Since(start).Milliseconds()

	_, _ = s.DB.Exec(`UPDATE audit_jobs SET
		status=?, completed_rules=?, compliant_count=?, partial_count=?, gap_count=?,
		not_applicable_count=?, needs_review_count=?, compliance_rate=?,
		duration_ms=?, prompt_tokens=?, completion_tokens=?, updated_at=CURRENT_TIMESTAMP
		WHERE id=?`,
		JobCompleted, len(finalFindings), compliant, partial, gap,
		notApplicable, needsReview, complianceRate,
		durationMS, totalPromptTok, totalCompTok, jobID,
	)

	updatedJob, _, _ := s.GetJobDetail(jobID)
	broker.publish(AuditEvent{Type: "summary", Data: updatedJob})
	broker.publish(AuditEvent{Type: "done", Data: map[string]bool{"done": true}})
}

func (s *Service) evaluateBatch(
	ctx context.Context,
	standardCode, category, sopText string,
	blocks []AnchoredBlock,
	batchRules []ChecklistRule,
) ([]AuditFinding, llm.Usage, error) {
	if s.LLM == nil {
		return nil, llm.Usage{}, errors.New("LLM client is not configured")
	}

	rulesJSON, _ := json.MarshalIndent(batchRules, "", "  ")
	// Keep system prompt + full anchored SOP text identical across all concurrent batches
	// to maximize provider-side Prompt Caching hits.
	systemPrompt := fmt.Sprintf(`你是资深 EHS（环境、健康与安全）法规合规审计专家，正在严格对照国家标准 %s（%s）对企业 SOP 制度进行差距核查。

审查原则：
1. 只能依据下面提供的带锚点 SOP 原文（如 [P0001]、[T01R02]）逐条核对。
2. 严禁篡改 SOP 原句；若引用 SOP 原文，sop_anchor 必须填写精确锚点编号（不含方括号，例如 P0012 或 T01R03），sop_quote 必须逐字摘自该锚点段落。
3. 如果 SOP 完全未涉及某项要求，verdict 填 "gap"，sop_anchor 与 sop_quote 留空字符串 ""，并在 gap_analysis 说明“SOP 缺失该项要求”。
4. 严格对照每条规则的 official_text、check_points 与 legacy_traps：凡是 SOP 命中 legacy_traps 所列旧版过时数值、错误替代做法或关键场景遗漏（如仅写“法定节假日”而遗漏“公休日、夜间”升级管理，将 30 分钟写成 60 分钟，允许关阀/水封代替盲板，缺少重大危险源罐区防火堤内特级动火等），严禁以“行业惯例”“子集涵盖”或“上下文推断”为由放行，必须明确判定为 "gap" 或 "partial" 并点明具体偏差。
5. verdict 只能取以下枚举之一："compliant"（实质覆盖国标 official_text 核心强制要求且未触发任何 legacy_traps）、"partial"（部分合规/遗漏国标明文规定的部分条件或表述不全）、"gap"（严重缺失或与国标直接冲突）、"not_applicable"（明确不适用）。若 SOP 已实质满足国标 official_text 要求且未命中任何 legacy_traps，仅未细化国标原文未强制写明的执行细节（如“核验二维码”“双方签字留痕”等延伸程序），应判为 "compliant"（可在 suggestion 中附优化建议）；但凡国标原文明确列出的数值、距离、时限、场景条件（如公休日/夜间升级、每日动火前分析、15m 隔离、彻底隔绝采样、分层审批主体等）有遗漏或偏差，须如实判为 "partial" 或 "gap"。
6. severity 只能取："high"、"medium"、"low"。
7. 必须严格输出合法 JSON 对象，格式如下：
{
  "findings": [
    {
      "rule_id": "规则ID",
      "verdict": "compliant|partial|gap|not_applicable",
      "severity": "high|medium|low",
      "sop_anchor": "P0001 或空字符串",
      "sop_quote": "逐字摘录的SOP原句或空字符串",
      "gap_analysis": "具体差距分析或合规说明",
      "suggestion": "可直接复制到SOP中的修订条款建议（合规项可写无需修订）"
    }
  ]
}

--- 待审查的企业 SOP 原文（带锚点）---
%s`, standardCode, category, sopText)

	userPrompt := fmt.Sprintf("请严格按 JSON 格式核查以下 %d 条核查规则，必须逐条返回对应 rule_id：\n%s", len(batchRules), string(rulesJSON))

	rawJSON, usage, err := s.LLM.ChatJSON(ctx, []llm.Message{
		{Role: "system", Content: systemPrompt},
		{Role: "user", Content: userPrompt},
	})
	if err != nil {
		return nil, usage, err
	}

	var parsed struct {
		Findings []modelFindingOutput `json:"findings"`
	}
	if err := json.Unmarshal([]byte(rawJSON), &parsed); err != nil {
		return nil, usage, fmt.Errorf("模型返回非法 JSON: %w", err)
	}

	byRuleID := make(map[string]modelFindingOutput, len(parsed.Findings))
	for _, item := range parsed.Findings {
		byRuleID[strings.TrimSpace(item.RuleID)] = item
	}

	verified := make([]AuditFinding, 0, len(batchRules))
	for _, rule := range batchRules {
		modelOut, ok := byRuleID[rule.RuleID]
		if !ok {
			verified = append(verified, AuditFinding{
				RuleID:       rule.RuleID,
				SortOrder:    rule.SortOrder,
				StandardCode: rule.StandardCode,
				ClauseID:     rule.ClauseID,
				RuleTitle:    rule.Title,
				OfficialText: rule.OfficialText,
				Verdict:      VerdictNeedsReview,
				Severity:     rule.DefaultSeverity,
				QuoteStatus:  QuoteNotApplicable,
				GapAnalysis:  "模型未返回该规则的审查结果，请人工复核。",
				Suggestion:   "请人工对照上述国标原文核对 SOP。",
				ReviewStatus: ReviewPending,
			})
			continue
		}
		verified = append(verified, VerifyAndNormalizeFinding(rule, modelOut, blocks))
	}
	return verified, usage, nil
}

func (s *Service) saveFinding(f AuditFinding, rawJSON string) (AuditFinding, error) {
	if f.ID == "" {
		f.ID = uuid.NewString()
	}
	if f.ReviewStatus == "" {
		f.ReviewStatus = ReviewPending
	}
	_, err := s.DB.Exec(`INSERT INTO audit_findings(
		id, job_id, rule_id, sort_order, standard_code, clause_id, rule_title,
		official_text, verdict, severity, sop_anchor, sop_quote, quote_status, quote_note,
		gap_analysis, suggestion, raw_model_json, review_status, review_note
	) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
	ON CONFLICT(job_id, rule_id) DO UPDATE SET
		verdict=excluded.verdict,
		severity=excluded.severity,
		sop_anchor=excluded.sop_anchor,
		sop_quote=excluded.sop_quote,
		quote_status=excluded.quote_status,
		quote_note=excluded.quote_note,
		gap_analysis=excluded.gap_analysis,
		suggestion=excluded.suggestion,
		raw_model_json=excluded.raw_model_json`,
		f.ID, f.JobID, f.RuleID, f.SortOrder, f.StandardCode, f.ClauseID, f.RuleTitle,
		f.OfficialText, f.Verdict, f.Severity, f.SOPAnchor, f.SOPQuote, f.QuoteStatus, f.QuoteNote,
		f.GapAnalysis, f.Suggestion, rawJSON, f.ReviewStatus, f.ReviewNote,
	)
	if err != nil {
		return AuditFinding{}, err
	}
	// Reload actual ID in case ON CONFLICT kept an existing row ID.
	_ = s.DB.QueryRow(`SELECT id, created_at FROM audit_findings WHERE job_id=? AND rule_id=?`, f.JobID, f.RuleID).
		Scan(&f.ID, &f.CreatedAt)
	return f, nil
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAuditJob(scanner rowScanner, includeParagraphs bool) (AuditJob, error) {
	var job AuditJob
	var paragraphsRaw string
	if err := scanner.Scan(
		&job.ID, &job.Filename, &job.FileType, &job.StandardCode, &job.Category, &job.ChecklistVersion,
		&job.Status, &paragraphsRaw, &job.TotalRules, &job.CompletedRules,
		&job.CompliantCount, &job.PartialCount, &job.GapCount, &job.NotApplicableCount, &job.NeedsReviewCount,
		&job.ComplianceRate, &job.DurationMS, &job.PromptTokens, &job.CompletionTokens, &job.ErrorMessage,
		&job.CreatedAt, &job.UpdatedAt,
	); err != nil {
		return AuditJob{}, err
	}
	var blocks []AnchoredBlock
	if paragraphsRaw != "" {
		_ = json.Unmarshal([]byte(paragraphsRaw), &blocks)
	}
	job.ParagraphCount = len(blocks)
	if includeParagraphs {
		job.Paragraphs = blocks
	}
	return job, nil
}
