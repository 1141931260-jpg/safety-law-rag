import { useState } from 'react';
import type { ChatMessage, Citation } from '../types/chat';

const citationOnlyPattern = /^\[\s*(?:来源)?\s*\d+\s*\]$/;

function mergeFloatingCitationLines(content: string) {
  const merged: string[] = [];
  for (const line of content.split('\n')) {
    const trimmed = line.trim();
    if (citationOnlyPattern.test(trimmed) && merged.length > 0) {
      const lastTextIndex = (() => {
        for (let i = merged.length - 1; i >= 0; i -= 1) {
          if (merged[i].trim()) return i;
        }
        return -1;
      })();
      if (lastTextIndex >= 0) {
        merged[lastTextIndex] = `${merged[lastTextIndex].trimEnd()} ${trimmed}`;
        continue;
      }
    }
    merged.push(line);
  }
  return merged;
}

function InlineMarkdown({
  text,
  citations,
  onCitationClick,
}: {
  text: string;
  citations: Citation[];
  onCitationClick: (citation: Citation) => void;
}) {
  const parts = text.split(/(\[\s*(?:来源)?\s*\d+\s*\]|[（(]来源\s*\d+(?:[，,、]\s*片段(?:编号)?\s*\d+)?(?:[，,、][^）)]*)?[）)]|\*\*\*.*?\*\*\*|\*\*.*?\*\*)/g);
  return (
    <>
      {parts.map((part, index) => {
        const citationMatch = part.match(/^\[\s*(?:来源)?\s*(\d+)\s*\]$/) ?? part.match(/^[（(]来源\s*(\d+)/);
        if (citationMatch) {
          const citationIndex = Number(citationMatch[1]) - 1;
          const citation = citations[citationIndex];
          if (!citation) {
            return (
              <span
                key={index}
                title="未核验引用：该编号不在本次召回来源中"
                className="ml-1 inline-flex items-center rounded-full border border-amber-300 bg-amber-50 px-1.5 py-0.5 text-[10px] font-medium text-amber-800"
              >
                {part} · 待核验
              </span>
            );
          }
          return (
            <button
              key={index}
              type="button"
              onClick={() => onCitationClick(citation)}
              className="mx-0.5 inline-flex h-[18px] min-w-[18px] -translate-y-[0.2em] items-center justify-center rounded-full border border-blue-200 bg-blue-50 px-1 text-[10px] font-bold leading-none text-blue-700 transition-all duration-150 hover:scale-105 hover:border-blue-600 hover:bg-blue-600 hover:text-white active:scale-95"
              title={`查看来源：${citation.breadcrumb || citation.title}`}
            >
              {citationIndex + 1}
            </button>
          );
        }
        if (part.startsWith('***') && part.endsWith('***')) {
          return <strong key={index} className="font-semibold text-[#0f2342]">{part.slice(3, -3).trim()}</strong>;
        }
        if (part.startsWith('**') && part.endsWith('**')) {
          return <strong key={index} className="font-semibold text-[#0f2342]">{part.slice(2, -2).trim()}</strong>;
        }
        return <span key={index}>{part}</span>;
      })}
    </>
  );
}

function MarkdownMessage({
  content,
  citations,
  onCitationClick,
  isStreaming,
}: {
  content: string;
  citations: Citation[];
  onCitationClick: (citation: Citation) => void;
  isStreaming?: boolean;
}) {
  const lines = mergeFloatingCitationLines(content);

  return (
    <div className="space-y-2">
      {lines.map((line, index) => {
        const trimmed = line.trim();
        const isLastLine = index === lines.length - 1;
        if (!trimmed) {
          return <div key={index} className="h-1.5" />;
        }
        const heading = trimmed.match(/^(#{1,4})\s+(.+)$/);
        if (heading) {
          const level = heading[1].length;
          const className =
            level === 1
              ? 'text-lg font-bold text-[#0f2342]'
              : level === 2
                ? 'text-base font-bold text-[#122d54]'
                : 'text-sm font-bold text-[#122d54]';
          return (
            <div key={index} className={className}>
              <InlineMarkdown text={heading[2]} citations={citations} onCitationClick={onCitationClick} />
              {isStreaming && isLastLine && (
                <span className="animate-caret ml-0.5 inline-block h-4 w-1.5 translate-y-0.5 rounded-sm bg-blue-600" />
              )}
            </div>
          );
        }
        if (/^[-*]\s+/.test(trimmed)) {
          return (
            <div key={index} className="flex gap-2">
              <span className="mt-0.5 text-blue-600">•</span>
              <span>
                <InlineMarkdown text={trimmed.replace(/^[-*]\s+/, '')} citations={citations} onCitationClick={onCitationClick} />
                {isStreaming && isLastLine && (
                  <span className="animate-caret ml-0.5 inline-block h-4 w-1.5 translate-y-0.5 rounded-sm bg-blue-600" />
                )}
              </span>
            </div>
          );
        }
        return (
          <p key={index}>
            <InlineMarkdown text={trimmed} citations={citations} onCitationClick={onCitationClick} />
            {isStreaming && isLastLine && (
              <span className="animate-caret ml-0.5 inline-block h-4 w-1.5 translate-y-0.5 rounded-sm bg-blue-600" />
            )}
          </p>
        );
      })}
    </div>
  );
}

export default function MessageList({
  messages,
  fallbackCitations,
  loading,
  onCitationClick,
}: {
  messages: ChatMessage[];
  fallbackCitations: Citation[];
  loading?: boolean;
  onCitationClick: (citation: Citation) => void;
}) {
  const [copiedId, setCopiedId] = useState('');

  if (messages.length === 0) return null;
  const lastAssistantId = [...messages].reverse().find((message) => message.role === 'assistant')?.id ?? '';

  function copyAnswer(message: ChatMessage) {
    if (!message.content) return;
    navigator.clipboard?.writeText(message.content).catch(() => {});
    setCopiedId(message.id);
    window.setTimeout(() => setCopiedId(''), 1800);
  }

  return (
    <div className="space-y-5">
      {messages.map((m) => {
        const messageCitations = m.citations?.length ? m.citations : m.id === lastAssistantId ? fallbackCitations : [];
        const isLiveAssistant = Boolean(loading && m.role === 'assistant' && m.id === lastAssistantId);
        const isThinking = isLiveAssistant && !m.content.trim();
        const hasUnverified =
          Boolean(m.verification) &&
          !m.analysis?.rejected &&
          ((m.verification?.unverified_refs?.length ?? 0) > 0 || (m.verification?.unverified_clauses?.length ?? 0) > 0);

        return (
          <div key={m.id} className={`animate-fade-up flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
            <div
              className={`max-w-[82%] whitespace-pre-wrap rounded-3xl px-5 py-4 text-sm leading-7 gold-shadow ${
                m.role === 'user'
                  ? 'bg-gradient-to-br from-[#163868] to-[#0f2342] text-white'
                  : 'border border-slate-200/90 bg-white text-[var(--color-ink)]'
              }`}
            >
              {m.role === 'assistant' ? (
                isThinking ? (
                  <div className="flex items-center gap-3 py-1 text-xs font-medium text-slate-500">
                    <div className="flex items-center gap-1">
                      <span className="animate-dot-1 h-2 w-2 rounded-full bg-blue-600" />
                      <span className="animate-dot-2 h-2 w-2 rounded-full bg-blue-500" />
                      <span className="animate-dot-3 h-2 w-2 rounded-full bg-blue-400" />
                    </div>
                    <span>正在混合检索法规条款并核验依据…</span>
                  </div>
                ) : (
                  <div>
                    {m.analysis?.rejected && (
                      <div className="mb-3 flex items-start gap-2 rounded-2xl border border-amber-300 bg-amber-50 px-3.5 py-2.5 text-xs text-amber-900">
                        <span className="mt-0.5 inline-block h-2 w-2 shrink-0 rounded-full bg-amber-500" />
                        <div>
                          <span className="font-semibold">低分拒答保护已触发</span>
                          <span className="ml-2 text-amber-800">
                            现行法规库中未检索到足够高相关度的依据，已拦截大模型生成以防编造条款。
                          </span>
                        </div>
                      </div>
                    )}

                    <MarkdownMessage
                      content={m.content}
                      citations={messageCitations}
                      onCitationClick={onCitationClick}
                      isStreaming={isLiveAssistant}
                    />

                    {hasUnverified && m.verification && (
                      <div className="mt-3 rounded-2xl border border-amber-200 bg-amber-50/80 px-3 py-2 text-xs text-amber-900">
                        <span className="font-semibold">引文核验提示：</span>
                        {m.verification.unverified_refs.length > 0 && (
                          <span>检测到越界引用编号 [{m.verification.unverified_refs.join(', ')}]；</span>
                        )}
                        {m.verification.unverified_clauses.length > 0 && (
                          <span>以下条款号未在召回原文中出现：{m.verification.unverified_clauses.join('、')}</span>
                        )}
                      </div>
                    )}

                    {!isLiveAssistant && m.content.trim() && (
                      <div className="mt-3.5 flex items-center justify-between gap-2 border-t border-slate-100 pt-2.5 text-[11px] text-slate-400">
                        <div className="flex items-center gap-2">
                          {m.verification?.verified && !m.analysis?.rejected && (
                            <span className="inline-flex items-center gap-1 rounded-full border border-emerald-200 bg-emerald-50 px-2 py-0.5 font-medium text-emerald-700">
                              ✓ 引文已核验
                            </span>
                          )}
                          {messageCitations.length > 0 && !m.analysis?.rejected && (
                            <span>引用 {messageCitations.length} 条法规依据</span>
                          )}
                        </div>
                        <button
                          type="button"
                          onClick={() => copyAnswer(m)}
                          className="rounded-lg border border-slate-200 bg-slate-50/70 px-2.5 py-1 font-medium text-slate-600 transition hover:border-blue-300 hover:bg-blue-50 hover:text-blue-700 active:scale-95"
                        >
                          {copiedId === m.id ? '已复制 ✓' : '复制回答'}
                        </button>
                      </div>
                    )}
                  </div>
                )
              ) : (
                m.content
              )}
            </div>
          </div>
        );
      })}
    </div>
  );
}
