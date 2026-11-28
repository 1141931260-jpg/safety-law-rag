import { useEffect, useRef } from 'react';
import type { ChatMessage, Citation } from '../types/chat';
import MessageList from './MessageList';
import ChatInput from './ChatInput';

export default function ChatWindow({
  messages,
  loading,
  citations,
  onSend,
  onCitationClick,
}: {
  messages: ChatMessage[];
  loading: boolean;
  citations: Citation[];
  onSend: (text: string) => void;
  onCitationClick: (citation: Citation) => void;
}) {
  const bottomRef = useRef<HTMLDivElement | null>(null);
  const lastContentLen = messages[messages.length - 1]?.content?.length ?? 0;

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: loading ? 'auto' : 'smooth', block: 'end' });
  }, [messages.length, lastContentLen, loading]);

  return (
    <div className="flex h-full flex-col">
      <div className="light-scrollbar flex-1 overflow-y-auto px-6 py-7 md:px-8 md:py-8">
        <div className="mx-auto max-w-4xl">
          <MessageList
            messages={messages}
            fallbackCitations={citations}
            loading={loading}
            onCitationClick={onCitationClick}
          />
          <div ref={bottomRef} className="h-2" />
        </div>
      </div>
      <ChatInput disabled={loading} onSend={onSend} />
    </div>
  );
}
