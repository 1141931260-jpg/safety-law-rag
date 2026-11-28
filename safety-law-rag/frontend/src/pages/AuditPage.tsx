import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import {
  createAuditJob,
  deleteAuditJob,
  getAuditExportUrl,
  getAuditJob,
  listAuditJobs,
  listChecklists,
  streamAuditJob,
  updateFindingReview,
} from '../api/audit';
import AuditFindingList from '../components/AuditFindingList';
import SopDocumentViewer from '../components/SopDocumentViewer';
import type { AuditFinding, AuditJob, ChecklistSummary, ReviewStatus } from '../types/audit';

interface Props {
  onTopRightSlotChange: (slot: ReactNode) => void;
}

export default function AuditPage({ onTopRightSlotChange }: Props) {
  const [checklists, setChecklists] = useState<ChecklistSummary[]>([]);
  const [selectedStandard, setSelectedStandard] = useState('GB 30871-2022|动火作业');
  const [jobs, setJobs] = useState<AuditJob[]>([]);
  const [activeJob, setActiveJob] = useState<AuditJob | null>(null);
  const [findings, setFindings] = useState<AuditFinding[]>([]);
  const [activeAnchor, setActiveAnchor] = useState('');
  const [activeFindingId, setActiveFindingId] = useState('');
  const [uploading, setUploading] = useState(false);
  const [streaming, setStreaming] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [progress, setProgress] = useState({ completed: 0, total: 0 });
  const [error, setError] = useState('');

  const fileInputRef = useRef<HTMLInputElement | null>(null);
  const streamRef = useRef<EventSource | null>(null);

  const closeStream = useCallback(() => {
    if (streamRef.current) {
      streamRef.current.close();
      streamRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => closeStream();
  }, [closeStream]);

  const refreshJobs = useCallback(async () => {
    const list = await listAuditJobs();
    setJobs(list);
    return list;
  }, []);

  const attachJobStream = useCallback(
    (jobId: string, totalRules: number) => {
      closeStream();
      setStreaming(true);
      setError('');
      setProgress({ completed: 0, total: totalRules });

      streamRef.current = streamAuditJob(jobId, {
        onProgress: (completed, total) => {
          setProgress({ completed, total });
        },
        onFinding: (finding) => {
          setFindings((prev) => {
            const idx = prev.findIndex((item) => item.rule_id === finding.rule_id);
            if (idx >= 0) {
              const next = [...prev];
              next[idx] = finding;
              return next;
            }
            return [...prev, finding];
          });
        },
        onSummary: (summaryJob) => {
          setActiveJob((prev) => ({
            ...summaryJob,
            paragraphs: summaryJob.paragraphs?.length ? summaryJob.paragraphs : prev?.paragraphs,
          }));
        },
        onDone: () => {
          streamRef.current = null;
          setStreaming(false);
          refreshJobs().catch(console.error);
        },
        onError: (message) => {
          streamRef.current = null;
          setStreaming(false);
          setError(message);
          refreshJobs().catch(console.error);
        },
      });
    },
    [closeStream, refreshJobs],
  );

  const openJob = useCallback(
    async (jobId: string) => {
      closeStream();
      setError('');
      setActiveAnchor('');
      setActiveFindingId('');
      try {
        const detail = await getAuditJob(jobId);
        setActiveJob(detail.job);
        setFindings(detail.findings);
        setProgress({ completed: detail.job.completed_rules, total: detail.job.total_rules });
        if (detail.job.status === 'queued' || detail.job.status === 'running') {
          attachJobStream(detail.job.id, detail.job.total_rules);
        } else {
          setStreaming(false);
        }
      } catch (err) {
        setError(err instanceof Error ? err.message : '加载体检任务失败');
      }
    },
    [attachJobStream, closeStream],
  );

  useEffect(() => {
    listChecklists()
      .then((items) => {
        setChecklists(items);
        if (items.length > 0) {
          setSelectedStandard(`${items[0].standard_code}|${items[0].category}`);
        }
      })
      .catch(console.error);

    refreshJobs()
      .then((list) => {
        if (list.length > 0) {
          openJob(list[0].id);
        }
      })
      .catch(console.error);
  }, [openJob, refreshJobs]);

  const handleUploadFile = useCallback(
    async (file: File | null) => {
      if (!file || uploading) return;
      setUploading(true);
      setError('');
      closeStream();
      try {
        const [standardCode, category] = selectedStandard.split('|');
        const created = await createAuditJob(file, standardCode || 'GB 30871-2022', category || '动火作业');
        setActiveJob(created);
        setFindings([]);
        setActiveAnchor('');
        setActiveFindingId('');
        await refreshJobs();
        attachJobStream(created.id, created.total_rules);
      } catch (err) {
        setError(err instanceof Error ? err.message : '上传并解析 SOP 失败');
      } finally {
        setUploading(false);
        if (fileInputRef.current) fileInputRef.current.value = '';
      }
    },
    [attachJobStream, closeStream, refreshJobs, selectedStandard, uploading],
  );

  const handleDeleteCurrentJob = useCallback(async () => {
    if (!activeJob) return;
    if (!window.confirm(`确定删除体检记录「${activeJob.filename}」吗？`)) return;
    closeStream();
    setStreaming(false);
    await deleteAuditJob(activeJob.id);
    const list = await refreshJobs();
    if (list.length > 0) {
      await openJob(list[0].id);
    } else {
      setActiveJob(null);
      setFindings([]);
      setActiveAnchor('');
      setActiveFindingId('');
    }
  }, [activeJob, closeStream, openJob, refreshJobs]);

  const handleReview = useCallback(async (findingId: string, status: ReviewStatus) => {
    const updated = await updateFindingReview(findingId, status);
    setFindings((prev) => prev.map((item) => (item.id === updated.id ? updated : item)));
  }, []);

  const handleSelectFinding = useCallback((finding: AuditFinding) => {
    setActiveFindingId(finding.id);
    if (finding.sop_anchor) {
      setActiveAnchor(finding.sop_anchor);
    }
  }, []);

  // Push contextual controls into TopNav matching the uploaded mockup
  useEffect(() => {
    onTopRightSlotChange(
      <div className="flex items-center gap-2.5">
        <div className="relative flex items-center">
          <select
            value={selectedStandard}
            onChange={(e) => setSelectedStandard(e.target.value)}
            className="h-9 appearance-none rounded-lg border border-slate-300 bg-white pl-3 pr-8 text-xs font-medium text-slate-700 outline-none transition hover:border-slate-400 focus:border-[#122d54]"
          >
            {checklists.length === 0 ? (
              <option value="GB 30871-2022|动火作业">GB 30871-2022 动火作业</option>
            ) : (
              checklists.map((c) => (
                <option key={`${c.standard_code}|${c.category}`} value={`${c.standard_code}|${c.category}`}>
                  {c.standard_code} {c.category} ({c.rule_count}条)
                </option>
              ))
            )}
          </select>
          <span className="pointer-events-none absolute right-2.5 text-[10px] text-slate-500">▾</span>
        </div>

        <button
          type="button"
          disabled={uploading}
          onClick={() => fileInputRef.current?.click()}
          className="h-9 rounded-lg border border-slate-300 bg-white px-3.5 text-xs font-semibold text-[#0f2342] transition hover:bg-slate-50 disabled:opacity-50"
        >
          {uploading ? '解析中...' : '上传 SOP'}
        </button>

        <a
          href={activeJob ? getAuditExportUrl(activeJob.id) : undefined}
          onClick={(e) => {
            if (!activeJob) e.preventDefault();
          }}
          className={`inline-flex h-9 items-center rounded-lg px-4 text-xs font-semibold text-white transition ${
            activeJob
              ? 'bg-[#122d54] hover:bg-[#1b3f73]'
              : 'pointer-events-none bg-slate-300 text-slate-500'
          }`}
        >
          导出报告 (Excel)
        </a>
      </div>,
    );
    return () => onTopRightSlotChange(null);
  }, [activeJob, checklists, onTopRightSlotChange, selectedStandard, uploading]);

  const stats = useMemo(() => {
    const total = activeJob?.total_rules || findings.length;
    const gap = findings.filter((f) => f.verdict === 'gap').length;
    const partial = findings.filter((f) => f.verdict === 'partial' || f.verdict === 'needs_review').length;
    const compliant = findings.filter((f) => f.verdict === 'compliant').length;
    const notApplicable = findings.filter((f) => f.verdict === 'not_applicable').length;
    const applicable = findings.length - notApplicable;
    const rate = applicable > 0 ? Math.round((compliant / applicable) * 100) : Math.round((activeJob?.compliance_rate ?? 0) * 100);
    const reviewed = findings.filter((f) => f.review_status !== 'pending').length;
    return { total, gap, partial, compliant, rate, reviewed };
  }, [activeJob, findings]);

  const currentChecklist = checklists.find((c) => `${c.standard_code}|${c.category}` === selectedStandard);

  return (
    <div className="relative flex h-full flex-col overflow-hidden bg-[var(--color-bg)]">
      <input
        ref={fileInputRef}
        type="file"
        accept=".docx,.pdf,.md,.txt"
        className="hidden"
        onChange={(e) => handleUploadFile(e.target.files?.[0] ?? null)}
      />

      {/* Sub-header status bar matching the mockup */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border)] bg-white px-6 py-3">
        <div className="flex flex-wrap items-center gap-3">
          <div className="text-sm font-medium text-slate-600">
            当前文档：
            <span className="font-semibold text-[#0f172a]">
              {activeJob ? activeJob.filename : '尚未选择 SOP 文档'}
            </span>
          </div>
          {jobs.length > 1 && (
            <select
              value={activeJob?.id ?? ''}
              onChange={(e) => {
                if (e.target.value) openJob(e.target.value);
              }}
              className="rounded-lg border border-slate-200 bg-slate-50 px-2.5 py-1 text-xs text-slate-600 outline-none hover:border-slate-300"
            >
              {jobs.map((job) => (
                <option key={job.id} value={job.id}>
                  历史：{job.filename} ({Math.round(job.compliance_rate * 100)}%)
                </option>
              ))}
            </select>
          )}
          {activeJob && (
            <button
              type="button"
              onClick={handleDeleteCurrentJob}
              className="rounded-lg px-2 py-1 text-xs text-slate-400 transition hover:bg-red-50 hover:text-red-600"
            >
              删除记录
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 text-xs font-semibold">
          <span className="rounded-lg bg-blue-50 px-3 py-1.5 text-blue-700">
            合规率 {stats.rate}%
          </span>
          <span className="rounded-lg bg-red-50 px-3 py-1.5 text-red-700">
            严重缺失 {stats.gap}
          </span>
          <span className="rounded-lg bg-amber-50 px-3 py-1.5 text-amber-800">
            标准过时/部分 {stats.partial}
          </span>
          <span className="rounded-lg bg-slate-100 px-3 py-1.5 text-slate-700">
            已复核 {stats.reviewed}/{stats.total}
          </span>
        </div>
      </div>

      {/* Live animated progress bar while SSE audit is running */}
      {streaming && (
        <div className="h-1 w-full shrink-0 overflow-hidden bg-slate-200/70">
          <div
            className="animate-shimmer h-full transition-all duration-500 ease-out"
            style={{
              width: `${Math.max(8, Math.min(100, Math.round(((progress.completed || 0) / Math.max(1, progress.total || stats.total || 18)) * 100)))}%`,
            }}
          />
        </div>
      )}

      {error && (
        <div className="mx-5 mt-3 flex items-center justify-between rounded-xl border border-red-200 bg-red-50 px-4 py-2.5 text-xs text-red-700">
          <span>{error}</span>
          <button type="button" onClick={() => setError('')} className="font-semibold hover:underline">
            关闭
          </button>
        </div>
      )}

      {!activeJob ? (
        <div className="flex flex-1 items-center justify-center p-8">
          <div
            onDragOver={(e) => {
              e.preventDefault();
              if (!dragging) setDragging(true);
            }}
            onDragLeave={(e) => {
              e.preventDefault();
              setDragging(false);
            }}
            onDrop={(e) => {
              e.preventDefault();
              setDragging(false);
              const file = e.dataTransfer.files?.[0] ?? null;
              if (file) handleUploadFile(file);
            }}
            className={`w-full max-w-2xl rounded-3xl border-2 border-dashed p-10 text-center transition-all duration-200 ${
              dragging
                ? 'scale-[1.01] border-blue-500 bg-blue-50/60 shadow-[0_12px_36px_rgba(29,78,216,0.14)]'
                : 'border-slate-300 bg-white shadow-sm hover:border-blue-300'
            }`}
          >
            <div
              className={`mx-auto mb-4 flex h-14 w-14 items-center justify-center rounded-2xl transition-transform duration-200 ${
                dragging ? 'scale-110 bg-blue-600 text-white' : 'bg-blue-50 text-[#122d54]'
              }`}
            >
              <svg viewBox="0 0 24 24" className="h-7 w-7" fill="none" stroke="currentColor" strokeWidth="1.8">
                <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z" />
                <path d="M14 2v6h6" />
                <path d="M9 15l2 2 4-4" />
              </svg>
            </div>
            <h2 className="text-xl font-bold text-[#0f2342]">
              {dragging ? '松开鼠标即可上传并启动合规体检' : '拖拽或上传企业 SOP，开始国标合规差距自查'}
            </h2>
            <p className="mt-2 text-sm text-slate-500">
              {currentChecklist?.description || 'GB 30871-2022 动火作业核心刚性条款自查（18 条重点规则）'}
            </p>
            <p className="mt-1 text-xs text-slate-400">
              支持拖拽或选择 .docx / .pdf / .md / .txt；自动提取段落与表格行锚点，国标原文由本地库强制回填，SOP 原句执行代码级校验。
            </p>
            <button
              type="button"
              disabled={uploading}
              onClick={() => fileInputRef.current?.click()}
              className="mt-6 rounded-xl bg-gradient-to-r from-[#122d54] to-[#1d4ed8] px-6 py-3 text-sm font-semibold text-white shadow-[0_6px_18px_rgba(18,45,84,0.22)] transition hover:brightness-110 active:scale-[0.98] disabled:opacity-50"
            >
              {uploading ? '正在解析并启动核查...' : '选择 SOP 文件并开始体检'}
            </button>
          </div>
        </div>
      ) : (
        <div className="grid min-h-0 flex-1 grid-cols-1 gap-5 overflow-hidden p-5 lg:grid-cols-[1.12fr_0.88fr]">
          <SopDocumentViewer
            blocks={activeJob.paragraphs ?? []}
            findings={findings}
            activeAnchor={activeAnchor}
            onSelectAnchor={(anchor) => {
              setActiveAnchor(anchor);
              const matched = findings.find((f) => f.sop_anchor.toUpperCase() === anchor.toUpperCase());
              if (matched) setActiveFindingId(matched.id);
            }}
          />
          <AuditFindingList
            findings={findings}
            activeFindingId={activeFindingId}
            streaming={streaming}
            onSelectFinding={handleSelectFinding}
            onReview={handleReview}
          />
        </div>
      )}

      {/* Floating bottom-right SSE live progress pill matching mockup */}
      {streaming && (
        <div className="pointer-events-none fixed bottom-5 right-6 z-20 flex items-center gap-2.5 rounded-full border border-slate-200 bg-white/95 px-4 py-2 text-xs font-semibold text-[#0f2342] shadow-lg backdrop-blur">
          <span className="h-2 w-2 animate-pulse rounded-full bg-blue-600" />
          <span>
            SSE 实时核查中 ({progress.completed}/{progress.total || stats.total})...
          </span>
        </div>
      )}
    </div>
  );
}
