import { useMemo, useState } from 'react';
import type { DocumentItem } from '../types/document';
import { displayDate } from '../utils/date';
import { displayTitle } from '../utils/title';

const badge: Record<string, string> = {
  indexing: 'bg-blue-100 text-blue-700',
  failed: 'bg-red-100 text-red-700',
};

const statusText: Record<string, string> = {
  indexing: '入库中',
  failed: '入库失败',
};

function shouldShowStatus(status: string) {
  return status === 'indexing' || status === 'failed';
}

function lawStatusBadge(status?: string) {
  switch (status) {
    case 'abolished':
      return { label: '已废止', cls: 'bg-red-50 text-red-700 border-red-200' };
    case 'future':
      return { label: '尚未施行', cls: 'bg-blue-50 text-blue-700 border-blue-200' };
    case 'unknown':
      return { label: '状态未知', cls: 'bg-slate-100 text-slate-600 border-slate-200' };
    default:
      return { label: '现行有效', cls: 'bg-emerald-50 text-emerald-700 border-emerald-200' };
  }
}

type StatusFilter = 'all' | 'active' | 'abolished';

export default function DocumentList({
  documents,
  selectedId,
  onSelect,
  onDelete,
}: {
  documents: DocumentItem[];
  selectedId: string;
  onSelect: (id: string) => void;
  onDelete: (id: string) => void;
}) {
  const [query, setQuery] = useState('');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');

  const counts = useMemo(() => {
    const active = documents.filter((d) => (d.law_status || 'active') === 'active').length;
    const abolished = documents.filter((d) => d.law_status === 'abolished').length;
    return { all: documents.length, active, abolished };
  }, [documents]);

  const filtered = useMemo(() => {
    const q = query.trim().toLowerCase();
    return documents.filter((doc) => {
      if (statusFilter === 'active' && (doc.law_status || 'active') !== 'active') return false;
      if (statusFilter === 'abolished' && doc.law_status !== 'abolished') return false;
      if (!q) return true;
      const hay = `${displayTitle(doc.title)} ${doc.doc_code ?? ''} ${doc.effective_date ?? ''}`.toLowerCase();
      return hay.includes(q);
    });
  }, [documents, query, statusFilter]);

  return (
    <div className="rounded-2xl border border-[var(--color-border)] bg-white p-5 shadow-sm">
      <div className="mb-3 flex items-center justify-between gap-2">
        <div className="flex items-center gap-2">
          <span className="text-base font-bold text-[#0f2342]">法规文档列表</span>
          <span className="rounded-full bg-blue-50 px-2 py-0.5 text-xs font-semibold text-blue-700">
            {filtered.length}/{documents.length}
          </span>
        </div>
        <div className="flex items-center gap-1">
          {(
            [
              { key: 'all', label: `全部` },
              { key: 'active', label: `现行 ${counts.active}` },
              { key: 'abolished', label: `废止 ${counts.abolished}` },
            ] as { key: StatusFilter; label: string }[]
          ).map((tab) => (
            <button
              key={tab.key}
              type="button"
              onClick={() => setStatusFilter(tab.key)}
              className={`rounded-lg px-2 py-1 text-[11px] font-medium transition ${
                statusFilter === tab.key
                  ? 'bg-[#122d54] text-white'
                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200/70'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      <div className="relative mb-3.5">
        <input
          type="text"
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder="按法规名称、标准文号或施行日期实时检索..."
          className="w-full rounded-xl border border-slate-200 bg-slate-50/70 py-2 pl-8 pr-7 text-xs text-slate-800 outline-none transition placeholder:text-slate-400 focus:border-blue-400 focus:bg-white focus:ring-2 focus:ring-blue-500/10"
        />
        <svg
          viewBox="0 0 20 20"
          className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
          fill="none"
          stroke="currentColor"
          strokeWidth="2"
        >
          <circle cx="9" cy="9" r="6" />
          <path d="M13.5 13.5L17 17" strokeLinecap="round" />
        </svg>
        {query && (
          <button
            type="button"
            aria-label="清空搜索"
            onClick={() => setQuery('')}
            className="absolute right-2.5 top-1/2 -translate-y-1/2 text-sm text-slate-400 hover:text-slate-700"
          >
            ×
          </button>
        )}
      </div>

      <div className="space-y-2.5">
        {filtered.length === 0 && (
          <div className="rounded-xl border border-dashed border-slate-200 py-8 text-center text-sm text-[var(--color-muted)]">
            {documents.length === 0 ? '暂无文档' : '未找到匹配的法规文档'}
          </div>
        )}
        {filtered.map((doc) => {
          const lawBadge = lawStatusBadge(doc.law_status);
          return (
            <div
              key={doc.id}
              role="button"
              tabIndex={0}
              onClick={() => onSelect(doc.id)}
              onKeyDown={(event) => {
                if (event.key === 'Enter' || event.key === ' ') {
                  event.preventDefault();
                  onSelect(doc.id);
                }
              }}
              className={`flex w-full cursor-pointer items-center justify-between gap-3 rounded-xl border p-3.5 text-left transition-all duration-150 ${
                selectedId === doc.id
                  ? 'border-[#122d54] bg-blue-50/60 shadow-[0_2px_10px_rgba(18,45,84,0.08)]'
                  : 'border-slate-200 bg-slate-50/40 hover:border-blue-300/70 hover:bg-white'
              }`}
            >
              <div className="min-w-0 flex-1">
                <div className="flex items-center gap-2">
                  <div className="truncate text-sm font-semibold text-slate-900" title={displayTitle(doc.title)}>
                    {displayTitle(doc.title)}
                  </div>
                  <span className={`shrink-0 rounded-full border px-2 py-0.5 text-[10px] font-semibold ${lawBadge.cls}`}>
                    {lawBadge.label}
                  </span>
                </div>
                <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[var(--color-muted)]">
                  {doc.doc_code && <span className="font-mono text-[#122d54]">{doc.doc_code}</span>}
                  {doc.effective_date && <span>施行：{doc.effective_date}</span>}
                  <span>{displayDate(doc.created_at)}</span>
                </div>
              </div>
              <div className="flex shrink-0 items-center gap-2">
                {shouldShowStatus(doc.status) && (
                  <span className={`whitespace-nowrap rounded-full px-2.5 py-0.5 text-xs ${badge[doc.status] ?? 'bg-gray-100 text-gray-700'}`}>
                    {statusText[doc.status] ?? doc.status}
                  </span>
                )}
                <button
                  onClick={(event) => {
                    event.stopPropagation();
                    onDelete(doc.id);
                  }}
                  disabled={doc.status === 'indexing'}
                  className="shrink-0 whitespace-nowrap rounded-lg border border-red-200 px-3 py-1.5 text-xs font-semibold text-red-600 transition hover:bg-red-50 active:scale-95 disabled:opacity-50"
                >
                  删除
                </button>
              </div>
            </div>
          );
        })}
      </div>
    </div>
  );
}
