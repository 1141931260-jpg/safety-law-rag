import { useEffect, useMemo, useState } from 'react';
import DocumentDetailPanel from '../components/DocumentDetailPanel';
import ImportDocumentModal from '../components/ImportDocumentModal';
import KnowledgeGraphView from '../components/KnowledgeGraphView';
import { deleteDocument, getDocument, listDocuments, updateDocumentContent, updateDocumentMetadata } from '../api/documents';
import type { DocumentDetail, DocumentItem, LawStatus } from '../types/document';
import { displayDate } from '../utils/date';
import { displayTitle } from '../utils/title';

type KBTab = 'library' | 'graph';
type HierarchyFilter = 'all' | 'law' | 'regulation' | 'ministerial' | 'standard';
type StatusFilter = 'all' | 'active' | 'abolished';

function classifyLawHierarchy(doc: DocumentItem): Exclude<HierarchyFilter, 'all'> {
  const title = displayTitle(doc.title).split('--')[0].trim();
  const code = (doc.doc_code || '').toUpperCase();
  if (/^(GB|AQ|HG|SY|DL|JGJ|SH|WS)/.test(code) || /GB\s*\d+|AQ\s*\d+|标准|规范/.test(title)) {
    return 'standard';
  }
  if (/法典$|法$/.test(title) && !/办法$|条例$|规定$|细则$/.test(title)) {
    return 'law';
  }
  if (/条例$/.test(title) || code.includes('国务院令')) {
    return 'regulation';
  }
  return 'ministerial';
}

function hierarchyBadge(kind: Exclude<HierarchyFilter, 'all'>) {
  switch (kind) {
    case 'law':
      return { label: '国家法律', cls: 'bg-rose-50 text-rose-700 border-rose-200' };
    case 'regulation':
      return { label: '行政法规', cls: 'bg-blue-50 text-blue-700 border-blue-200' };
    case 'standard':
      return { label: '国家标准', cls: 'bg-amber-50 text-amber-800 border-amber-200' };
    default:
      return { label: '部委规章', cls: 'bg-violet-50 text-violet-700 border-violet-200' };
  }
}

export default function KnowledgeBasePage({
  selectedDocumentId,
  onSelectedDocumentChange,
  onDocumentsChanged,
}: {
  selectedDocumentId: string;
  onSelectedDocumentChange: (id: string) => void;
  onDocumentsChanged: () => void;
}) {
  const [activeTab, setActiveTab] = useState<KBTab>('library');
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [importOpen, setImportOpen] = useState(false);

  // Filters for pure library view
  const [query, setQuery] = useState('');
  const [hierarchy, setHierarchy] = useState<HierarchyFilter>('all');
  const [statusFilter, setStatusFilter] = useState<StatusFilter>('all');

  // Slide-over Reader Drawer state
  const [drawerOpen, setDrawerOpen] = useState(false);
  const [selectedId, setSelectedId] = useState('');
  const [detail, setDetail] = useState<DocumentDetail | null>(null);
  const [loadingDetail, setLoadingDetail] = useState(false);
  const [detailError, setDetailError] = useState('');

  // Focused document when jumping to Graph tab
  const [graphDocId, setGraphDocId] = useState('');

  async function refresh() {
    const items = await listDocuments();
    setDocuments(items);
    if (selectedId && !items.some((item) => item.id === selectedId)) {
      setSelectedId('');
      setDetail(null);
      setDrawerOpen(false);
    }
  }

  useEffect(() => {
    refresh().catch(console.error);
  }, []);

  useEffect(() => {
    if (!documents.some((doc) => doc.status === 'uploaded' || doc.status === 'indexing')) return;
    const timer = window.setTimeout(() => {
      refresh().catch(console.error);
      onDocumentsChanged();
    }, 2500);
    return () => window.clearTimeout(timer);
  }, [documents]);

  useEffect(() => {
    if (selectedDocumentId && selectedDocumentId !== selectedId) {
      openDocumentDrawer(selectedDocumentId);
    }
  }, [selectedDocumentId]);

  useEffect(() => {
    if (!drawerOpen) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape') closeDrawer();
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [drawerOpen]);

  async function openDocumentDrawer(id: string) {
    setActiveTab('library');
    setSelectedId(id);
    setDrawerOpen(true);
    onSelectedDocumentChange(id);
    setLoadingDetail(true);
    setDetailError('');
    try {
      setDetail(await getDocument(id));
    } catch (error) {
      setDetail(null);
      setDetailError(error instanceof Error ? error.message : '文档内容加载失败');
    } finally {
      setLoadingDetail(false);
    }
  }

  function closeDrawer() {
    setDrawerOpen(false);
    setSelectedId('');
    onSelectedDocumentChange('');
  }

  function openGraphForDoc(docId: string) {
    setDrawerOpen(false);
    setGraphDocId(docId);
    setActiveTab('graph');
  }

  async function saveDocumentContent(content: string) {
    if (!selectedId) return;
    await updateDocumentContent(selectedId, content);
    await refresh();
    onDocumentsChanged();
    await openDocumentDrawer(selectedId);
  }

  async function saveDocumentMetadata(meta: { doc_code: string; effective_date: string; law_status: LawStatus }) {
    if (!selectedId) return;
    await updateDocumentMetadata(selectedId, meta);
    await refresh();
    onDocumentsChanged();
    await openDocumentDrawer(selectedId);
  }

  async function removeDocument(id: string, title: string) {
    if (!window.confirm(`确定删除「${displayTitle(title)}」吗？删除后对应的向量索引与图谱也将一并移除。`)) return;
    await deleteDocument(id);
    if (selectedId === id) {
      closeDrawer();
      setDetail(null);
    }
    if (graphDocId === id) {
      setGraphDocId('');
    }
    await refresh();
    onDocumentsChanged();
  }

  async function handleUploaded() {
    await refresh();
    onDocumentsChanged();
  }

  async function handleCreated(document: DocumentItem) {
    await refresh();
    onDocumentsChanged();
    await openDocumentDrawer(document.id);
  }

  const hierarchyCounts = useMemo(() => {
    const c = { all: documents.length, law: 0, regulation: 0, ministerial: 0, standard: 0 };
    for (const d of documents) {
      c[classifyLawHierarchy(d)] += 1;
    }
    return c;
  }, [documents]);

  const totalChunks = useMemo(
    () => documents.reduce((acc, d) => acc + (d.chunk_count ?? 0), 0),
    [documents],
  );

  const filteredDocs = useMemo(() => {
    const q = query.trim().toLowerCase();
    return documents.filter((doc) => {
      if (hierarchy !== 'all' && classifyLawHierarchy(doc) !== hierarchy) return false;
      if (statusFilter === 'active' && (doc.law_status || 'active') !== 'active') return false;
      if (statusFilter === 'abolished' && doc.law_status !== 'abolished') return false;
      if (!q) return true;
      const hay = `${displayTitle(doc.title)} ${doc.doc_code ?? ''} ${doc.effective_date ?? ''}`.toLowerCase();
      return hay.includes(q);
    });
  }, [documents, hierarchy, statusFilter, query]);

  return (
    <div className="relative flex h-full min-h-0 flex-col overflow-hidden bg-[var(--color-bg)]">
      {/* Yuxi-style Clean Workspace Sub-header */}
      <div className="flex shrink-0 flex-wrap items-center justify-between gap-3 border-b border-[var(--color-border)] bg-white px-6 py-3">
        <div className="flex items-center gap-4">
          <div className="flex rounded-xl bg-slate-100 p-1 text-xs font-semibold">
            <button
              type="button"
              onClick={() => setActiveTab('library')}
              className={`flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 transition ${
                activeTab === 'library'
                  ? 'bg-white text-[#0f2342] shadow-sm'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              <span>法规文档库</span>
              <span className="rounded-full bg-blue-50 px-1.5 py-0.2 text-[10px] font-bold text-blue-700">
                {documents.length}
              </span>
            </button>
            <button
              type="button"
              onClick={() => setActiveTab('graph')}
              className={`flex items-center gap-1.5 rounded-lg px-3.5 py-1.5 transition ${
                activeTab === 'graph'
                  ? 'bg-white text-[#0f2342] shadow-sm'
                  : 'text-slate-500 hover:text-slate-800'
              }`}
            >
              <span>知识图谱</span>
              <span className="rounded-full bg-rose-50 px-1.5 py-0.2 text-[10px] font-bold text-rose-600">
                KG
              </span>
            </button>
          </div>

          <div className="hidden items-center gap-2 text-xs text-slate-400 lg:flex">
            <span>共 {documents.length} 部法规</span>
            <span>·</span>
            <span>{totalChunks.toLocaleString()} 个条文向量切片</span>
          </div>
        </div>

        <button
          type="button"
          onClick={() => setImportOpen(true)}
          className="inline-flex h-9 items-center gap-1.5 rounded-xl bg-gradient-to-r from-[#122d54] to-[#1d4ed8] px-4 text-xs font-semibold text-white shadow-sm transition hover:brightness-110 active:scale-[0.98]"
        >
          <span>+</span>
          <span>导入法规</span>
        </button>
      </div>

      {/* Main Content Area: Pure Library OR Interactive Knowledge Graph */}
      {activeTab === 'graph' ? (
        <KnowledgeGraphView
          documents={documents}
          initialDocumentId={graphDocId}
          onOpenDocument={openDocumentDrawer}
          onDocumentsChanged={() => {
            refresh().catch(console.error);
            onDocumentsChanged();
          }}
        />
      ) : (
        <div className="flex min-h-0 flex-1 flex-col overflow-hidden px-6 py-5">
          {/* Pure Library Filter & Search Bar */}
          <div className="mb-4 flex shrink-0 flex-wrap items-center justify-between gap-3 rounded-2xl border border-slate-200/90 bg-white px-4 py-3 shadow-xs">
            <div className="flex flex-wrap items-center gap-1.5">
              {(
                [
                  { key: 'all', label: `全部 (${hierarchyCounts.all})` },
                  { key: 'law', label: `国家法律 (${hierarchyCounts.law})` },
                  { key: 'regulation', label: `行政法规 (${hierarchyCounts.regulation})` },
                  { key: 'ministerial', label: `部委规章 (${hierarchyCounts.ministerial})` },
                  { key: 'standard', label: `国家标准 (${hierarchyCounts.standard})` },
                ] as { key: HierarchyFilter; label: string }[]
              ).map((tab) => (
                <button
                  key={tab.key}
                  type="button"
                  onClick={() => setHierarchy(tab.key)}
                  className={`rounded-lg px-2.5 py-1.5 text-xs font-semibold transition ${
                    hierarchy === tab.key
                      ? 'bg-[#122d54] text-white'
                      : 'bg-slate-100 text-slate-600 hover:bg-slate-200/70'
                  }`}
                >
                  {tab.label}
                </button>
              ))}
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <div className="relative">
                <input
                  type="text"
                  value={query}
                  onChange={(e) => setQuery(e.target.value)}
                  placeholder="搜索法规名称、标准文号或施行日期..."
                  className="h-8 w-64 rounded-xl border border-slate-200 bg-slate-50 pl-8 pr-7 text-xs outline-none transition focus:border-blue-400 focus:bg-white focus:ring-2 focus:ring-blue-500/10"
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
                    onClick={() => setQuery('')}
                    className="absolute right-2.5 top-1/2 -translate-y-1/2 text-xs text-slate-400 hover:text-slate-700"
                  >
                    ×
                  </button>
                )}
              </div>

              <div className="flex rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-[11px] font-semibold">
                {(
                  [
                    { key: 'all', label: '全部效力' },
                    { key: 'active', label: '现行' },
                    { key: 'abolished', label: '废止' },
                  ] as { key: StatusFilter; label: string }[]
                ).map((st) => (
                  <button
                    key={st.key}
                    type="button"
                    onClick={() => setStatusFilter(st.key)}
                    className={`rounded-md px-2 py-1 transition ${
                      statusFilter === st.key ? 'bg-white text-[#0f2342] shadow-xs' : 'text-slate-500'
                    }`}
                  >
                    {st.label}
                  </button>
                ))}
              </div>
            </div>
          </div>

          {/* Full-Width Pure Document Table */}
          <div className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-2xl border border-slate-200/90 bg-white shadow-xs">
            <div className="grid shrink-0 grid-cols-[minmax(240px,1.8fr)_110px_150px_100px_84px_155px] items-center gap-3 border-b border-slate-100 bg-slate-50/80 px-5 py-3 text-[11px] font-semibold uppercase tracking-wider text-slate-500">
              <span>法规名称</span>
              <span>位阶分类</span>
              <span>标准 / 文号</span>
              <span>施行日期</span>
              <span className="text-right">向量切片</span>
              <span className="text-right">操作</span>
            </div>

            <div className="light-scrollbar min-h-0 flex-1 divide-y divide-slate-100 overflow-y-auto">
              {filteredDocs.length === 0 ? (
                <div className="flex h-60 flex-col items-center justify-center text-sm text-slate-400">
                  <div>{documents.length === 0 ? '知识库为空，点击右上角「+ 导入法规」开始构建' : '当前筛选条件下未找到匹配法规'}</div>
                </div>
              ) : (
                filteredDocs.map((doc) => {
                  const kind = classifyLawHierarchy(doc);
                  const hBadge = hierarchyBadge(kind);
                  const isAbolished = doc.law_status === 'abolished';
                  return (
                    <div
                      key={doc.id}
                      onClick={() => openDocumentDrawer(doc.id)}
                      className={`grid cursor-pointer grid-cols-[minmax(240px,1.8fr)_110px_150px_100px_84px_155px] items-center gap-3 px-5 py-3.5 text-sm transition-colors ${
                        selectedId === doc.id && drawerOpen
                          ? 'bg-blue-50/70'
                          : 'hover:bg-slate-50/80'
                      }`}
                    >
                      <div className="flex min-w-0 items-center gap-2">
                        <span
                          className="truncate font-semibold text-slate-900"
                          title={displayTitle(doc.title)}
                        >
                          {displayTitle(doc.title)}
                        </span>
                        <span
                          className={`shrink-0 rounded-full border px-1.5 py-0.5 text-[10px] font-semibold ${
                            isAbolished
                              ? 'border-red-200 bg-red-50 text-red-700'
                              : 'border-emerald-200 bg-emerald-50 text-emerald-700'
                          }`}
                        >
                          {isAbolished ? '已废止' : '现行'}
                        </span>
                        {doc.has_ai_graph && (
                          <span
                            title="已完成 AI 细粒度知识图谱抽取"
                            className="shrink-0 rounded-full bg-blue-50 px-1.5 py-0.5 text-[10px] font-semibold text-blue-700"
                          >
                            ✨KG
                          </span>
                        )}
                      </div>

                      <div>
                        <span className={`inline-block rounded-md border px-2 py-0.5 text-[11px] font-medium ${hBadge.cls}`}>
                          {hBadge.label}
                        </span>
                      </div>

                      <div className="truncate font-mono text-xs text-slate-600" title={doc.doc_code || ''}>
                        {doc.doc_code || '—'}
                      </div>

                      <div className="font-mono text-xs text-slate-500">
                        {doc.effective_date || displayDate(doc.created_at)}
                      </div>

                      <div className="text-right font-mono text-xs text-slate-500">
                        {doc.status === 'indexing' ? (
                          <span className="text-blue-600">索引中</span>
                        ) : (
                          `${doc.chunk_count ?? 0}`
                        )}
                      </div>

                      <div className="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            openDocumentDrawer(doc.id);
                          }}
                          className="rounded-lg border border-slate-200 bg-white px-2.5 py-1 text-xs font-medium text-slate-700 transition hover:border-blue-300 hover:text-blue-700"
                        >
                          阅读
                        </button>
                        <button
                          type="button"
                          onClick={(e) => {
                            e.stopPropagation();
                            openGraphForDoc(doc.id);
                          }}
                          className="rounded-lg border border-blue-200 bg-blue-50 px-2.5 py-1 text-xs font-medium text-blue-700 transition hover:bg-blue-100"
                        >
                          图谱
                        </button>
                        <button
                          type="button"
                          disabled={doc.status === 'indexing'}
                          onClick={(e) => {
                            e.stopPropagation();
                            removeDocument(doc.id, doc.title);
                          }}
                          className="rounded-lg px-2 py-1 text-xs font-medium text-slate-400 transition hover:bg-red-50 hover:text-red-600 disabled:opacity-40"
                        >
                          删除
                        </button>
                      </div>
                    </div>
                  );
                })
              )}
            </div>
          </div>
        </div>
      )}

      {/* Right Slide-Over Pure Reader Drawer */}
      {drawerOpen && (
        <div
          className="fixed inset-0 z-40 flex justify-end bg-slate-900/25 backdrop-blur-[1px] transition-opacity duration-200"
          onClick={closeDrawer}
        >
          <div
            className="animate-slide-right h-full w-full max-w-3xl border-l border-slate-200 bg-white shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <DocumentDetailPanel
              document={detail}
              loading={loadingDetail}
              error={detailError}
              onSave={saveDocumentContent}
              onSaveMetadata={saveDocumentMetadata}
              onOpenGraph={openGraphForDoc}
              onClose={closeDrawer}
            />
          </div>
        </div>
      )}

      {/* Decoupled Upload / Create Modal */}
      <ImportDocumentModal
        open={importOpen}
        onClose={() => setImportOpen(false)}
        onUploaded={handleUploaded}
        onCreated={handleCreated}
      />
    </div>
  );
}
