import { useEffect, useMemo, useState } from 'react';
import { deleteConversation, listConversations } from '../api/chat';
import { listDocuments } from '../api/documents';
import type { ConversationItem } from '../types/chat';
import type { DocumentItem } from '../types/document';
import { displayTitle } from '../utils/title';
import type { AppPage } from './TopNav';

interface Props {
  page: AppPage;
  onNavigate: (page: AppPage) => void;
  onNewChat: () => void;
  activeConversationId: string;
  activeDocumentId: string;
  historyVersion: number;
  documentVersion: number;
  onSelectConversation: (id: string) => void;
  onConversationDeleted: (id: string) => void;
  onSelectDocument: (id: string) => void;
}

export default function Sidebar({
  page,
  onNavigate,
  onNewChat,
  activeConversationId,
  activeDocumentId,
  historyVersion,
  documentVersion,
  onSelectConversation,
  onConversationDeleted,
  onSelectDocument,
}: Props) {
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [conversations, setConversations] = useState<ConversationItem[]>([]);
  const [docQuery, setDocQuery] = useState('');

  useEffect(() => {
    listDocuments()
      .then(setDocuments)
      .catch(() => setDocuments([]));
  }, [documentVersion]);

  useEffect(() => {
    listConversations()
      .then(setConversations)
      .catch(() => setConversations([]));
  }, [historyVersion]);

  const filteredDocs = useMemo(() => {
    const q = docQuery.trim().toLowerCase();
    if (!q) return documents;
    return documents.filter((doc) => {
      const hay = `${displayTitle(doc.title)} ${doc.doc_code ?? ''} ${doc.effective_date ?? ''}`.toLowerCase();
      return hay.includes(q);
    });
  }, [documents, docQuery]);

  async function removeConversation(id: string) {
    if (!window.confirm('确定删除这条历史对话吗？')) return;
    await deleteConversation(id);
    setConversations((items) => items.filter((item) => item.id !== id));
    onConversationDeleted(id);
  }

  return (
    <aside className="flex h-full w-full shrink-0 flex-col bg-gradient-to-b from-[#0f2445] via-[#0d1f3c] to-[#09162b] px-4 py-5 text-slate-100">
      <div className="mb-5 flex items-center justify-between gap-2">
        <div className="text-[11px] font-semibold uppercase tracking-widest text-[var(--color-sidebar-muted)]">
          工作区导航
        </div>
        <button
          type="button"
          onClick={onNewChat}
          className="inline-flex items-center gap-1 rounded-lg border border-blue-400/40 bg-blue-500/20 px-2.5 py-1 text-xs font-medium text-blue-100 transition hover:bg-blue-500/35 active:scale-[0.97]"
        >
          <span>+</span>
          <span>新对话</span>
        </button>
      </div>

      <div className="mb-5">
        <div className="mb-2 flex items-center justify-between text-xs text-[var(--color-sidebar-muted)]">
          <span className="flex items-center gap-1.5 font-medium">
            <span>法规知识库</span>
            <span className="rounded-full bg-white/10 px-1.5 py-0.5 text-[10px] font-semibold text-blue-200">
              {documents.length}
            </span>
          </span>
          <button
            type="button"
            onClick={() => onNavigate('knowledge')}
            className="text-[11px] font-medium text-blue-300 transition hover:text-blue-200 hover:underline"
          >
            管理
          </button>
        </div>

        {documents.length > 6 && (
          <div className="relative mb-2">
            <input
              type="text"
              value={docQuery}
              onChange={(e) => setDocQuery(e.target.value)}
              placeholder={`快速筛选 ${documents.length} 部法规...`}
              className="w-full rounded-lg border border-white/10 bg-white/[0.06] py-1.5 pl-7 pr-6 text-xs text-slate-100 placeholder:text-slate-400 outline-none transition focus:border-blue-400/60 focus:bg-white/10"
            />
            <svg
              viewBox="0 0 20 20"
              className="pointer-events-none absolute left-2 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-slate-400"
              fill="none"
              stroke="currentColor"
              strokeWidth="2"
            >
              <circle cx="9" cy="9" r="6" />
              <path d="M13.5 13.5L17 17" strokeLinecap="round" />
            </svg>
            {docQuery && (
              <button
                type="button"
                aria-label="清空搜索"
                onClick={() => setDocQuery('')}
                className="absolute right-2 top-1/2 -translate-y-1/2 text-xs text-slate-400 hover:text-white"
              >
                ×
              </button>
            )}
          </div>
        )}

        <div className="themed-scrollbar max-h-48 space-y-1 overflow-y-auto pr-1">
          {filteredDocs.length === 0 ? (
            <div className="rounded-xl border border-white/10 px-3 py-3 text-xs text-slate-400">
              {documents.length === 0 ? '暂无法规文档' : '未匹配到相关法规'}
            </div>
          ) : (
            filteredDocs.map((doc) => {
              const selected = page === 'knowledge' && activeDocumentId === doc.id;
              return (
                <button
                  key={doc.id}
                  type="button"
                  onClick={() => onSelectDocument(doc.id)}
                  className={`flex w-full items-center justify-between gap-2 rounded-xl border px-3 py-2 text-left transition-all duration-150 ${
                    selected
                      ? 'border-blue-400/65 bg-blue-500/25 text-white shadow-[0_2px_8px_rgba(29,78,216,0.22)]'
                      : 'border-white/[0.07] bg-white/[0.03] text-slate-200 hover:border-blue-400/35 hover:bg-white/[0.09]'
                  }`}
                >
                  <span className="truncate text-xs font-medium" title={displayTitle(doc.title)}>
                    {displayTitle(doc.title)}
                  </span>
                  {doc.law_status === 'abolished' && (
                    <span className="shrink-0 rounded bg-red-500/20 px-1.5 py-0.5 text-[10px] text-red-200">废止</span>
                  )}
                </button>
              );
            })
          )}
        </div>
      </div>

      <div className="flex min-h-0 flex-1 flex-col">
        <div className="mb-2 flex items-center justify-between text-xs text-[var(--color-sidebar-muted)]">
          <span className="font-medium">历史对话</span>
          {conversations.length > 0 && (
            <span className="text-[10px] text-slate-400">{conversations.length} 条</span>
          )}
        </div>
        <div className="themed-scrollbar min-h-0 flex-1 space-y-1.5 overflow-y-auto pr-1">
          {conversations.length === 0 ? (
            <div className="rounded-xl border border-white/10 px-3 py-3 text-xs text-slate-400">暂无历史对话</div>
          ) : (
            conversations.map((item) => (
              <div
                key={item.id}
                role="button"
                tabIndex={0}
                onClick={() => onSelectConversation(item.id)}
                onKeyDown={(event) => {
                  if (event.key === 'Enter' || event.key === ' ') {
                    event.preventDefault();
                    onSelectConversation(item.id);
                  }
                }}
                className={`group flex w-full cursor-pointer items-center gap-2 rounded-xl border px-3 py-2.5 text-left transition-all duration-150 ${
                  activeConversationId === item.id && page === 'chat'
                    ? 'border-blue-400/60 bg-blue-500/20 text-white shadow-[0_2px_8px_rgba(29,78,216,0.18)]'
                    : 'border-white/[0.07] bg-white/[0.03] text-slate-300 hover:border-white/15 hover:bg-white/[0.09]'
                }`}
              >
                <div className="min-w-0 flex-1">
                  <div className="truncate text-xs font-medium" title={item.title}>{item.title}</div>
                  <div className="mt-0.5 text-[11px] text-slate-400">{item.message_count} 条消息</div>
                </div>
                <button
                  type="button"
                  aria-label="删除历史对话"
                  onClick={(event) => {
                    event.stopPropagation();
                    removeConversation(item.id);
                  }}
                  className="shrink-0 rounded-lg border border-white/15 px-2 py-0.5 text-[11px] text-slate-300 opacity-0 transition hover:border-red-400 hover:text-red-300 group-hover:opacity-100"
                >
                  删除
                </button>
              </div>
            ))
          )}
        </div>
      </div>
    </aside>
  );
}
