import { useState } from 'react';
import { uploadDocument } from '../api/documents';
import type { LawStatus } from '../types/document';

export default function FileUploader({ onUploaded }: { onUploaded: () => void }) {
  const [file, setFile] = useState<File | null>(null);
  const [docCode, setDocCode] = useState('');
  const [effectiveDate, setEffectiveDate] = useState('');
  const [lawStatus, setLawStatus] = useState<LawStatus>('active');
  const [status, setStatus] = useState('');
  const [uploading, setUploading] = useState(false);

  async function submit() {
    if (!file || uploading) return;
    setUploading(true);
    setStatus('上传并索引中...');
    try {
      await uploadDocument(file, {
        doc_code: docCode.trim() || undefined,
        effective_date: effectiveDate.trim() || undefined,
        law_status: lawStatus,
      });
      setFile(null);
      setDocCode('');
      setEffectiveDate('');
      setLawStatus('active');
      setStatus('上传并索引完成');
      onUploaded();
    } catch (e) {
      setStatus(e instanceof Error ? e.message : '上传失败');
    } finally {
      setUploading(false);
    }
  }

  return (
    <div className="rounded-2xl border border-dashed border-slate-300 bg-white p-6 shadow-sm">
      <div className="mb-1 text-base font-bold text-[#0f2342]">上传法规/国标文件</div>
      <p className="mb-4 text-xs text-[var(--color-muted)]">支持 txt/md/pdf（扫描版暂不支持），文号与施行日期留空将自动抽取。</p>
      <div className="space-y-3">
        <div className="grid grid-cols-1 gap-2 sm:grid-cols-3">
          <input
            value={docCode}
            onChange={(e) => setDocCode(e.target.value)}
            placeholder="标准号 (可选，如 GB 30871-2022)"
            className="h-9 rounded-lg border border-slate-200 bg-slate-50 px-3 text-xs outline-none focus:border-[#122d54] focus:bg-white"
          />
          <input
            value={effectiveDate}
            onChange={(e) => setEffectiveDate(e.target.value)}
            placeholder="施行日期 (可选，YYYY-MM-DD)"
            className="h-9 rounded-lg border border-slate-200 bg-slate-50 px-3 text-xs outline-none focus:border-[#122d54] focus:bg-white"
          />
          <div className="relative flex items-center">
            <select
              value={lawStatus}
              onChange={(e) => setLawStatus(e.target.value as LawStatus)}
              className="h-9 w-full appearance-none rounded-lg border border-slate-200 bg-slate-50 pl-3 pr-7 text-xs font-medium outline-none focus:border-[#122d54] focus:bg-white"
            >
              <option value="active">现行有效</option>
              <option value="abolished">已废止</option>
              <option value="future">尚未施行</option>
              <option value="unknown">状态未知</option>
            </select>
            <span className="pointer-events-none absolute right-2.5 text-[10px] text-slate-500">▾</span>
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-3">
          <input
            type="file"
            accept=".txt,.md,.pdf"
            onChange={(e) => setFile(e.target.files?.[0] ?? null)}
            className="flex-1 rounded-lg border border-slate-200 bg-slate-50 px-3 py-1.5 text-xs"
          />
          <button
            onClick={submit}
            disabled={!file || uploading}
            className="rounded-lg bg-[#122d54] px-5 py-2 text-xs font-semibold text-white transition hover:bg-[#1b3f73] disabled:opacity-50"
          >
            {uploading ? '处理中...' : '上传入库'}
          </button>
        </div>
      </div>
      {status && <div className="mt-3 text-xs text-[var(--color-muted)]">{status}</div>}
    </div>
  );
}
