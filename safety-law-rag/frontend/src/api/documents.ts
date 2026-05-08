import type { DocumentItem } from '../types/document';

export async function uploadDocument(file: File): Promise<DocumentItem> {
  const form = new FormData();
  form.append('file', file);
  const res = await fetch('/api/documents/upload', { method: 'POST', body: form });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function listDocuments(): Promise<DocumentItem[]> {
  const res = await fetch('/api/documents');
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function ingestDocument(id: string): Promise<{ document_id: string; chunk_count: number; status: string }> {
  const res = await fetch(`/api/documents/${id}/ingest`, { method: 'POST' });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}
