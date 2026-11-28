import { useCallback, useEffect, useState, type ReactNode } from 'react';
import Layout from './components/Layout';
import type { AppPage } from './components/TopNav';
import AuditPage from './pages/AuditPage';
import ChatPage from './pages/ChatPage';
import KnowledgeBasePage from './pages/KnowledgeBasePage';
import type { Citation, RetrievalTrace } from './types/chat';

export default function App() {
  const [page, setPage] = useState<AppPage>('chat');
  const [topRightSlot, setTopRightSlot] = useState<ReactNode>(null);
  const [citations, setCitations] = useState<Citation[]>([]);
  const [analysis, setAnalysis] = useState<RetrievalTrace | null>(null);
  const [sourceCollapsed, setSourceCollapsed] = useState(false);
  const [chatSessionKey, setChatSessionKey] = useState(0);
  const [activeConversationId, setActiveConversationId] = useState('');
  const [historyVersion, setHistoryVersion] = useState(0);
  const [activeDocumentId, setActiveDocumentId] = useState('');
  const [documentVersion, setDocumentVersion] = useState(0);
  const [activeCitation, setActiveCitation] = useState<Citation | null>(null);

  useEffect(() => {
    if (citations.length > 0) {
      setSourceCollapsed(false);
    }
  }, [citations.length]);

  const startNewChat = useCallback(() => {
    setCitations([]);
    setAnalysis(null);
    setActiveCitation(null);
    setSourceCollapsed(false);
    setActiveConversationId('');
    setChatSessionKey((value) => value + 1);
    setPage('chat');
  }, []);

  function selectConversation(id: string) {
    setCitations([]);
    setAnalysis(null);
    setActiveCitation(null);
    setSourceCollapsed(false);
    setActiveConversationId(id);
    setChatSessionKey((value) => value + 1);
    setPage('chat');
  }

  function conversationDeleted(id: string) {
    setHistoryVersion((value) => value + 1);
    if (activeConversationId === id) {
      setCitations([]);
      setAnalysis(null);
      setActiveCitation(null);
      setSourceCollapsed(false);
      setActiveConversationId('');
      setChatSessionKey((value) => value + 1);
    }
  }

  function selectDocument(id: string) {
    setActiveDocumentId(id);
    setPage('knowledge');
  }

  const openCitation = useCallback((citation: Citation) => {
    setActiveCitation(citation);
    setSourceCollapsed(false);
  }, []);

  const updateCitations = useCallback((nextCitations: Citation[]) => {
    setCitations(nextCitations);
    setActiveCitation(null);
  }, []);

  const updateAnalysis = useCallback((nextAnalysis: RetrievalTrace | null) => {
    setAnalysis(nextAnalysis);
  }, []);

  const historyChanged = useCallback(() => {
    setHistoryVersion((value) => value + 1);
  }, []);

  const defaultRightSlot =
    page === 'chat' ? (
      <button
        type="button"
        onClick={startNewChat}
        className="h-9 rounded-lg bg-gradient-to-r from-[#122d54] to-[#1b3f73] px-4 text-xs font-semibold text-white shadow-sm transition hover:brightness-110 active:scale-[0.98]"
      >
        + 新建问答
      </button>
    ) : null;

  return (
    <Layout
      page={page}
      onNavigate={setPage}
      topRightSlot={page === 'audit' ? topRightSlot : defaultRightSlot}
      onNewChat={startNewChat}
      activeConversationId={activeConversationId}
      activeDocumentId={activeDocumentId}
      historyVersion={historyVersion}
      documentVersion={documentVersion}
      onSelectConversation={selectConversation}
      onConversationDeleted={conversationDeleted}
      onSelectDocument={selectDocument}
      citations={page === 'chat' ? citations : []}
      activeCitation={page === 'chat' ? activeCitation : null}
      analysis={page === 'chat' ? analysis : null}
      showSource={page === 'chat' && (citations.length > 0 || Boolean(analysis))}
      sourceCollapsed={sourceCollapsed}
      onToggleSource={() => setSourceCollapsed((value) => !value)}
    >
      {page === 'chat' ? (
        <ChatPage
          key={chatSessionKey}
          conversationId={activeConversationId}
          citations={citations}
          onCitations={updateCitations}
          onAnalysis={updateAnalysis}
          onCitationClick={openCitation}
          onConversationReady={setActiveConversationId}
          onHistoryChanged={historyChanged}
        />
      ) : page === 'audit' ? (
        <AuditPage onTopRightSlotChange={setTopRightSlot} />
      ) : (
        <KnowledgeBasePage
          selectedDocumentId={activeDocumentId}
          onSelectedDocumentChange={setActiveDocumentId}
          onDocumentsChanged={() => setDocumentVersion((value) => value + 1)}
        />
      )}
    </Layout>
  );
}
