import { useEffect, useMemo, useRef } from 'react';
import type { AnchoredBlock, AuditFinding } from '../types/audit';

interface Props {
  blocks: AnchoredBlock[];
  findings: AuditFinding[];
  activeAnchor: string;
  onSelectAnchor?: (anchor: string) => void;
}

export default function SopDocumentViewer({ blocks, findings, activeAnchor, onSelectAnchor }: Props) {
  const rowRefs = useRef<Record<string, HTMLDivElement | null>>({});

  const anchorSeverity = useMemo(() => {
    const map = new Map<string, 'gap' | 'partial' | 'compliant'>();
    for (const f of findings) {
      if (!f.sop_anchor) continue;
      const key = f.sop_anchor.toUpperCase();
      const prev = map.get(key);
      if (f.verdict === 'gap') {
        map.set(key, 'gap');
      } else if ((f.verdict === 'partial' || f.verdict === 'needs_review') && prev !== 'gap') {
        map.set(key, 'partial');
      } else if (f.verdict === 'compliant' && !prev) {
        map.set(key, 'compliant');
      }
    }
    return map;
  }, [findings]);

  useEffect(() => {
    if (!activeAnchor) return;
    const key = activeAnchor.toUpperCase();
    const el = rowRefs.current[key];
    if (el) {
      el.scrollIntoView({ behavior: 'smooth', block: 'center' });
    }
  }, [activeAnchor]);

  return (
    <section className="flex min-h-0 flex-1 flex-col overflow-hidden rounded-2xl border border-[var(--color-border)] bg-white shadow-[0_2px_12px_rgba(15,35,66,0.04)]">
      <div className="flex shrink-0 items-center justify-between border-b border-slate-100 px-6 py-4">
        <div className="flex items-center gap-2.5">
          <h2 className="text-base font-bold text-[#0f2342]">SOP 原文视图</h2>
          <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-xs font-medium text-slate-600">
            共 {blocks.length} 个锚点段落
          </span>
        </div>
        {activeAnchor && (
          <span className="rounded-full bg-orange-50 px-2.5 py-1 text-xs font-semibold text-orange-700">
            当前定位 [{activeAnchor}]
          </span>
        )}
      </div>

      <div className="light-scrollbar min-h-0 flex-1 overflow-y-auto px-5 py-4">
        {blocks.length === 0 ? (
          <div className="flex h-full items-center justify-center text-sm text-slate-400">
            上传 SOP 文件后，这里将展示带 [P0001] 编号的原文段落与表格。
          </div>
        ) : (
          <div className="space-y-1.5">
            {blocks.map((block) => {
              const key = block.anchor.toUpperCase();
              const isActive = activeAnchor.toUpperCase() === key;
              const marker = anchorSeverity.get(key);
              const isHeading = block.kind === 'heading';
              const isTable = block.kind === 'table_row';

              return (
                <div
                  key={block.anchor}
                  ref={(el) => {
                    rowRefs.current[key] = el;
                  }}
                  onClick={() => onSelectAnchor?.(block.anchor)}
                  className={`group flex cursor-pointer items-start gap-4 rounded-xl px-3.5 py-2.5 transition ${
                    isActive
                      ? 'border-l-4 border-[#ea580c] bg-[#fff1e6] shadow-[0_2px_10px_rgba(234,88,12,0.12)]'
                      : isTable
                        ? 'border border-slate-100 bg-slate-50/70 hover:bg-slate-100/70'
                        : 'border-l-4 border-transparent hover:bg-slate-50'
                  }`}
                >
                  <div className="flex w-16 shrink-0 items-center justify-end gap-1.5 pt-0.5 font-mono text-xs text-slate-400">
                    {marker && (
                      <span
                        className={`h-1.5 w-1.5 rounded-full ${
                          marker === 'gap'
                            ? 'bg-red-500'
                            : marker === 'partial'
                              ? 'bg-amber-500'
                              : 'bg-emerald-500'
                        }`}
                      />
                    )}
                    <span className={isActive ? 'font-bold text-[#c2410c]' : 'group-hover:text-slate-600'}>
                      [{block.anchor}]
                    </span>
                  </div>
                  <div className="min-w-0 flex-1">
                    {isTable ? (
                      <div className="flex flex-wrap gap-2 text-xs leading-6 text-slate-700">
                        {block.text.split(' | ').map((cell, idx) => (
                          <span
                            key={idx}
                            className="rounded-md border border-slate-200/80 bg-white px-2 py-0.5 text-slate-700"
                          >
                            {cell}
                          </span>
                        ))}
                      </div>
                    ) : (
                      <p
                        className={`whitespace-pre-wrap break-words leading-7 ${
                          isHeading
                            ? 'text-[15px] font-semibold text-[#0f2342]'
                            : isActive
                              ? 'text-sm font-medium text-[#1f2937]'
                              : 'text-sm text-slate-700'
                        }`}
                      >
                        {block.text}
                      </p>
                    )}
                  </div>
                </div>
              );
            })}
          </div>
        )}
      </div>
    </section>
  );
}
