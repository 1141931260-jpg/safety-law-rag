import { useState, type MouseEvent, type ReactNode } from 'react';
import type { Citation, RetrievalTrace } from '../types/chat';
import ErrorBoundary from './ErrorBoundary';
import Sidebar from './Sidebar';
import SourcePanel from './SourcePanel';
import TopNav, { type AppPage } from './TopNav';

interface Props {
  children: ReactNode;
  page: AppPage;
  onNavigate: (page: AppPage) => void;
  topRightSlot?: ReactNode;
  onNewChat: () => void;
  activeConversationId: string;
  activeDocumentId: string;
  historyVersion: number;
  documentVersion: number;
  onSelectConversation: (id: string) => void;
  onConversationDeleted: (id: string) => void;
  onSelectDocument: (id: string) => void;
  citations: Citation[];
  activeCitation: Citation | null;
  analysis: RetrievalTrace | null;
  showSource: boolean;
  sourceCollapsed: boolean;
  onToggleSource: () => void;
}

const sidebarMin = 220;
const sidebarMax = 380;
const sourceMin = 300;
const sourceMax = 760;

function clamp(value: number, min: number, max: number) {
  return Math.min(max, Math.max(min, value));
}

function savedWidth(key: string, fallback: number) {
  const value = Number(window.localStorage.getItem(key));
  return Number.isFinite(value) && value > 0 ? value : fallback;
}

export default function Layout({
  children,
  page,
  onNavigate,
  topRightSlot,
  onNewChat,
  activeConversationId,
  activeDocumentId,
  historyVersion,
  documentVersion,
  onSelectConversation,
  onConversationDeleted,
  onSelectDocument,
  citations,
  activeCitation,
  analysis,
  showSource,
  sourceCollapsed,
  onToggleSource,
}: Props) {
  const [sidebarWidth, setSidebarWidth] = useState(() => savedWidth('layout.sidebarWidth', 256));
  const [sourceWidth, setSourceWidth] = useState(() => savedWidth('layout.sourceWidth', 380));
  const showSidebar = page !== 'audit';

  function startResize(side: 'left' | 'right', event: MouseEvent<HTMLDivElement>) {
    event.preventDefault();
    document.body.classList.add('select-none', 'cursor-col-resize');

    function move(moveEvent: globalThis.MouseEvent) {
      if (side === 'left') {
        const next = clamp(moveEvent.clientX, sidebarMin, sidebarMax);
        setSidebarWidth(next);
        window.localStorage.setItem('layout.sidebarWidth', String(next));
      } else {
        const next = clamp(window.innerWidth - moveEvent.clientX, sourceMin, sourceMax);
        setSourceWidth(next);
        window.localStorage.setItem('layout.sourceWidth', String(next));
      }
    }

    function stop() {
      document.body.classList.remove('select-none', 'cursor-col-resize');
      window.removeEventListener('mousemove', move);
      window.removeEventListener('mouseup', stop);
    }

    window.addEventListener('mousemove', move);
    window.addEventListener('mouseup', stop);
  }

  return (
    <div className="flex h-screen flex-col overflow-hidden bg-[var(--color-bg)]">
      <TopNav page={page} onNavigate={onNavigate} rightSlot={topRightSlot} />
      <div className="flex min-h-0 flex-1 overflow-hidden">
        {showSidebar && (
          <>
            <div className="h-full shrink-0" style={{ width: sidebarWidth }}>
              <Sidebar
                page={page}
                onNavigate={onNavigate}
                onNewChat={onNewChat}
                activeConversationId={activeConversationId}
                activeDocumentId={activeDocumentId}
                historyVersion={historyVersion}
                documentVersion={documentVersion}
                onSelectConversation={onSelectConversation}
                onConversationDeleted={onConversationDeleted}
                onSelectDocument={onSelectDocument}
              />
            </div>
            <div
              role="separator"
              aria-label="调整左侧宽度"
              onMouseDown={(event) => startResize('left', event)}
              className="group hidden w-1 shrink-0 cursor-col-resize bg-transparent transition hover:bg-blue-400/50 md:block"
            >
              <div className="h-full w-px bg-slate-200 group-hover:bg-blue-500" />
            </div>
          </>
        )}
        <main key={page} className="animate-page-enter min-w-0 flex-1 overflow-hidden">{children}</main>
        {showSource && (
          <ErrorBoundary resetKey={`${activeCitation?.chunk_id ?? ''}-${citations.length}`}>
            {!sourceCollapsed && (
              <div
                role="separator"
                aria-label="调整右侧宽度"
                onMouseDown={(event) => startResize('right', event)}
                className="group hidden w-1 shrink-0 cursor-col-resize bg-transparent transition hover:bg-blue-400/50 lg:block"
              >
                <div className="ml-auto h-full w-px bg-[var(--color-border)] group-hover:bg-blue-500" />
              </div>
            )}
            <SourcePanel
              width={sourceWidth}
              citations={citations}
              activeCitation={activeCitation}
              analysis={analysis}
              collapsed={sourceCollapsed}
              onToggle={onToggleSource}
            />
          </ErrorBoundary>
        )}
      </div>
    </div>
  );
}
