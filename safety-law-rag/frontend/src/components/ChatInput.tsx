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
    <div className="border-t border-[var(--color-border)] bg-gradient-to-t from-[var(--color-bg)] via-[var(--color-bg)]/90 to-transparent px-6 py-4 md:px-8 md:py-5">
      <div className="mx-auto max-w-4xl rounded-3xl border border-slate-200/90 bg-white p-3 transition-all duration-200 focus-within:border-blue-400 focus-within:ring-4 focus-within:ring-blue-500/10 elevated-card">
        <div className="flex items-end gap-3">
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
            placeholder="询问安全法规问题，例如：2026 危险化学品安全法对目录管理有何规定？"
            className="max-h-36 min-h-12 flex-1 resize-none bg-transparent px-3 py-2.5 text-sm leading-6 text-[var(--color-ink)] outline-none placeholder:text-slate-400 disabled:opacity-60"
          />
          <button
            type="button"
            aria-label="发送问题"
            onClick={submit}
            disabled={disabled || !text.trim()}
            className="flex h-11 w-11 shrink-0 items-center justify-center rounded-2xl bg-gradient-to-br from-[#1d4ed8] to-[#122d54] text-white shadow-[0_4px_12px_rgba(29,78,216,0.28)] transition-all duration-150 hover:brightness-110 active:scale-95 disabled:cursor-not-allowed disabled:opacity-40 disabled:shadow-none"
          >
            {disabled ? (
              <svg className="h-4 w-4 animate-spin" viewBox="0 0 24 24" fill="none">
                <circle className="opacity-25" cx="12" cy="12" r="10" stroke="currentColor" strokeWidth="3" />
                <path className="opacity-90" fill="currentColor" d="M4 12a8 8 0 018-8v3a5 5 0 00-5 5H4z" />
              </svg>
            ) : (
              <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2.2">
                <path d="M5 12h14" strokeLinecap="round" />
                <path d="M13 6l6 6-6 6" strokeLinecap="round" strokeLinejoin="round" />
              </svg>
            )}
          </button>
        </div>
        <div className="mt-1 flex items-center justify-between px-3 pb-0.5 text-[11px] text-slate-400">
          <span>Shift + Enter 换行 · Enter 发送</span>
          <span>混合检索 · 仅现行有效法规 · 自动引文核验</span>
        </div>
      </div>
    </div>
  );
}
