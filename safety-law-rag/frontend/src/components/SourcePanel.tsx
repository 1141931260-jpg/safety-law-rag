import { useEffect, useMemo, useState } from 'react';
import { getDocument } from '../api/documents';
import type { Citation, RetrievalTrace } from '../types/chat';
import type { DocumentDetail } from '../types/document';
import { MarkdownBody } from './DocumentDetailPanel';
import { displayDate } from '../utils/date';
import { displayTitle } from '../utils/title';

interface Props {
  width: number;
  citations: Citation[];
  activeCitation: Citation | null;
  analysis: RetrievalTrace | null;
  collapsed: boolean;
  onToggle: () => void;
}

interface CitationGroup {
  documentId: string;
  title: string;
  citations: Citation[];
}

function groupCitations(citations: Citation[]): CitationGroup[] {
  const groups = new Map<string, CitationGroup>();
  for (const citation of citations) {
    const key = citation.document_id || citation.title;
    const group = groups.get(key) ?? { documentId: citation.document_id, title: citation.title, citations: [] };
    const uniqueKey = citation.chunk_id || `${citation.chunk_index}-${citation.content || citation.content_preview}`;
    if (!group.citations.some((item) => (item.chunk_id || `${item.chunk_index}-${item.content || item.content_preview}`) === uniqueKey)) {
      group.citations.push(citation);
    }
    groups.set(key, group);
  }
  return Array.from(groups.values());
}

export default function SourcePanel({ width, citations, activeCitation, analysis, collapsed, onToggle }: Props) {
  const citationGroups = useMemo(() => groupCitations(citations), [citations]);
  const [selectedCitation, setSelectedCitation] = useState<Citation | null>(null);
  const [document, setDocument] = useState<DocumentDetail | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const showingDetail = Boolean(selectedCitation);

  useEffect(() => {
    setSelectedCitation(null);
    setDocument(null);
    setError('');
  }, [citations]);

  useEffect(() => {
    if (!activeCitation) return;
    openCitation(activeCitation);
  }, [activeCitation?.chunk_id, activeCitation?.document_id, activeCitation?.content_preview]);

  async function openCitation(citation: Citation) {
    setSelectedCitation(citation);
    setDocument(null);
    setError('');
    if (!citation.document_id) {
      setError('引用缺少文档 ID，无法打开来源全文');
      return;
    }
    setLoading(true);
    try {
      setDocument(await getDocument(citation.document_id));
    } catch (err) {
      setError(err instanceof Error ? err.message : '文档加载失败');
    } finally {
      setLoading(false);
    }
  }

  async function openSource(group: CitationGroup) {
    const firstCitation = group.citations[0];
    if (!firstCitation) return;
    await openCitation(firstCitation);
  }

  function backToList() {
    setSelectedCitation(null);
    setDocument(null);
    setError('');
  }

  if (collapsed) {
    return (
      <aside className="hidden w-14 shrink-0 border-l border-[var(--color-border)] bg-[var(--color-bg-soft)] px-2 py-5 lg:flex lg:items-start lg:justify-center">
        <button
          onClick={onToggle}
          title="展开引用来源"
          className="rounded-full border border-[var(--color-border)] bg-white/90 px-3 py-3 text-sm font-semibold text-[var(--color-gold-dark)] shadow-sm transition hover:border-[var(--color-gold)] hover:bg-white"
        >
          ‹
        </button>
      </aside>
    );
  }

  return (
    <aside
      className="hidden shrink-0 border-l border-[var(--color-border)] bg-[var(--color-bg-soft)] p-5 lg:flex lg:h-full lg:flex-col"
      style={{ width }}
    >
      <div className="mb-4 flex items-center justify-between gap-3">
        <h2 className="text-base font-semibold text-[var(--color-ink)]">{showingDetail ? '来源全文' : '引用来源'}</h2>
        <button
          onClick={onToggle}
          title="折叠引用来源"
          className="rounded-full border border-[var(--color-border)] bg-white/90 px-3 py-1 text-sm font-semibold text-[var(--color-gold-dark)] shadow-sm transition hover:border-[var(--color-gold)] hover:bg-white"
        >
          ›
        </button>
      </div>
      {showingDetail ? (
        <div className="flex min-h-0 flex-1 flex-col">
          <div className="mb-3 flex items-center justify-between gap-2">
            <button
              type="button"
              onClick={backToList}
              className="inline-flex w-fit items-center gap-1 rounded-full border border-[var(--color-border)] bg-white/80 px-3 py-1.5 text-xs font-semibold text-[var(--color-gold-dark)] transition hover:border-[var(--color-gold)] hover:bg-white"
            >
              ‹ 返回引用来源
            </button>
          </div>
          <div className="light-scrollbar min-h-0 flex-1 overflow-y-auto rounded-2xl border border-[var(--color-border)] bg-white/70 p-4 pr-2 break-words gold-shadow">
            {loading && <div className="text-sm text-[var(--color-muted)]">正在加载全文...</div>}
            {error && <div className="text-sm text-red-600">{error}</div>}
            {document && (
              <>
                <div className="mb-4 border-b border-[var(--color-border)] pb-3">
                  <div className="text-sm font-semibold leading-6 text-[var(--color-ink)]">{displayTitle(document.title)}</div>
                  <div className="mt-1 text-xs text-[var(--color-muted)]">{displayDate(document.created_at)}</div>
                </div>
                <div className="text-xs leading-6">
                  <MarkdownBody
                    key={selectedCitation?.chunk_id || selectedCitation?.content_preview}
                    content={document.content}
                    highlightText={selectedCitation?.content || selectedCitation?.content_preview}
                  />
                </div>
              </>
            )}
          </div>
        </div>
      ) : (
        <div className="light-scrollbar min-h-0 flex-1 space-y-3 overflow-y-auto pr-2">
          {analysis && (
            <div className="rounded-2xl border border-[var(--color-border)] bg-white/70 p-4 text-xs leading-5 text-[var(--color-muted)] gold-shadow">
              <div className="mb-2 flex items-center justify-between gap-2">
                <span className="text-sm font-semibold text-[var(--color-ink)]">检索路线</span>
                {analysis.rejected && (
                  <span className="rounded-full bg-amber-100 px-2 py-0.5 text-[11px] font-semibold text-amber-800">低分拒答</span>
                )}
              </div>
              <div>意图：{analysis.query.intent_label}</div>
              {analysis.query.document_hint && <div>法规：{displayTitle(analysis.query.document_hint)}</div>}
              {analysis.query.subject_hint && <div>对象：{analysis.query.subject_hint}</div>}
              {analysis.query.article_no && <div>条文：{analysis.query.article_no}</div>}
              <div>
                召回：精确 {analysis.exact_count} · BM25 {analysis.bm25_count ?? 0} · 向量 {analysis.vector_count} · 入选 {analysis.final_count}
                {analysis.vector_degraded && '（向量降级，纯 BM25 模式）'}
              </div>
              <div>
                重排：{analysis.rerank_used ? `已启用 (${analysis.rerank_model || 'API'})` : 'RRF 融合排序'}
                {analysis.include_abolished ? ' · 含历史/废止' : ' · 仅现行有效'}
              </div>
              {analysis.query.rewritten_question !== analysis.query.original_question && (
                <div className="mt-2 border-t border-[var(--color-border)] pt-2">
                  改写：{analysis.query.rewritten_question}
                </div>
              )}
            </div>
          )}
          {citationGroups.map((group) => {
            const firstCitation = group.citations[0];
            if (!firstCitation) return null;
            const maxScore = Math.max(...group.citations.map((item) => item.score ?? 0));
            const isAbolished = firstCitation.law_status === 'abolished';
            return (
            <button
              key={group.documentId}
              type="button"
              onClick={() => openSource(group)}
              className="block w-full rounded-2xl border border-[var(--color-border)] bg-white/70 p-4 text-left transition hover:-translate-y-0.5 hover:border-[var(--color-gold)] gold-shadow"
            >
              <div className="mb-1.5 flex items-start justify-between gap-2">
                <div className="text-sm font-semibold text-[var(--color-ink)]">{displayTitle(group.title)}</div>
                <span
                  className={`shrink-0 rounded-full px-2 py-0.5 text-[10px] font-semibold ${
                    isAbolished ? 'bg-red-100 text-red-700' : 'bg-emerald-100 text-emerald-700'
                  }`}
                >
                  {isAbolished ? '已废止' : '现行'}
                </span>
              </div>
              {(firstCitation.doc_code || firstCitation.clause_id) && (
                <div className="mb-1.5 text-[11px] text-[var(--color-gold-dark)]">
                  {[firstCitation.doc_code, firstCitation.clause_id].filter(Boolean).join(' · ')}
                </div>
              )}
              <div className="mb-3 text-xs text-[var(--color-muted)]">
                共 {group.citations.length} 处引用
                {maxScore ? ` · 相关度 ${(Math.min(1, maxScore) * 100).toFixed(1)}%` : ''}
              </div>
              <p className="text-xs leading-5 text-[var(--color-muted)]">{firstCitation.content_preview}</p>
            </button>
            );
          })}
        </div>
      )}
    </aside>
  );
}
