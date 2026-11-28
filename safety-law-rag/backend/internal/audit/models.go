package audit

const (
	VerdictCompliant     = "compliant"
	VerdictPartial       = "partial"
	VerdictGap           = "gap"
	VerdictNotApplicable = "not_applicable"
	VerdictNeedsReview   = "needs_review"

	QuoteVerified      = "verified"
	QuoteUnverified    = "unverified"
	QuoteNotApplicable = "not_applicable"

	ReviewPending       = "pending"
	ReviewAccepted      = "accepted"
	ReviewFalsePositive = "false_positive"

	JobQueued      = "queued"
	JobRunning     = "running"
	JobCompleted   = "completed"
	JobInterrupted = "interrupted"
	JobFailed      = "failed"
)

type ChecklistRule struct {
	RuleID           string   `json:"rule_id"`
	ChecklistVersion string   `json:"checklist_version"`
	StandardCode     string   `json:"standard_code"`
	Category         string   `json:"category"`
	ClauseID         string   `json:"clause_id"`
	Title            string   `json:"title"`
	OfficialText     string   `json:"official_text"`
	CheckPoints      []string `json:"check_points"`
	LegacyTraps      []string `json:"legacy_traps"`
	DefaultSeverity  string   `json:"default_severity"`
	SortOrder        int      `json:"sort_order"`
}

type ChecklistSummary struct {
	StandardCode     string `json:"standard_code"`
	Category         string `json:"category"`
	ChecklistVersion string `json:"checklist_version"`
	RuleCount        int    `json:"rule_count"`
	Description      string `json:"description"`
}

type AnchoredBlock struct {
	Anchor string `json:"anchor"` // e.g. P0001, T01R02
	Kind   string `json:"kind"`   // heading | paragraph | table_row
	Page   int    `json:"page,omitempty"`
	Text   string `json:"text"`
}

type AuditJob struct {
	ID                 string          `json:"id"`
	Filename           string          `json:"filename"`
	FileType           string          `json:"file_type"`
	StandardCode       string          `json:"standard_code"`
	Category           string          `json:"category"`
	ChecklistVersion   string          `json:"checklist_version"`
	Status             string          `json:"status"`
	Paragraphs         []AnchoredBlock `json:"paragraphs,omitempty"`
	ParagraphCount     int             `json:"paragraph_count"`
	TotalRules         int             `json:"total_rules"`
	CompletedRules     int             `json:"completed_rules"`
	CompliantCount     int             `json:"compliant_count"`
	PartialCount       int             `json:"partial_count"`
	GapCount           int             `json:"gap_count"`
	NotApplicableCount int             `json:"not_applicable_count"`
	NeedsReviewCount   int             `json:"needs_review_count"`
	ComplianceRate     float64         `json:"compliance_rate"`
	DurationMS         int64           `json:"duration_ms"`
	PromptTokens       int             `json:"prompt_tokens"`
	CompletionTokens   int             `json:"completion_tokens"`
	ErrorMessage       string          `json:"error_message,omitempty"`
	CreatedAt          string          `json:"created_at"`
	UpdatedAt          string          `json:"updated_at"`
}

type AuditFinding struct {
	ID           string `json:"id"`
	JobID        string `json:"job_id"`
	RuleID       string `json:"rule_id"`
	SortOrder    int    `json:"sort_order"`
	StandardCode string `json:"standard_code"`
	ClauseID     string `json:"clause_id"`
	RuleTitle    string `json:"rule_title"`
	OfficialText string `json:"official_text"`
	Verdict      string `json:"verdict"`
	Severity     string `json:"severity"`
	SOPAnchor    string `json:"sop_anchor"`
	SOPQuote     string `json:"sop_quote"`
	QuoteStatus  string `json:"quote_status"`
	QuoteNote    string `json:"quote_note,omitempty"`
	GapAnalysis  string `json:"gap_analysis"`
	Suggestion   string `json:"suggestion"`
	ReviewStatus string `json:"review_status"`
	ReviewNote   string `json:"review_note,omitempty"`
	CreatedAt    string `json:"created_at,omitempty"`
}

type AuditEvent struct {
	Type string
	Data any
}
