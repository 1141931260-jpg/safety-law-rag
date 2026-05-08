import { useEffect, useState } from 'react';
import ChatWindow from '../components/ChatWindow';
import { getConversation, streamChat } from '../api/chat';
import type { ChatMessage, Citation } from '../types/chat';

const examples = [
  '主要负责人有哪些安全生产职责？',
  '安全生产法对隐患排查有什么要求？',
  '事故报告和调查处理有哪些规定？',
  '从业人员有哪些安全生产权利和义务？',
];

interface Props {
  conversationId: string;
  onCitations: (citations: Citation[]) => void;
  onConversationReady: (id: string) => void;
  onHistoryChanged: () => void;
}

export default function ChatPage({ conversationId: initialConversationId, onCitations, onConversationReady, onHistoryChanged }: Props) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [conversationId, setConversationId] = useState(initialConversationId);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (!initialConversationId) {
      setMessages([]);
      setConversationId('');
      onCitations([]);
      return;
    }

    let alive = true;
    getConversation(initialConversationId)
      .then((detail) => {
        if (!alive) return;
        setConversationId(detail.id);
        setMessages(detail.messages);
        const lastCitations = [...detail.messages].reverse().find((message) => message.citations?.length)?.citations ?? [];
        onCitations(lastCitations);
      })
      .catch(() => {
        if (!alive) return;
        setMessages([]);
        onCitations([]);
      });
    return () => {
      alive = false;
    };
  }, [initialConversationId, onCitations]);

  function send(question: string) {
    const userMsg: ChatMessage = { id: crypto.randomUUID(), role: 'user', content: question };
    const assistantId = crypto.randomUUID();
    setMessages((prev) => [...prev, userMsg, { id: assistantId, role: 'assistant', content: '' }]);
    setLoading(true);
    onCitations([]);

    streamChat(
      { conversation_id: conversationId, question },
      {
        onToken: (token) => {
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, content: m.content + token } : m)));
        },
        onConversation: (id) => {
          setConversationId(id);
          onConversationReady(id);
        },
        onCitations,
        onDone: () => {
          setLoading(false);
          onHistoryChanged();
        },
        onError: (message) => {
          setLoading(false);
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, content: m.content || `出错：${message}` } : m)));
        },
      },
    );
  }

  if (messages.length === 0) {
    return (
      <div className="flex h-full flex-col">
        <div className="flex flex-1 items-center justify-center px-8">
          <div className="max-w-3xl text-center">
            <div className="mx-auto mb-6 flex h-16 w-16 items-center justify-center rounded-full border border-[var(--color-gold)] bg-white/70 text-2xl font-bold text-[var(--color-gold-dark)] gold-shadow">
              问
            </div>
            <h1 className="text-4xl font-semibold tracking-wide">安规问答</h1>
            <p className="mt-3 text-lg text-[var(--color-muted)]">安全法规问答，基于私有知识库。</p>
            <p className="mt-2 text-sm text-[var(--color-muted)]">上传法规、制度、标准文件后，可基于引用来源进行问答。</p>
            <div className="mt-8 grid gap-4 md:grid-cols-2">
              {examples.map((q) => (
                <button
                  key={q}
                  onClick={() => send(q)}
                  className="rounded-3xl border border-[var(--color-border)] bg-white/60 p-5 text-left text-sm transition hover:-translate-y-1 hover:border-[var(--color-gold)] gold-shadow"
                >
                  <span className="mr-2 text-[var(--color-gold-dark)]">•</span>{q}
                </button>
              ))}
            </div>
          </div>
        </div>
        <div className="border-t border-[var(--color-border)] px-8 py-5">
          <div className="mx-auto max-w-4xl">
            <ChatWindow messages={[]} loading={loading} onSend={send} />
          </div>
        </div>
      </div>
    );
  }

  return <ChatWindow messages={messages} loading={loading} onSend={send} />;
}
