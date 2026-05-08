import type { ChatMessage } from '../types/chat';
import MessageList from './MessageList';
import ChatInput from './ChatInput';

export default function ChatWindow({ messages, loading, onSend }: { messages: ChatMessage[]; loading: boolean; onSend: (text: string) => void }) {
  return (
    <div className="flex h-full flex-col">
      <div className="flex-1 overflow-y-auto px-8 py-8">
        <div className="mx-auto max-w-4xl">
          <MessageList messages={messages} />
        </div>
      </div>
      <ChatInput disabled={loading} onSend={onSend} />
    </div>
  );
}
