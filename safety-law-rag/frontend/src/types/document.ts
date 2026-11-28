export type DocumentStatus = 'uploaded' | 'indexing' | 'indexed' | 'failed';
export type LawStatus = 'active' | 'abolished' | 'future' | 'unknown';

export interface DocumentItem {
  id: string;
  title: string;
  file_type: string;
  status: DocumentStatus;
  doc_code?: string;
  effective_date?: string;
  law_status?: LawStatus;
  created_at: string;
  chunk_count?: number;
  has_ai_graph?: boolean;
}

export interface DocumentDetail extends DocumentItem {
  content: string;
}
