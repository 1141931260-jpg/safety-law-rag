import { useState } from 'react';

export default function ChatInput({ disabled, onSend }: { disabled: boolean; onSend: (text: string) => void }) {
  const [text, setText] = useState('');

  function submit() {
    const value = text.trim();
    if (!value || disabled) return;
    setText('');
    onSend(value);
  }

  return (
    <div className="border-t border-[var(--color-border)] bg-gradient-to-t from-[var(--color-bg)] to-transparent px-8 py-5">
      <div className="mx-auto max-w-4xl rounded-3xl border border-[var(--color-border)] bg-white/80 p-3 gold-shadow">
        <div className="flex gap-3">
          <textarea
            value={text}
            disabled={disabled}
            onChange={(e) => setText(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                submit();
              }
            }}
            placeholder="询问安全法规问题，例如：主要负责人有哪些职责..."
            className="max-h-36 min-h-12 flex-1 resize-none bg-transparent px-3 py-3 text-sm outline-none placeholder:text-[var(--color-muted)]"
          />
          <button
            onClick={submit}
            disabled={disabled || !text.trim()}
            className="h-12 w-12 shrink-0 rounded-full bg-[var(--color-gold)] text-lg font-bold text-[#211805] disabled:opacity-50"
          >
            →
          </button>
        </div>
        <div className="px-3 pb-1 text-xs text-[var(--color-muted)]">Shift + Enter 换行 · Enter 发送</div>
      </div>
    </div>
  );
}
