import type { GraphResponse } from '../types/graph';

export async function getKnowledgeGraph(params?: {
  document_id?: string;
  q?: string;
  limit?: number;
}): Promise<GraphResponse> {
  const sp = new URLSearchParams();
  if (params?.document_id) sp.set('document_id', params.document_id);
  if (params?.q) sp.set('q', params.q);
  if (params?.limit) sp.set('limit', String(params.limit));
  const qs = sp.toString();
  const res = await fetch(`/api/graph${qs ? `?${qs}` : ''}`);
  if (!res.ok) {
    throw new Error((await res.text()) || '加载知识图谱失败');
  }
  return res.json();
}

export async function extractDocumentGraph(documentId: string): Promise<GraphResponse> {
  const res = await fetch(`/api/graph/extract/${encodeURIComponent(documentId)}`, {
    method: 'POST',
  });
  if (!res.ok) {
    throw new Error((await res.text()) || 'AI 深度建图失败');
  }
  return res.json();
}

export async function resetDocumentGraph(documentId: string): Promise<void> {
  const res = await fetch(`/api/graph/documents/${encodeURIComponent(documentId)}`, {
    method: 'DELETE',
  });
  if (!res.ok) {
    throw new Error((await res.text()) || '重置图谱失败');
  }
}
