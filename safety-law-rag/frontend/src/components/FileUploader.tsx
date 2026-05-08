import { useState } from 'react';
import { uploadDocument } from '../api/documents';

export default function FileUploader({ onUploaded }: { onUploaded: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [status, setStatus] = useState('');

  async function submit() {
    if (!file) return;
    setStatus('上传中...');
    try {
      await uploadDocument(file);
      setFile(null);
      setStatus('上传成功');
      onUploaded();
    } catch (e) {
      setStatus(e instanceof Error ? e.message : '上传失败');
    }
  }

  return (
    <div className="rounded-3xl border border-dashed border-[var(--color-gold)] bg-white/50 p-8 gold-shadow">
      <div className="mb-2 text-lg font-semibold">上传法规文件</div>
      <p className="mb-5 text-sm text-[var(--color-muted)]">支持 txt/md，PDF 暂未实现。</p>
      <div className="flex flex-wrap items-center gap-3">
        <input
          type="file"
          accept=".txt,.md"
          onChange={(e) => setFile(e.target.files?.[0] ?? null)}
          className="rounded-xl border border-[var(--color-border)] bg-[var(--color-bg-soft)] px-3 py-2 text-sm"
        />
        <button onClick={submit} disabled={!file} className="rounded-xl bg-[var(--color-gold)] px-5 py-2 text-sm font-semibold text-[#211805] disabled:opacity-50">
          上传
        </button>
      </div>
      {status && <div className="mt-3 text-sm text-[var(--color-muted)]">{status}</div>}
    </div>
  );
}
