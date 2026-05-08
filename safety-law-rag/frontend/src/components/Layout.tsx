import type { ReactNode } from 'react';
import type { Citation } from '../types/chat';
import Sidebar from './Sidebar';
import SourcePanel from './SourcePanel';

interface Props {
  children: ReactNode;
  page: 'chat' | 'knowledge';
  onNavigate: (page: 'chat' | 'knowledge') => void;
  onNewChat: () => void;
  activeConversationId: string;
  historyVersion: number;
  onSelectConversation: (id: string) => void;
  citations: Citation[];
  showSource: boolean;
  sourceCollapsed: boolean;
  onToggleSource: () => void;
}

export default function Layout({
  children,
  page,
  onNavigate,
  onNewChat,
  activeConversationId,
  historyVersion,
  onSelectConversation,
  citations,
  showSource,
  sourceCollapsed,
  onToggleSource,
}: Props) {
  return (
    <div className="flex h-screen overflow-hidden bg-[var(--color-bg)]">
      <Sidebar
        page={page}
        onNavigate={onNavigate}
        onNewChat={onNewChat}
        activeConversationId={activeConversationId}
        historyVersion={historyVersion}
        onSelectConversation={onSelectConversation}
      />
      <main className="flex-1 overflow-hidden">{children}</main>
      {showSource && <SourcePanel citations={citations} collapsed={sourceCollapsed} onToggle={onToggleSource} />}
    </div>
  );
}
