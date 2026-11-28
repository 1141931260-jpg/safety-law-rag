export interface Citation {
  document_id: string;
  title: string;
  doc_code?: string;
  clause_id?: string;
  breadcrumb?: string;
  effective_date?: string;
  law_status?: 'active' | 'abolished' | 'future' | 'unknown' | string;
  page: number;
  chunk_id: string;
  chunk_index: number;
  content?: string;
  content_preview: string;
  score?: number;
  dense_score?: number;
  bm25_score?: number;
  rrf_score?: number;
  rerank_score?: number;
  score_source?: string;
}

export interface QueryAnalysis {
  intent: string;
  intent_label: string;
  original_question: string;
  rewritten_question: string;
  article_no?: string;
  document_hint?: string;
  subject_hint?: string;
  include_abolished?: boolean;
  signals?: string[];
}

export interface RetrievalTrace {
  query: QueryAnalysis;
  exact_count: number;
  bm25_count?: number;
  vector_count: number;
  final_count: number;
  rerank_used?: boolean;
  rerank_model?: string;
  top_score?: number;
  top_dense_score?: number;
  top_bm25_score?: number;
  top_rerank_score?: number;
  include_abolished?: boolean;
  vector_degraded?: boolean;
  rejected?: boolean;
  reject_reason?: string;
}

export interface VerificationResult {
  has_citations: boolean;
  cited_indices: number[];
  unverified_refs: number[];
  unverified_clauses: string[];
  verified: boolean;
}

export interface ChatMessage {
  id: string;
  role: 'user' | 'assistant';
  content: string;
  citations?: Citation[];
  analysis?: RetrievalTrace;
  verification?: VerificationResult;
  created_at?: string;
}

export interface ConversationItem {
  id: string;
  title: string;
  created_at: string;
  last_message_at: string;
  message_count: number;
}

export interface ConversationDetail {
  id: string;
  title: string;
  created_at: string;
  messages: ChatMessage[];
}
