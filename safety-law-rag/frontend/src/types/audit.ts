export type AuditVerdict = 'compliant' | 'partial' | 'gap' | 'not_applicable' | 'needs_review';
export type QuoteStatus = 'verified' | 'unverified' | 'not_applicable';
export type ReviewStatus = 'pending' | 'accepted' | 'false_positive';
export type AuditJobStatus = 'queued' | 'running' | 'completed' | 'interrupted' | 'failed';

export interface ChecklistSummary {
  standard_code: string;
  category: string;
  checklist_version: string;
  rule_count: number;
  description: string;
}

export interface AnchoredBlock {
  anchor: string;
  kind: 'heading' | 'paragraph' | 'table_row' | string;
  page?: number;
  text: string;
}

export interface AuditJob {
  id: string;
  filename: string;
  file_type: string;
  standard_code: string;
  category: string;
  checklist_version: string;
  status: AuditJobStatus;
  paragraphs?: AnchoredBlock[];
  paragraph_count: number;
  total_rules: number;
  completed_rules: number;
  compliant_count: number;
  partial_count: number;
  gap_count: number;
  not_applicable_count: number;
  needs_review_count: number;
  compliance_rate: number;
  duration_ms: number;
  prompt_tokens: number;
  completion_tokens: number;
  error_message?: string;
  created_at: string;
  updated_at: string;
}

export interface AuditFinding {
  id: string;
  job_id: string;
  rule_id: string;
  sort_order: number;
  standard_code: string;
  clause_id: string;
  rule_title: string;
  official_text: string;
  verdict: AuditVerdict;
  severity: 'high' | 'medium' | 'low' | string;
  sop_anchor: string;
  sop_quote: string;
  quote_status: QuoteStatus;
  quote_note?: string;
  gap_analysis: string;
  suggestion: string;
  review_status: ReviewStatus;
  review_note?: string;
  created_at?: string;
}

export interface AuditJobDetail {
  job: AuditJob;
  findings: AuditFinding[];
}
