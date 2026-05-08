import { ingestDocument } from '../api/documents';
import type { DocumentItem } from '../types/document';
import { displayTitle } from '../utils/title';

const badge: Record<string, string> = {
  uploaded: 'bg-gray-100 text-gray-700',
  indexing: 'bg-blue-100 text-blue-700',
  indexed: 'bg-green-100 text-green-700',
  failed: 'bg-red-100 text-red-700',
};

const statusText: Record<string, string> = {
  uploaded: '待索引',
  indexing: '索引中',
  indexed: '已索引',
  failed: '失败',
};

export default function DocumentList({ documents, onChanged }: { documents: DocumentItem[]; onChanged: () => void }) {
  async function ingest(id: string) {
    await ingestDocument(id);
    onChanged();
  }

  return (
    <div className="rounded-3xl border border-[var(--color-border)] bg-white/55 p-5 gold-shadow">
      <div className="mb-4 text-lg font-semibold">文档列表</div>
      <div className="space-y-3">
        {documents.length === 0 && <div className="text-sm text-[var(--color-muted)]">暂无文档</div>}
        {documents.map((doc) => (
          <div key={doc.id} className="flex items-center justify-between gap-4 rounded-2xl border border-[var(--color-border)] bg-[var(--color-bg-soft)] p-4">
            <div>
              <div className="font-medium">{displayTitle(doc.title)}</div>
              <div className="mt-1 text-xs text-[var(--color-muted)]">{doc.file_type} · {doc.created_at}</div>
            </div>
            <div className="flex items-center gap-3">
              <span className={`rounded-full px-3 py-1 text-xs ${badge[doc.status] ?? badge.uploaded}`}>{statusText[doc.status] ?? doc.status}</span>
              <button
                onClick={() => ingest(doc.id)}
                disabled={doc.status === 'indexing'}
                className="rounded-xl border border-[var(--color-gold)] px-4 py-2 text-sm font-semibold text-[var(--color-gold-dark)] disabled:opacity-50"
              >
                入库/索引
              </button>
            </div>
          </div>
        ))}
      </div>
    </div>
  );
}
