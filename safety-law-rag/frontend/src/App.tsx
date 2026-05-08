import { useEffect, useState } from 'react';
import Layout from './components/Layout';
import ChatPage from './pages/ChatPage';
import KnowledgeBasePage from './pages/KnowledgeBasePage';
import type { Citation } from './types/chat';

export default function App() {
  const [page, setPage] = useState<'chat' | 'knowledge'>('chat');
  const [citations, setCitations] = useState<Citation[]>([]);
  const [sourceCollapsed, setSourceCollapsed] = useState(false);
  const [chatSessionKey, setChatSessionKey] = useState(0);
  const [activeConversationId, setActiveConversationId] = useState('');
  const [historyVersion, setHistoryVersion] = useState(0);

  useEffect(() => {
    if (citations.length > 0) {
      setSourceCollapsed(false);
    }
  }, [citations.length]);

  function startNewChat() {
    setCitations([]);
    setSourceCollapsed(false);
    setActiveConversationId('');
    setChatSessionKey((value) => value + 1);
    setPage('chat');
  }

  function selectConversation(id: string) {
    setCitations([]);
    setSourceCollapsed(false);
    setActiveConversationId(id);
    setChatSessionKey((value) => value + 1);
    setPage('chat');
  }

  return (
    <Layout
      page={page}
      onNavigate={setPage}
      onNewChat={startNewChat}
      activeConversationId={activeConversationId}
      historyVersion={historyVersion}
      onSelectConversation={selectConversation}
      citations={page === 'chat' ? citations : []}
      showSource={page === 'chat' && citations.length > 0}
      sourceCollapsed={sourceCollapsed}
      onToggleSource={() => setSourceCollapsed((value) => !value)}
    >
      {page === 'chat' ? (
        <ChatPage
          key={chatSessionKey}
          conversationId={activeConversationId}
          onCitations={setCitations}
          onConversationReady={setActiveConversationId}
          onHistoryChanged={() => setHistoryVersion((value) => value + 1)}
        />
      ) : (
        <KnowledgeBasePage />
      )}
    </Layout>
  );
}
