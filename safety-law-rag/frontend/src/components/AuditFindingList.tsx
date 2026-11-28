import { useMemo, useState } from 'react';
import type { AuditFinding, AuditVerdict, ReviewStatus } from '../types/audit';

interface Props {
  findings: AuditFinding[];
  activeFindingId: string;
  streaming: boolean;
  onSelectFinding: (finding: AuditFinding) => void;
  onReview: (findingId: string, status: ReviewStatus) => Promise<void>;
}

type FilterKey = 'all' | 'gap' | 'partial' | 'compliant' | 'pending';

const verdictRank: Record<AuditVerdict, number> = {
  gap: 0,
  partial: 1,
  needs_review: 2,
  compliant: 3,
  not_applicable: 4,
};

function verdictBadge(verdict: AuditVerdict) {
  switch (verdict) {
    case 'gap':
      return { label: '严重缺失', cls: 'bg-red-50 text-red-700 border-red-200' };
    case 'partial':
      return { label: '标准过时/部分合规', cls: 'bg-amber-50 text-amber-800 border-amber-200' };
    case 'compliant':
      return { label: '合规通过', cls: 'bg-emerald-50 text-emerald-700 border-emerald-200' };
    case 'not_applicable':
      return { label: '不适用', cls: 'bg-slate-100 text-slate-600 border-slate-200' };
    default:
      return { label: '需人工复核', cls: 'bg-purple-50 text-purple-700 border-purple-200' };
  }
}

function quoteBadge(status: AuditFinding['quote_status']) {
  switch (status) {
    case 'verified':
      return { label: '✓ 原文已核验', cls: 'bg-emerald-50 text-emerald-700 border-emerald-200' };
    case 'unverified':
      return { label: '⚠ 引文待核对', cls: 'bg-amber-50 text-amber-800 border-amber-300' };
    default:
      return { label: '无原文引述', cls: 'bg-slate-100 text-slate-500 border-slate-200' };
  }
}

export default function AuditFindingList({
  findings,
  activeFindingId,
  streaming,
  onSelectFinding,
  onReview,
}: Props) {
  const [filter, setFilter] = useState<FilterKey>('all');
  const [expandedIds, setExpandedIds] = useState<Record<string, boolean>>({});
  const [copiedId, setCopiedId] = useState('');
  const [busyId, setBusyId] = useState('');

  const sortedFindings = useMemo(() => {
    return [...findings].sort((a, b) => {
      const rankDiff = (verdictRank[a.verdict] ?? 9) - (verdictRank[b.verdict] ?? 9);
      if (rankDiff !== 0) return rankDiff;
      return a.sort_order - b.sort_order;
    });
  }, [findings]);

  const filteredFindings = useMemo(() => {
    return sortedFindings.filter((item) => {
      if (filter === 'all') return true;
      if (filter === 'gap') return item.verdict === 'gap';
      if (filter === 'partial') return item.verdict === 'partial' || item.verdict === 'needs_review';
      if (filter === 'compliant') return item.verdict === 'compliant';
      if (filter === 'pending') return item.review_status === 'pending' && item.verdict !== 'compliant';
      return true;
    });
  }, [sortedFindings, filter]);

  function isExpanded(finding: AuditFinding) {
    if (finding.id in expandedIds) return expandedIds[finding.id];
    if (finding.id === activeFindingId) return true;
    return finding.verdict === 'gap' || finding.verdict === 'partial' || finding.verdict === 'needs_review';
  }

  function toggleExpand(finding: AuditFinding) {
    const next = !isExpanded(finding);
    setExpandedIds((prev) => ({ ...prev, [finding.id]: next }));
    onSelectFinding(finding);
  }

  async function handleReview(finding: AuditFinding, nextStatus: ReviewStatus) {
    if (busyId) return;
    const target: ReviewStatus = finding.review_status === nextStatus ? 'pending' : nextStatus;
    setBusyId(finding.id);
    try {
      await onReview(finding.id, target);
    } finally {
      setBusyId('');
    }
  }

  function copySuggestion(finding: AuditFinding) {
    if (!finding.suggestion) return;
    navigator.clipboard?.writeText(finding.suggestion).catch(() => {});
    setCopiedId(finding.id);
    window.setTimeout(() => setCopiedId(''), 1800);
  }

  const filterTabs: { key: FilterKey; label: string }[] = [
    { key: 'all', label: `全部 (${findings.length})` },
    { key: 'gap', label: `缺失 (${findings.filter((f) => f.verdict === 'gap').length})` },
    {
      key: 'partial',
      label: `部分/复核 (${findings.filter((f) => f.verdict === 'partial' || f.verdict === 'needs_review').length})`,
    },
    { key: 'compliant', label: `合规 (${findings.filter((f) => f.verdict === 'compliant').length})` },
    {
      key: 'pending',
      label: `待处理 (${findings.filter((f) => f.review_status === 'pending' && f.verdict !== 'compliant').length})`,
    },
  ];

  return (
    <section className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-2xl border border-[var(--color-border)] bg-white shadow-[0_2px_12px_rgba(15,35,66,0.04)]">
      <div className="shrink-0 border-b border-slate-100 px-5 py-4">
        <div className="flex items-center justify-between gap-3">
          <h2 className="text-base font-bold text-[#0f2342]">合规差距自查结果</h2>
          <span className="text-xs text-slate-400">点击卡片联动左侧原文高亮</span>
        </div>
        <div className="mt-3 flex flex-wrap gap-1.5">
          {filterTabs.map((tab) => (
            <button
              key={tab.key}
              type="button"
              onClick={() => setFilter(tab.key)}
              className={`rounded-lg px-2.5 py-1 text-xs font-medium transition ${
                filter === tab.key
                  ? 'bg-[#122d54] text-white'
                  : 'bg-slate-100 text-slate-600 hover:bg-slate-200/70'
              }`}
            >
              {tab.label}
            </button>
          ))}
        </div>
      </div>

      <div className="light-scrollbar min-h-0 flex-1 space-y-3 overflow-y-auto p-4">
        {filteredFindings.length === 0 ? (
          <div className="flex h-48 flex-col items-center justify-center rounded-xl border border-dashed border-slate-200 text-center text-sm text-slate-400">
            {streaming ? '正在分批并发核查 SOP 条款，结果将逐条实时推送...' : '当前筛选条件下暂无审查项'}
          </div>
        ) : (
          filteredFindings.map((finding) => {
            const vBadge = verdictBadge(finding.verdict);
            const qBadge = quoteBadge(finding.quote_status);
            const expanded = isExpanded(finding);
            const isSelected = activeFindingId === finding.id;
            const isAccepted = finding.review_status === 'accepted';
            const isFalsePositive = finding.review_status === 'false_positive';

            return (
              <article
                key={finding.id}
                onClick={() => onSelectFinding(finding)}
                className={`animate-fade-up cursor-pointer rounded-2xl border bg-white p-4 transition-all duration-200 ${
                  isSelected
                    ? 'border-[#122d54] shadow-[0_6px_20px_rgba(18,45,84,0.12)] ring-1 ring-[#122d54]/20'
                    : 'border-slate-200 hover:-translate-y-0.5 hover:border-slate-300 hover:shadow-sm'
                } ${isFalsePositive ? 'opacity-65' : ''}`}
              >
                <div className="flex flex-wrap items-center justify-between gap-2">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className={`rounded-full border px-2.5 py-0.5 text-[11px] font-semibold ${vBadge.cls}`}>
                      {vBadge.label}
                    </span>
                    <span className="font-mono text-xs font-medium text-slate-500">
                      {finding.standard_code} · {finding.clause_id}
                    </span>
                    <span
                      title={finding.quote_note || ''}
                      className={`rounded-full border px-2 py-0.5 text-[11px] font-medium ${qBadge.cls}`}
                    >
                      {qBadge.label}
                    </span>
                    {finding.sop_anchor && (
                      <button
                        type="button"
                        onClick={(e) => {
                          e.stopPropagation();
                          onSelectFinding(finding);
                        }}
                        className="rounded-full border border-blue-200 bg-blue-50 px-2.5 py-0.5 font-mono text-[11px] font-semibold text-blue-700 transition hover:bg-blue-100"
                      >
                        定位 [{finding.sop_anchor}]
                      </button>
                    )}
                  </div>
                  <button
                    type="button"
                    aria-label={expanded ? '收起' : '展开'}
                    onClick={(e) => {
                      e.stopPropagation();
                      toggleExpand(finding);
                    }}
                    className="rounded-lg px-1.5 py-0.5 text-xs text-slate-400 hover:bg-slate-100 hover:text-slate-700"
                  >
                    {expanded ? '⌃' : '⌄'}
                  </button>
                </div>

                <h3 className="mt-2.5 text-[15px] font-bold leading-snug text-[#0f172a]">
                  {finding.rule_title}
                </h3>

                {expanded && (
                  <div className="mt-3 space-y-2.5 text-xs leading-6">
                    <div className="rounded-xl border border-slate-200/80 bg-slate-50 px-3.5 py-2.5 text-slate-700">
                      <span className="font-semibold text-[#0f2342]">国标原文（系统回填）：</span>
                      {finding.official_text}
                    </div>

                    {finding.sop_quote && (
                      <div className="rounded-xl border border-orange-100 bg-orange-50/50 px-3.5 py-2 text-slate-700">
                        <span className="font-semibold text-orange-800">
                          SOP 原句{finding.sop_anchor ? ` [${finding.sop_anchor}]` : ''}：
                        </span>
                        “{finding.sop_quote}”
                        {finding.quote_note && (
                          <div className="mt-1 text-[11px] text-amber-700">校验提示：{finding.quote_note}</div>
                        )}
                      </div>
                    )}

                    {finding.gap_analysis && (
                      <div className="text-slate-700">
                        <span className="font-semibold text-slate-900">差距分析：</span>
                        {finding.gap_analysis}
                      </div>
                    )}

                    {finding.suggestion && finding.verdict !== 'compliant' && (
                      <div className="rounded-xl border border-blue-100 bg-blue-50/50 px-3.5 py-2.5 text-slate-700">
                        <div className="mb-1 flex items-center justify-between gap-2">
                          <span className="font-semibold text-[#122d54]">修订建议（可直接复制）：</span>
                          <button
                            type="button"
                            onClick={(e) => {
                              e.stopPropagation();
                              copySuggestion(finding);
                            }}
                            className="rounded-md border border-blue-200 bg-white px-2 py-0.5 text-[11px] font-medium text-blue-700 transition hover:bg-blue-50"
                          >
                            {copiedId === finding.id ? '已复制 ✓' : '复制建议'}
                          </button>
                        </div>
                        <div>{finding.suggestion}</div>
                      </div>
                    )}
                  </div>
                )}

                {finding.verdict !== 'compliant' && (
                  <div className="mt-3.5 flex items-center justify-end gap-2">
                    <button
                      type="button"
                      disabled={busyId === finding.id}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleReview(finding, 'accepted');
                      }}
                      className={`rounded-lg px-3.5 py-1.5 text-xs font-semibold transition disabled:opacity-50 ${
                        isAccepted
                          ? 'bg-emerald-600 text-white hover:bg-emerald-700'
                          : 'bg-[#122d54] text-white hover:bg-[#1b3f73]'
                      }`}
                    >
                      {isAccepted ? '✓ 已采纳修订' : '采纳修订'}
                    </button>
                    <button
                      type="button"
                      disabled={busyId === finding.id}
                      onClick={(e) => {
                        e.stopPropagation();
                        handleReview(finding, 'false_positive');
                      }}
                      className={`rounded-lg border px-3.5 py-1.5 text-xs font-semibold transition disabled:opacity-50 ${
                        isFalsePositive
                          ? 'border-slate-400 bg-slate-200 text-slate-700'
                          : 'border-slate-300 bg-white text-slate-700 hover:bg-slate-50'
                      }`}
                    >
                      {isFalsePositive ? '已标记误报' : '标记误报'}
                    </button>
                  </div>
                )}
              </article>
            );
          })
        )}
      </div>
    </section>
  );
}
