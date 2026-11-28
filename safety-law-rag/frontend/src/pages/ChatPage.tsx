import { useEffect, useRef, useState } from 'react';
import ChatInput from '../components/ChatInput';
import ChatWindow from '../components/ChatWindow';
import { getConversation, streamChat } from '../api/chat';
import type { ChatMessage, Citation, RetrievalTrace } from '../types/chat';

const examples = [
  {
    tag: '2026 新法',
    tagCls: 'bg-blue-50 text-blue-700 border-blue-200',
    question: '中华人民共和国危险化学品安全法对危险化学品目录管理制度是如何规定的？',
  },
  {
    tag: 'GB 30871-2022',
    tagCls: 'bg-amber-50 text-amber-800 border-amber-200',
    question: '特级、一级动火作业票有效期是多久？中断超多长时间须重新动火分析？',
  },
  {
    tag: '2026 生态环境法典',
    tagCls: 'bg-emerald-50 text-emerald-700 border-emerald-200',
    question: '排污单位实行排污许可管理应当遵守哪些核心规定？',
  },
  {
    tag: '职业健康与应急',
    tagCls: 'bg-slate-100 text-slate-700 border-slate-200',
    question: '职业病防治法规定用人单位应如何组织职业健康检查？费用由谁承担？',
  },
];

interface Props {
  conversationId: string;
  citations: Citation[];
  onCitations: (citations: Citation[]) => void;
  onAnalysis: (analysis: RetrievalTrace | null) => void;
  onCitationClick: (citation: Citation) => void;
  onConversationReady: (id: string) => void;
  onHistoryChanged: () => void;
}

export default function ChatPage({
  conversationId: initialConversationId,
  citations,
  onCitations,
  onAnalysis,
  onCitationClick,
  onConversationReady,
  onHistoryChanged,
}: Props) {
  const [messages, setMessages] = useState<ChatMessage[]>([]);
  const [conversationId, setConversationId] = useState(initialConversationId);
  const [loading, setLoading] = useState(false);
  const streamRef = useRef<EventSource | null>(null);

  function closeActiveStream() {
    if (streamRef.current) {
      streamRef.current.close();
      streamRef.current = null;
    }
  }

  useEffect(() => {
    return () => {
      closeActiveStream();
    };
  }, []);

  useEffect(() => {
    closeActiveStream();
    setLoading(false);
    if (!initialConversationId) {
      setMessages([]);
      setConversationId('');
      onCitations([]);
      onAnalysis(null);
      return;
    }

    let alive = true;
    getConversation(initialConversationId)
      .then((detail) => {
        if (!alive) return;
        setConversationId(detail.id);
        setMessages(detail.messages);
        const lastAssistant = [...detail.messages].reverse().find((message) => message.role === 'assistant');
        const lastCitations = [...detail.messages].reverse().find((message) => message.citations?.length)?.citations ?? [];
        onCitations(lastCitations);
        onAnalysis(lastAssistant?.analysis ?? null);
      })
      .catch(() => {
        if (!alive) return;
        setMessages([]);
        onCitations([]);
        onAnalysis(null);
      });
    return () => {
      alive = false;
    };
  }, [initialConversationId]);

  function send(question: string) {
    closeActiveStream();
    const userMsg: ChatMessage = { id: crypto.randomUUID(), role: 'user', content: question };
    const assistantId = crypto.randomUUID();
    setMessages((prev) => [...prev, userMsg, { id: assistantId, role: 'assistant', content: '' }]);
    setLoading(true);
    onCitations([]);
    onAnalysis(null);

    streamRef.current = streamChat(
      { conversation_id: conversationId, question },
      {
        onToken: (token) => {
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, content: m.content + token } : m)));
        },
        onConversation: (id) => {
          setConversationId(id);
          onConversationReady(id);
        },
        onCitations: (nextCitations) => {
          onCitations(nextCitations);
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, citations: nextCitations } : m)));
        },
        onAnalysis: (nextAnalysis) => {
          onAnalysis(nextAnalysis);
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, analysis: nextAnalysis } : m)));
        },
        onVerification: (nextVerification) => {
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, verification: nextVerification } : m)));
        },
        onDone: () => {
          streamRef.current = null;
          setLoading(false);
          onHistoryChanged();
        },
        onError: (message) => {
          streamRef.current = null;
          setLoading(false);
          setMessages((prev) => prev.map((m) => (m.id === assistantId ? { ...m, content: m.content || `出错：${message}` } : m)));
        },
      },
    );
  }

  if (messages.length === 0) {
    return (
      <div className="flex h-full flex-col">
        <div className="light-scrollbar flex flex-1 items-center justify-center overflow-y-auto px-6 py-8 md:px-8">
          <div className="w-full max-w-3xl text-center">
            <div className="mx-auto mb-5 flex h-14 w-14 items-center justify-center rounded-2xl bg-gradient-to-br from-[#163868] to-[#0f2342] text-xl font-bold text-white shadow-[0_8px_20px_rgba(18,45,84,0.24)]">
              问
            </div>
            <h1 className="text-3xl font-bold tracking-tight text-[#0f2342]">法规溯源问答</h1>
            <p className="mt-2.5 text-base text-[var(--color-muted)]">
              混合检索 + 现行法规过滤 + 引文核验与低分拒答保护
            </p>
            <p className="mt-1.5 text-xs text-slate-400">
              覆盖现行 EHS 法律、行政法规与核心强制国标，每条结论均自动绑定原始条款与校验状态。
            </p>
            <div className="mt-8 grid gap-3.5 text-left md:grid-cols-2">
              {examples.map((item, idx) => (
                <button
                  key={item.question}
                  type="button"
                  style={{ animationDelay: `${idx * 55}ms` }}
                  onClick={() => send(item.question)}
                  className="animate-fade-up group flex flex-col justify-between rounded-2xl border border-slate-200/90 bg-white/85 p-4 text-left transition-all duration-200 hover:-translate-y-0.5 hover:border-blue-400 hover:bg-white hover:shadow-[0_10px_28px_rgba(18,45,84,0.09)] active:scale-[0.99] gold-shadow"
                >
                  <div className="mb-2 flex items-center justify-between gap-2">
                    <span className={`rounded-full border px-2 py-0.5 text-[10px] font-semibold ${item.tagCls}`}>
                      {item.tag}
                    </span>
                    <span className="text-xs text-slate-300 transition-transform duration-200 group-hover:translate-x-1 group-hover:text-blue-600">
                      →
                    </span>
                  </div>
                  <div className="text-sm font-medium leading-6 text-slate-700 group-hover:text-[#0f2342]">
                    {item.question}
                  </div>
                </button>
              ))}
            </div>
          </div>
        </div>
        <ChatInput disabled={loading} onSend={send} />
      </div>
    );
  }

  return <ChatWindow messages={messages} loading={loading} citations={citations} onSend={send} onCitationClick={onCitationClick} />;
}
