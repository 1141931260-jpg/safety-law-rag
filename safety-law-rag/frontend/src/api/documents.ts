import type { DocumentDetail, DocumentItem, LawStatus } from '../types/document';

export interface DocumentMetadataPayload {
  doc_code?: string;
  effective_date?: string;
  law_status?: LawStatus;
}

export async function uploadDocument(file: File, meta?: DocumentMetadataPayload): Promise<DocumentItem> {
  const form = new FormData();
  form.append('file', file);
  if (meta?.doc_code) form.append('doc_code', meta.doc_code);
  if (meta?.effective_date) form.append('effective_date', meta.effective_date);
  if (meta?.law_status) form.append('law_status', meta.law_status);
  const res = await fetch('/api/documents/upload', { method: 'POST', body: form });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function createManualDocument(
  title: string,
  content: string,
  meta?: DocumentMetadataPayload,
): Promise<DocumentItem> {
  const res = await fetch('/api/documents/manual', {
    method: 'POST',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({
      title,
      content,
      doc_code: meta?.doc_code ?? '',
      effective_date: meta?.effective_date ?? '',
      law_status: meta?.law_status ?? 'active',
    }),
  });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function listDocuments(): Promise<DocumentItem[]> {
  const res = await fetch('/api/documents');
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function getDocument(id: string): Promise<DocumentDetail> {
  const res = await fetch(`/api/documents/${id}`);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function updateDocumentContent(id: string, content: string): Promise<{ id: string; file_type: string; status: string }> {
  const res = await fetch(`/api/documents/${id}/content`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ content }),
  });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function updateDocumentMetadata(
  id: string,
  meta: DocumentMetadataPayload,
): Promise<{ id: string; doc_code: string; effective_date: string; law_status: LawStatus }> {
  const res = await fetch(`/api/documents/${id}/metadata`, {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(meta),
  });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function deleteDocument(id: string): Promise<void> {
  const res = await fetch(`/api/documents/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(await res.text());
}

export async function ingestDocument(id: string): Promise<{ document_id: string; chunk_count?: number; status: string }> {
  const res = await fetch(`/api/documents/${id}/ingest`, { method: 'POST' });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}
