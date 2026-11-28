import { useEffect, useMemo, useRef, useState, type Ref } from 'react';
import type { DocumentDetail, LawStatus } from '../types/document';
import { displayDate } from '../utils/date';
import { displayTitle } from '../utils/title';

const statusText: Record<string, string> = {
  indexing: '入库中',
  failed: '入库失败',
};

function normalizeForMatch(text: string) {
  return text.replace(/\s+/g, '');
}

function highlightPlainText(text: string, highlightText?: string) {
  const highlight = highlightText?.trim();
  if (!highlight) return text;

  const directIndex = text.indexOf(highlight);
  if (directIndex >= 0) {
    return (
      <>
        {text.slice(0, directIndex)}
        <mark className="rounded bg-[#fff0b8] px-0.5 text-[var(--color-ink)]">{text.slice(directIndex, directIndex + highlight.length)}</mark>
        {text.slice(directIndex + highlight.length)}
      </>
    );
  }

  const compactText = normalizeForMatch(text);
  const compactHighlight = normalizeForMatch(highlight);
  if (!compactText || !compactHighlight) return text;

  const compactIndex = compactText.indexOf(compactHighlight.slice(0, Math.min(60, compactHighlight.length)));
  if (compactIndex < 0) return text;

  let compactCursor = 0;
  let start = -1;
  let end = text.length;
  const targetLength = Math.min(compactHighlight.length, compactText.length - compactIndex);
  for (let i = 0; i < text.length; i += 1) {
    if (/\s/.test(text[i])) continue;
    if (compactCursor === compactIndex) start = i;
    if (compactCursor === compactIndex + targetLength) {
      end = i;
      break;
    }
    compactCursor += 1;
  }

  if (start < 0) return text;
  return (
    <>
      {text.slice(0, start)}
      <mark className="rounded bg-[#fff0b8] px-0.5 text-[var(--color-ink)]">{text.slice(start, end)}</mark>
      {text.slice(end)}
    </>
  );
}

function InlineMarkdown({ text, highlightText }: { text: string; highlightText?: string }) {
  const parts = text.split(/(\*\*\*.*?\*\*\*|\*\*.*?\*\*|`.*?`)/g);
  return (
    <>
      {parts.map((part, index) => {
        if (part.startsWith('***') && part.endsWith('***')) {
          return <strong key={index}>{highlightPlainText(part.slice(3, -3).trim(), highlightText)}</strong>;
        }
        if (part.startsWith('**') && part.endsWith('**')) {
          return <strong key={index}>{highlightPlainText(part.slice(2, -2).trim(), highlightText)}</strong>;
        }
        if (part.startsWith('`') && part.endsWith('`')) {
          return (
            <code key={index} className="rounded bg-[#efe4cf] px-1.5 py-0.5 text-[0.92em] text-[var(--color-gold-dark)]">
              {part.slice(1, -1)}
            </code>
          );
        }
        return <span key={index}>{highlightPlainText(part, highlightText)}</span>;
      })}
    </>
  );
}

function cleanMarkdownNoise(line: string) {
  return line
    .replace(/^>\s*/, '')
    .replace(/\[!\[[^\]]*\]\([^)]+\)\]\([^)]+\)/g, '')
    .replace(/!\[[^\]]*\]\([^)]+\)\]?/g, '')
    .replace(/\[([^\]]+)\]\((?:https?:\/\/|javascript:)[^)]+\)/g, '$1')
    .replace(/(?:https?:\/\/|javascript:)[^\s)）]+/g, '')
    .replace(/\[\s*Image\s*\d+\s*\]/gi, '')
    .replace(/\(\s*\)/g, '')
    .replace(/\[\s*\]/g, '')
    .replace(/[ \t]{2,}/g, ' ')
    .trim();
}

function isMeaningfulLine(line: string) {
  const text = line.replace(/^[-*]\s+/, '').trim();
  if (text === '' || /^[()[\]{}【】（）·•。、，,;；:：|｜>\s]+$/.test(text)) return false;
  if (/^(来源|抓取方式|URL Source|Markdown Content|Title)\s*[:：]?/i.test(text)) return false;
  if (/^(首页|机构|新闻|时政要闻|应急要闻|工作动态|地方应急|救援力量|灾害事故信息|简|繁|EN|登录;?\)?|个人中心;?\)?|退出;?\)?)$/.test(text)) return false;
  if (/^.+_(安全生产监管|中国政府网|中华人民共和国应急管理部|应急管理部).*$/.test(text)) return false;
  return true;
}

function lineMatchesHighlight(line: string, highlightText?: string) {
  if (!highlightText?.trim()) return false;
  const lineText = normalizeForMatch(line);
  const highlight = normalizeForMatch(highlightText);
  if (!lineText || !highlight) return false;
  return highlight.includes(lineText.slice(0, Math.min(24, lineText.length))) || lineText.includes(highlight.slice(0, Math.min(60, highlight.length)));
}

function extractArticleNo(text?: string) {
  return text?.match(/第[一二三四五六七八九十百千万零〇\d]+条/)?.[0] ?? '';
}

function normalizeHeading(line: string) {
  return line.trim().replace(/^#{1,4}\s+/, '');
}

function isArticleLine(line: string) {
  return /^第[一二三四五六七八九十百千万零〇\d]+条/.test(normalizeHeading(line));
}

export function MarkdownBody({ content, highlightText }: { content: string; highlightText?: string }) {
  const firstHighlightRef = useRef<HTMLElement | null>(null);
  const cleaned = content.replace(/\r\n/g, '\n').split('\n').map(cleanMarkdownNoise);
  const lines = useMemo(() => cleaned.filter((line, index) => {
    if (isMeaningfulLine(line)) return true;
    return isMeaningfulLine(cleaned[index - 1] ?? '') && isMeaningfulLine(cleaned[index + 1] ?? '');
  }), [content]);
  const highlightedArticle = useMemo(() => extractArticleNo(highlightText), [highlightText]);
  const articleHighlightStart = useMemo(() => {
    if (!highlightedArticle) return -1;
    return lines.findIndex((line) => normalizeHeading(line).startsWith(highlightedArticle));
  }, [lines, highlightedArticle]);
  const articleHighlightEnd = useMemo(() => {
    if (articleHighlightStart < 0) return -1;
    const nextArticle = lines.findIndex((line, index) => index > articleHighlightStart && isArticleLine(line));
    return nextArticle > articleHighlightStart ? nextArticle - 1 : articleHighlightStart;
  }, [lines, articleHighlightStart]);
  const firstHighlightIndex = useMemo(() => {
    if (articleHighlightStart >= 0) return articleHighlightStart;
    return lines.findIndex((line) => lineMatchesHighlight(line, highlightText));
  }, [lines, highlightText, articleHighlightStart]);

  useEffect(() => {
    if (firstHighlightIndex < 0) return;
    window.setTimeout(() => {
      firstHighlightRef.current?.scrollIntoView({ block: 'center', behavior: 'smooth' });
    }, 80);
  }, [firstHighlightIndex, content, highlightText]);

  return (
    <div className="space-y-3 text-sm leading-8 text-[var(--color-ink)]">
      {lines.map((line, index) => {
        const trimmed = line.trim();
        const isArticleHighlightLine = articleHighlightStart >= 0 && index >= articleHighlightStart && index <= articleHighlightEnd;
        const isHighlightedLine = articleHighlightStart >= 0 ? isArticleHighlightLine : index === firstHighlightIndex;
        const itemRef = index === firstHighlightIndex ? firstHighlightRef : undefined;
        const highlightForLine = articleHighlightStart >= 0 ? undefined : isHighlightedLine ? highlightText : undefined;
        const highlightClass = isHighlightedLine ? 'border-l-4 border-[#d6ad42] bg-[#fffaf0] pl-3' : '';
        if (!trimmed) return <div key={index} className="h-2" />;

        const heading = trimmed.match(/^(#{1,4})\s+(.+)$/);
        if (heading) {
          const level = heading[1].length;
          const text = heading[2];
          const className =
            level === 1
              ? 'mt-2 border-b border-[var(--color-border)] pb-3 text-2xl font-semibold'
              : level === 2
                ? 'mt-6 text-xl font-semibold text-[var(--color-gold-dark)]'
                : 'mt-5 text-base font-semibold';
          return (
            <div key={index} ref={itemRef as Ref<HTMLDivElement>} className={`${className} ${isHighlightedLine ? `rounded-lg py-1.5 ${highlightClass}` : ''}`}>
              <InlineMarkdown text={text} highlightText={highlightForLine} />
            </div>
          );
        }

        if (/^第[一二三四五六七八九十百千万零〇\d]+章/.test(trimmed)) {
          return (
            <h2 key={index} ref={itemRef as Ref<HTMLHeadingElement>} className="mt-6 border-l-4 border-[var(--color-gold)] pl-3 text-xl font-semibold text-[var(--color-gold-dark)]">
              {trimmed}
            </h2>
          );
        }

        if (/^第[一二三四五六七八九十百千万零〇\d]+条/.test(trimmed)) {
          const match = trimmed.match(/^(第[一二三四五六七八九十百千万零〇\d]+条)(.*)$/);
          return (
            <p key={index} ref={itemRef as Ref<HTMLParagraphElement>} className={`rounded-xl px-4 py-3 ${isHighlightedLine ? highlightClass : 'bg-white/55'}`}>
              <strong className="mr-2 text-[var(--color-gold-dark)]">{match?.[1]}</strong>
              <InlineMarkdown text={(match?.[2] ?? '').trim()} highlightText={highlightForLine} />
            </p>
          );
        }

        if (/^[-*]\s+/.test(trimmed)) {
          return (
            <div key={index} ref={itemRef as Ref<HTMLDivElement>} className={`flex gap-2 rounded-lg ${isHighlightedLine ? `px-3 py-1.5 ${highlightClass}` : 'pl-2'}`}>
              <span className="text-[var(--color-gold-dark)]">•</span>
              <span>
                <InlineMarkdown text={trimmed.replace(/^[-*]\s+/, '')} highlightText={highlightForLine} />
              </span>
            </div>
          );
        }

        if (/^\d+[.)、]\s*/.test(trimmed)) {
          return (
            <p key={index} ref={itemRef as Ref<HTMLParagraphElement>} className={`rounded-lg ${isHighlightedLine ? `px-3 py-1.5 ${highlightClass}` : 'pl-4'}`}>
              <InlineMarkdown text={trimmed} highlightText={highlightForLine} />
            </p>
          );
        }

        return (
          <p key={index} ref={itemRef as Ref<HTMLParagraphElement>} className={`text-justify ${isHighlightedLine ? `rounded-lg px-3 py-1.5 ${highlightClass}` : ''}`}>
            <InlineMarkdown text={trimmed} highlightText={highlightForLine} />
          </p>
        );
      })}
    </div>
  );
}

export default function DocumentDetailPanel({
  document,
  loading,
  error,
  onSave,
  onSaveMetadata,
  onOpenGraph,
  onClose,
}: {
  document: DocumentDetail | null;
  loading: boolean;
  error: string;
  onSave: (content: string) => Promise<void>;
  onSaveMetadata?: (meta: { doc_code: string; effective_date: string; law_status: LawStatus }) => Promise<void>;
  onOpenGraph?: (documentId: string) => void;
  onClose?: () => void;
}) {
  const [editing, setEditing] = useState(false);
  const [draft, setDraft] = useState('');
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState('');
  const [docCode, setDocCode] = useState('');
  const [effectiveDate, setEffectiveDate] = useState('');
  const [lawStatus, setLawStatus] = useState<LawStatus>('active');
  const [savingMeta, setSavingMeta] = useState(false);
  const [metaSaved, setMetaSaved] = useState(false);

  useEffect(() => {
    setEditing(false);
    setDraft(document?.content ?? '');
    setDocCode(document?.doc_code ?? '');
    setEffectiveDate(document?.effective_date ?? '');
    setLawStatus(document?.law_status ?? 'active');
    setSaveError('');
    setMetaSaved(false);
  }, [document?.id, document?.content, document?.doc_code, document?.effective_date, document?.law_status]);

  if (loading) {
    return (
      <div className="flex min-h-[420px] self-start items-center justify-center rounded-2xl border border-[var(--color-border)] bg-white p-8 text-sm text-[var(--color-muted)] shadow-sm">
        正在加载文档内容...
      </div>
    );
  }

  if (error) {
    return (
      <div className="self-start rounded-2xl border border-red-200 bg-red-50 p-6 text-sm text-red-700 shadow-sm">
        {error}
      </div>
    );
  }

  if (!document) {
    return (
      <div className="flex min-h-[420px] self-start items-center justify-center rounded-2xl border border-dashed border-[var(--color-border)] bg-white/70 p-8 text-center text-sm text-[var(--color-muted)]">
        点击左侧文档，查看法规全文、编辑条款或修改效力状态。
      </div>
    );
  }

  async function save() {
    if (!document || saving) return;
    setSaving(true);
    setSaveError('');
    try {
      await onSave(draft);
      setEditing(false);
    } catch (error) {
      setSaveError(error instanceof Error ? error.message : '保存失败');
    } finally {
      setSaving(false);
    }
  }

  async function saveMeta() {
    if (!document || !onSaveMetadata || savingMeta) return;
    setSavingMeta(true);
    setSaveError('');
    setMetaSaved(false);
    try {
      await onSaveMetadata({ doc_code: docCode, effective_date: effectiveDate, law_status: lawStatus });
      setMetaSaved(true);
      window.setTimeout(() => setMetaSaved(false), 2000);
    } catch (error) {
      setSaveError(error instanceof Error ? error.message : '元数据保存失败');
    } finally {
      setSavingMeta(false);
    }
  }

  return (
    <article className="flex h-full flex-col overflow-hidden bg-white">
      <div className="shrink-0 border-b border-slate-100 px-6 py-4">
        <div className="flex items-start justify-between gap-4">
          <div className="min-w-0 flex-1">
            <h2 className="text-lg font-bold leading-snug text-[#0f2342]">{displayTitle(document.title)}</h2>
            <div className="mt-2 flex flex-wrap items-center gap-2 text-xs text-[var(--color-muted)]">
              <span
                className={`rounded-full border px-2 py-0.5 text-[11px] font-semibold ${
                  document.law_status === 'abolished'
                    ? 'border-red-200 bg-red-50 text-red-700'
                    : document.law_status === 'future'
                      ? 'border-blue-200 bg-blue-50 text-blue-700'
                      : 'border-emerald-200 bg-emerald-50 text-emerald-700'
                }`}
              >
                {document.law_status === 'abolished'
                  ? '已废止'
                  : document.law_status === 'future'
                    ? '尚未施行'
                    : '现行有效'}
              </span>
              {document.doc_code && (
                <span className="rounded-full bg-slate-100 px-2.5 py-0.5 font-mono text-[11px] font-medium text-[#122d54]">
                  {document.doc_code}
                </span>
              )}
              {document.effective_date && (
                <span className="rounded-full bg-slate-100 px-2.5 py-0.5 text-[11px]">
                  施行：{document.effective_date}
                </span>
              )}
              {(document.status === 'indexing' || document.status === 'failed') && (
                <span className="rounded-full bg-blue-50 px-2.5 py-0.5 font-medium text-blue-700">
                  {statusText[document.status] ?? document.status}
                </span>
              )}
              <span className="text-[11px] text-slate-400">入库：{displayDate(document.created_at)}</span>
            </div>
          </div>

          <div className="flex shrink-0 items-center gap-2">
            {onOpenGraph && !editing && (
              <button
                type="button"
                onClick={() => onOpenGraph(document.id)}
                className="rounded-lg border border-blue-200 bg-blue-50 px-3 py-1.5 text-xs font-semibold text-blue-700 transition hover:bg-blue-100 active:scale-[0.98]"
              >
                查看图谱
              </button>
            )}
            {editing ? (
              <>
                <button
                  type="button"
                  onClick={() => {
                    setEditing(false);
                    setDraft(document.content);
                    setSaveError('');
                  }}
                  disabled={saving}
                  className="rounded-lg border border-slate-300 px-3 py-1.5 text-xs font-semibold text-slate-600 disabled:opacity-50"
                >
                  取消
                </button>
                <button
                  type="button"
                  onClick={save}
                  disabled={saving || !draft.trim()}
                  className="rounded-lg bg-[#122d54] px-3.5 py-1.5 text-xs font-semibold text-white disabled:opacity-50"
                >
                  {saving ? '保存中...' : '保存并重索引'}
                </button>
              </>
            ) : (
              <button
                type="button"
                onClick={() => setEditing(true)}
                className="rounded-lg border border-slate-200 bg-white px-3 py-1.5 text-xs font-semibold text-slate-700 transition hover:border-[#122d54] hover:text-[#122d54]"
              >
                编辑文档
              </button>
            )}
            {onClose && (
              <button
                type="button"
                aria-label="关闭阅读抽屉"
                onClick={onClose}
                className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition hover:bg-slate-100 hover:text-slate-700"
              >
                ✕
              </button>
            )}
          </div>
        </div>

        {/* Metadata form only shown in edit mode so reading view stays completely pure */}
        {editing && onSaveMetadata && (
          <div className="mt-3.5 flex flex-wrap items-center gap-2 rounded-xl border border-slate-200 bg-slate-50/70 p-2.5 text-xs">
            <input
              value={docCode}
              onChange={(e) => setDocCode(e.target.value)}
              placeholder="标准/文号 (如 GB 30871-2022)"
              className="h-8 min-w-[170px] flex-1 rounded-lg border border-slate-200 bg-white px-2.5 text-xs outline-none focus:border-[#122d54]"
            />
            <input
              value={effectiveDate}
              onChange={(e) => setEffectiveDate(e.target.value)}
              placeholder="施行日期 (YYYY-MM-DD)"
              className="h-8 w-36 rounded-lg border border-slate-200 bg-white px-2.5 text-xs outline-none focus:border-[#122d54]"
            />
            <div className="relative flex items-center">
              <select
                value={lawStatus}
                onChange={(e) => setLawStatus(e.target.value as LawStatus)}
                className="h-8 appearance-none rounded-lg border border-slate-200 bg-white pl-2.5 pr-7 text-xs font-medium outline-none focus:border-[#122d54]"
              >
                <option value="active">现行有效</option>
                <option value="abolished">已废止</option>
                <option value="future">尚未施行</option>
                <option value="unknown">状态未知</option>
              </select>
              <span className="pointer-events-none absolute right-2 text-[10px] text-slate-500">▾</span>
            </div>
            <button
              type="button"
              disabled={savingMeta}
              onClick={saveMeta}
              className="h-8 rounded-lg bg-[#122d54] px-3 text-xs font-semibold text-white transition hover:bg-[#1b3f73] disabled:opacity-50"
            >
              {savingMeta ? '保存中...' : metaSaved ? '已保存 ✓' : '保存元数据'}
            </button>
          </div>
        )}
        {saveError && <div className="mt-2.5 text-xs text-red-600">{saveError}</div>}
      </div>

      <div className="light-scrollbar min-h-0 flex-1 overflow-y-auto px-6 py-5">
        {editing ? (
          <textarea
            value={draft}
            onChange={(event) => setDraft(event.target.value)}
            className="min-h-[65vh] w-full resize-none rounded-xl border border-slate-200 bg-slate-50/50 px-4 py-4 font-mono text-sm leading-7 outline-none focus:border-[#122d54]"
          />
        ) : (
          <MarkdownBody content={document.content} />
        )}
      </div>
    </article>
  );
}
