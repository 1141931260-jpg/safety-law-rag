import { useEffect, useState } from 'react';
import { listConversations } from '../api/chat';
import { listDocuments } from '../api/documents';
import type { ConversationItem } from '../types/chat';
import type { DocumentItem } from '../types/document';
import { displayTitle } from '../utils/title';

interface Props {
  page: 'chat' | 'knowledge';
  onNavigate: (page: 'chat' | 'knowledge') => void;
  onNewChat: () => void;
  activeConversationId: string;
  historyVersion: number;
  onSelectConversation: (id: string) => void;
}

const statusText: Record<string, string> = {
  uploaded: '待索引',
  indexing: '索引中',
  indexed: '已索引',
  failed: '失败',
};

export default function Sidebar({ page, onNavigate, onNewChat, activeConversationId, historyVersion, onSelectConversation }: Props) {
  const [documents, setDocuments] = useState<DocumentItem[]>([]);
  const [conversations, setConversations] = useState<ConversationItem[]>([]);

  useEffect(() => {
    listDocuments()
      .then(setDocuments)
      .catch(() => setDocuments([]));
  }, []);

  useEffect(() => {
    listConversations()
      .then(setConversations)
      .catch(() => setConversations([]));
  }, [historyVersion]);

  return (
    <aside className="flex w-[260px] shrink-0 flex-col bg-[var(--color-sidebar)] px-5 py-6 text-[#f6ecd8]">
      <div className="mb-8 flex items-center justify-between gap-3">
        <div className="flex min-w-0 items-center gap-3">
          <div className="flex h-11 w-11 shrink-0 items-center justify-center rounded-full border border-[var(--color-gold)] bg-[#2b220d] text-lg font-bold text-[var(--color-gold)]">
            安
          </div>
          <div className="min-w-0">
            <div className="truncate text-lg font-semibold tracking-wide">安规问答</div>
            <div className="truncate text-xs text-[var(--color-sidebar-muted)]">安全法规，本地知识库</div>
          </div>
        </div>
        <div className="group relative shrink-0">
          <button
            type="button"
            onClick={onNewChat}
            aria-label="新建对话"
            className="flex h-9 w-9 items-center justify-center rounded-full border border-[var(--color-gold)] bg-[#2b220d] text-xl leading-none text-[var(--color-gold)] transition hover:bg-[var(--color-gold)] hover:text-[#211805]"
          >
            +
          </button>
          <div className="pointer-events-none absolute left-full top-1/2 z-10 ml-2 -translate-y-1/2 whitespace-nowrap rounded-lg border border-[#33280f] bg-[#211a0a] px-3 py-2 text-xs text-[#f6ecd8] opacity-0 shadow-lg transition group-hover:opacity-100">
            新建对话
          </div>
        </div>
      </div>

      <nav className="space-y-2">
        <button
          onClick={() => onNavigate('chat')}
          className={`w-full rounded-xl px-4 py-3 text-left text-sm font-semibold transition ${page === 'chat' ? 'bg-[#2b220d] text-[var(--color-gold)]' : 'text-[#cab88c] hover:bg-[#211a0a]'}`}
        >
          对话
        </button>
        <button
          onClick={() => onNavigate('knowledge')}
          className={`w-full rounded-xl px-4 py-3 text-left text-sm font-semibold transition ${page === 'knowledge' ? 'bg-[#2b220d] text-[var(--color-gold)]' : 'text-[#cab88c] hover:bg-[#211a0a]'}`}
        >
          知识库
        </button>
        <div className="themed-scrollbar max-h-44 space-y-2 overflow-y-auto pr-2">
          {documents.length === 0 ? (
            <div className="rounded-xl border border-[#33280f] px-3 py-4 text-xs leading-5 text-[#8e7d55]">暂无文档</div>
          ) : (
            documents.map((doc) => (
              <div key={doc.id} className="rounded-xl border border-[#33280f] bg-[#120f06] px-3 py-3">
                <div className="truncate text-xs font-medium text-[#cab88c]" title={displayTitle(doc.title)}>
                  {displayTitle(doc.title)}
                </div>
                <div className="mt-1 text-[11px] text-[#8e7d55]">{statusText[doc.status] ?? doc.status}</div>
              </div>
            ))
          )}
        </div>
      </nav>

      <div className="mt-8 min-h-0 flex-1">
        <div className="mb-3 text-xs text-[var(--color-sidebar-muted)]">历史对话</div>
        <div className="themed-scrollbar h-full max-h-[calc(100vh-410px)] min-h-80 space-y-2 overflow-y-auto pr-2">
          {conversations.length === 0 ? (
            <div className="rounded-xl border border-[#33280f] px-3 py-4 text-xs leading-5 text-[#8e7d55]">暂无历史对话</div>
          ) : (
            conversations.map((item) => (
              <button
                key={item.id}
                type="button"
                onClick={() => onSelectConversation(item.id)}
                className={`w-full rounded-xl border px-3 py-3 text-left transition ${
                  activeConversationId === item.id
                    ? 'border-[var(--color-gold)] bg-[#2b220d] text-[var(--color-gold)]'
                    : 'border-[#33280f] bg-[#120f06] text-[#cab88c] hover:bg-[#211a0a]'
                }`}
              >
                <div className="truncate text-xs font-medium" title={item.title}>{item.title}</div>
                <div className="mt-1 text-[11px] text-[#8e7d55]">{item.message_count} 条消息</div>
              </button>
            ))
          )}
        </div>
      </div>
    </aside>
  );
}
