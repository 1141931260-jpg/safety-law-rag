import type { ChatMessage } from '../types/chat';

function InlineMarkdown({ text }: { text: string }) {
  const parts = text.split(/(\*\*\*.*?\*\*\*|\*\*.*?\*\*)/g);
  return (
    <>
      {parts.map((part, index) => {
        if (part.startsWith('***') && part.endsWith('***')) {
          return <strong key={index}>{part.slice(3, -3).trim()}</strong>;
        }
        if (part.startsWith('**') && part.endsWith('**')) {
          return <strong key={index}>{part.slice(2, -2).trim()}</strong>;
        }
        return <span key={index}>{part}</span>;
      })}
    </>
  );
}

function MarkdownMessage({ content }: { content: string }) {
  const lines = content.split('\n');

  return (
    <div className="space-y-2">
      {lines.map((line, index) => {
        const trimmed = line.trim();
        if (!trimmed) {
          return <div key={index} className="h-2" />;
        }
        if (/^\*\s+/.test(trimmed)) {
          return (
            <div key={index} className="flex gap-2">
              <span className="text-[var(--color-gold-dark)]">•</span>
              <span>
                <InlineMarkdown text={trimmed.replace(/^\*\s+/, '')} />
              </span>
            </div>
          );
        }
        return (
          <p key={index}>
            <InlineMarkdown text={trimmed} />
          </p>
        );
      })}
    </div>
  );
}

export default function MessageList({ messages }: { messages: ChatMessage[] }) {
  if (messages.length === 0) return null;
  return (
    <div className="space-y-5">
      {messages.map((m) => (
        <div key={m.id} className={`flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
          <div className={`max-w-[78%] whitespace-pre-wrap rounded-3xl px-5 py-4 text-sm leading-7 gold-shadow ${
            m.role === 'user'
              ? 'bg-[#ead59a] text-[#2b2108]'
              : 'border border-[var(--color-border)] bg-white/75 text-[var(--color-ink)]'
          }`}>
            {m.role === 'assistant' ? <MarkdownMessage content={m.content} /> : m.content}
          </div>
        </div>
      ))}
    </div>
  );
}
