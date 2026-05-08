import type { Citation } from '../types/chat';
import { displayTitle } from '../utils/title';

interface Props {
  citations: Citation[];
  collapsed: boolean;
  onToggle: () => void;
}

export default function SourcePanel({ citations, collapsed, onToggle }: Props) {
  if (collapsed) {
    return (
      <aside className="hidden w-12 shrink-0 border-l border-[var(--color-border)] bg-[var(--color-bg-soft)] px-2 py-5 lg:flex lg:items-start lg:justify-center">
        <button
          onClick={onToggle}
          title="展开引用来源"
          className="rounded-full border border-[var(--color-border)] bg-white/80 px-2 py-3 text-sm font-semibold text-[var(--color-gold-dark)] transition hover:border-[var(--color-gold)]"
        >
          ‹
        </button>
      </aside>
    );
  }

  return (
    <aside className="hidden w-[320px] shrink-0 border-l border-[var(--color-border)] bg-[var(--color-bg-soft)] p-5 lg:block">
      <div className="mb-4 flex items-center justify-between gap-3">
        <h2 className="text-base font-semibold text-[var(--color-ink)]">引用来源</h2>
        <button
          onClick={onToggle}
          title="折叠引用来源"
          className="rounded-full border border-[var(--color-border)] bg-white/80 px-3 py-1 text-sm font-semibold text-[var(--color-gold-dark)] transition hover:border-[var(--color-gold)]"
        >
          ›
        </button>
      </div>
      <div className="space-y-3 overflow-y-auto">
        {citations.map((c, i) => (
          <div key={`${c.chunk_id}-${i}`} className="rounded-2xl border border-[var(--color-border)] bg-white/70 p-4 gold-shadow">
            <div className="mb-2 text-sm font-semibold text-[var(--color-ink)]">{displayTitle(c.title)}</div>
            <div className="mb-3 text-xs text-[var(--color-muted)]">
              页码 {c.page} · 片段 {c.chunk_index}
              {c.score ? ` · ${(c.score * 100).toFixed(1)}%` : ''}
            </div>
            <p className="text-xs leading-5 text-[var(--color-muted)]">{c.content_preview}</p>
          </div>
        ))}
      </div>
    </aside>
  );
}
