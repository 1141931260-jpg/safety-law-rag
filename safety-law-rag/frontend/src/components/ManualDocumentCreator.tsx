import { useState } from 'react';
import { createManualDocument } from '../api/documents';
import type { DocumentItem } from '../types/document';

export default function ManualDocumentCreator({
  onCreated,
}: {
  onCreated: (document: DocumentItem) => void;
}) {
  const [open, setOpen] = useState(false);
  const [title, setTitle] = useState('');
  const [content, setContent] = useState('');
  const [status, setStatus] = useState('');
  const [creating, setCreating] = useState(false);

  async function submit() {
    if (!title.trim() || !content.trim() || creating) return;
    setCreating(true);
    setStatus('正在创建...');
    try {
      const doc = await createManualDocument(title.trim(), content);
      setTitle('');
      setContent('');
      setStatus('创建成功');
      setOpen(false);
      onCreated(doc);
    } catch (error) {
      setStatus(error instanceof Error ? error.message : '创建失败');
    } finally {
      setCreating(false);
    }
  }

  return (
    <div className="rounded-3xl border border-[var(--color-border)] bg-white/55 p-6 gold-shadow">
      <div className="flex items-center justify-between gap-4">
        <div>
          <div className="text-lg font-semibold">新建知识库文档</div>
          <p className="mt-1 text-sm text-[var(--color-muted)]">复制粘贴法规、制度或网页正文，系统会自动整理成 Markdown 格式。</p>
        </div>
        <button
          type="button"
          onClick={() => setOpen((value) => !value)}
          className="shrink-0 rounded-xl border border-[var(--color-gold)] px-4 py-2 text-sm font-semibold text-[var(--color-gold-dark)]"
        >
          {open ? '收起' : '新建'}
        </button>
      </div>

      {open && (
        <div className="mt-5 space-y-4">
          <input
            value={title}
            onChange={(event) => setTitle(event.target.value)}
            placeholder="文档标题，例如：安全生产许可证条例"
            className="w-full rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-soft)] px-4 py-3 text-sm outline-none focus:border-[var(--color-gold)]"
          />
          <textarea
            value={content}
            onChange={(event) => setContent(event.target.value)}
            placeholder="把内容粘贴到这里，支持普通文本和 Markdown。"
            className="min-h-56 w-full resize-y rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-soft)] px-4 py-3 text-sm leading-7 outline-none focus:border-[var(--color-gold)]"
          />
          <div className="flex flex-wrap items-center gap-3">
            <button
              type="button"
              onClick={submit}
              disabled={creating || !title.trim() || !content.trim()}
              className="rounded-xl bg-[var(--color-gold)] px-5 py-2 text-sm font-semibold text-[#211805] disabled:opacity-50"
            >
              {creating ? '创建中...' : '自动排版并创建'}
            </button>
            {status && <span className="text-sm text-[var(--color-muted)]">{status}</span>}
          </div>
        </div>
      )}
    </div>
  );
}
