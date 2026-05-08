export type DocumentStatus = 'uploaded' | 'indexing' | 'indexed' | 'failed';

export interface DocumentItem {
  id: string;
  title: string;
  file_type: string;
  status: DocumentStatus;
  created_at: string;
}
