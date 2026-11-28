import type { AuditFinding, AuditJob, AuditJobDetail, ChecklistSummary, ReviewStatus } from '../types/audit';

export async function listChecklists(): Promise<ChecklistSummary[]> {
  const res = await fetch('/api/audit/checklists');
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function createAuditJob(file: File, standardCode: string, category: string): Promise<AuditJob> {
  const form = new FormData();
  form.append('file', file);
  if (standardCode) form.append('standard_code', standardCode);
  if (category) form.append('category', category);
  const res = await fetch('/api/audit/jobs', { method: 'POST', body: form });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function listAuditJobs(): Promise<AuditJob[]> {
  const res = await fetch('/api/audit/jobs');
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function getAuditJob(id: string): Promise<AuditJobDetail> {
  const res = await fetch(`/api/audit/jobs/${id}`);
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export async function deleteAuditJob(id: string): Promise<void> {
  const res = await fetch(`/api/audit/jobs/${id}`, { method: 'DELETE' });
  if (!res.ok) throw new Error(await res.text());
}

export async function updateFindingReview(
  findingId: string,
  reviewStatus: ReviewStatus,
  reviewNote = '',
): Promise<AuditFinding> {
  const res = await fetch(`/api/audit/findings/${findingId}/review`, {
    method: 'PATCH',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ review_status: reviewStatus, review_note: reviewNote }),
  });
  if (!res.ok) throw new Error(await res.text());
  return res.json();
}

export function getAuditExportUrl(jobId: string): string {
  return `/api/audit/jobs/${jobId}/export?format=xlsx`;
}

export interface StreamAuditCallbacks {
  onProgress: (completed: number, total: number) => void;
  onFinding: (finding: AuditFinding) => void;
  onSummary: (job: AuditJob) => void;
  onDone: () => void;
  onError: (message: string) => void;
}

export function streamAuditJob(jobId: string, callbacks: StreamAuditCallbacks): EventSource {
  const es = new EventSource(`/api/audit/jobs/${jobId}/stream`);
  let finished = false;

  es.addEventListener('progress', (event) => {
    const data = JSON.parse((event as MessageEvent).data);
    callbacks.onProgress(data.completed ?? 0, data.total ?? 0);
  });

  es.addEventListener('finding', (event) => {
    const data: AuditFinding = JSON.parse((event as MessageEvent).data);
    callbacks.onFinding(data);
  });

  es.addEventListener('summary', (event) => {
    const data: AuditJob = JSON.parse((event as MessageEvent).data);
    callbacks.onSummary(data);
  });

  es.addEventListener('done', () => {
    finished = true;
    callbacks.onDone();
    es.close();
  });

  es.addEventListener('app_error', (event) => {
    finished = true;
    const raw = (event as MessageEvent).data;
    let msg = 'SOP 核查流出现错误';
    try {
      const parsed = JSON.parse(raw);
      msg = typeof parsed === 'string' ? parsed : parsed?.error || msg;
    } catch {
      if (raw) msg = raw;
    }
    callbacks.onError(msg);
    es.close();
  });

  es.onerror = () => {
    if (finished) return;
    finished = true;
    callbacks.onError('SSE 连接中断，刷新页面或重新选择任务可恢复查看进度');
    es.close();
  };

  return es;
}
