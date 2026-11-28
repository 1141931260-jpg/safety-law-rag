import { useEffect, useRef, useState } from 'react';
import { createManualDocument, uploadDocument } from '../api/documents';
import type { DocumentItem, LawStatus } from '../types/document';

interface Props {
  open: boolean;
  onClose: () => void;
  onUploaded: () => void;
  onCreated: (doc: DocumentItem) => void;
}

type ModalTab = 'upload' | 'manual';

export default function ImportDocumentModal({ open, onClose, onUploaded, onCreated }: Props) {
  const [tab, setTab] = useState<ModalTab>('upload');
  const [files, setFiles] = useState<File[]>([]);
  const [dragging, setDragging] = useState(false);
  const [docCode, setDocCode] = useState('');
  const [effectiveDate, setEffectiveDate] = useState('');
  const [lawStatus, setLawStatus] = useState<LawStatus>('active');
  const [uploadStatus, setUploadStatus] = useState('');
  const [uploading, setUploading] = useState(false);

  const [manualTitle, setManualTitle] = useState('');
  const [manualContent, setManualContent] = useState('');
  const [manualStatus, setManualStatus] = useState('');
  const [creating, setCreating] = useState(false);

  const fileInputRef = useRef<HTMLInputElement | null>(null);

  useEffect(() => {
    if (!open) return;
    function onKey(e: KeyboardEvent) {
      if (e.key === 'Escape' && !uploading && !creating) onClose();
    }
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [open, uploading, creating, onClose]);

  if (!open) return null;

  async function handleUpload() {
    if (files.length === 0 || uploading) return;
    setUploading(true);
    let okCount = 0;
    try {
      for (let i = 0; i < files.length; i += 1) {
        const file = files[i];
        setUploadStatus(`正在上传并向量化 (${i + 1}/${files.length})：${file.name} ...`);
        await uploadDocument(file, {
          doc_code: files.length === 1 ? docCode.trim() || undefined : undefined,
          effective_date: files.length === 1 ? effectiveDate.trim() || undefined : undefined,
          law_status: lawStatus,
        });
        okCount += 1;
      }
      setFiles([]);
      setDocCode('');
      setEffectiveDate('');
      setLawStatus('active');
      setUploadStatus(`已完成 ${okCount} 份法规入库与向量索引`);
      onUploaded();
      window.setTimeout(() => {
        setUploadStatus('');
        onClose();
      }, 650);
    } catch (err) {
      setUploadStatus(err instanceof Error ? err.message : '上传失败');
    } finally {
      setUploading(false);
      if (fileInputRef.current) fileInputRef.current.value = '';
    }
  }

  async function handleCreateManual() {
    if (!manualTitle.trim() || !manualContent.trim() || creating) return;
    setCreating(true);
    setManualStatus('正在自动排版并写入向量索引...');
    try {
      const doc = await createManualDocument(manualTitle.trim(), manualContent);
      setManualTitle('');
      setManualContent('');
      setManualStatus('');
      onCreated(doc);
      onClose();
    } catch (err) {
      setManualStatus(err instanceof Error ? err.message : '创建失败');
    } finally {
      setCreating(false);
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-slate-900/45 p-4 backdrop-blur-[2px]"
      onClick={() => {
        if (!uploading && !creating) onClose();
      }}
    >
      <div
        className="animate-fade-up w-full max-w-2xl overflow-hidden rounded-3xl border border-slate-200 bg-white shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-slate-100 px-6 py-4">
          <div className="flex items-center gap-3">
            <h2 className="text-base font-bold text-[#0f2342]">导入法规至知识库</h2>
            <div className="flex rounded-xl bg-slate-100 p-0.5 text-xs font-semibold">
              <button
                type="button"
                onClick={() => setTab('upload')}
                className={`rounded-lg px-3 py-1 transition ${
                  tab === 'upload' ? 'bg-white text-[#0f2342] shadow-sm' : 'text-slate-500 hover:text-slate-700'
                }`}
              >
                上传文件
              </button>
              <button
                type="button"
                onClick={() => setTab('manual')}
                className={`rounded-lg px-3 py-1 transition ${
                  tab === 'manual' ? 'bg-white text-[#0f2342] shadow-sm' : 'text-slate-500 hover:text-slate-700'
                }`}
              >
                新建 / 粘贴文本
              </button>
            </div>
          </div>
          <button
            type="button"
            disabled={uploading || creating}
            onClick={onClose}
            className="flex h-8 w-8 items-center justify-center rounded-lg text-slate-400 transition hover:bg-slate-100 hover:text-slate-700 disabled:opacity-40"
          >
            ✕
          </button>
        </div>

        <div className="p-6">
          {tab === 'upload' ? (
            <div className="space-y-4">
              <input
                ref={fileInputRef}
                type="file"
                multiple
                accept=".txt,.md,.pdf"
                className="hidden"
                onChange={(e) => setFiles(Array.from(e.target.files ?? []))}
              />
              <div
                onDragOver={(e) => {
                  e.preventDefault();
                  setDragging(true);
                }}
                onDragLeave={(e) => {
                  e.preventDefault();
                  setDragging(false);
                }}
                onDrop={(e) => {
                  e.preventDefault();
                  setDragging(false);
                  const dropped = Array.from(e.dataTransfer.files ?? []).filter((f) =>
                    /\.(txt|md|pdf)$/i.test(f.name),
                  );
                  if (dropped.length > 0) setFiles(dropped);
                }}
                onClick={() => fileInputRef.current?.click()}
                className={`cursor-pointer rounded-2xl border-2 border-dashed px-6 py-8 text-center transition-all ${
                  dragging
                    ? 'border-blue-500 bg-blue-50/70'
                    : 'border-slate-300 bg-slate-50/60 hover:border-blue-400 hover:bg-blue-50/30'
                }`}
              >
                <div className="mx-auto mb-2.5 flex h-11 w-11 items-center justify-center rounded-2xl bg-white text-[#122d54] shadow-sm">
                  <svg viewBox="0 0 24 24" className="h-5 w-5" fill="none" stroke="currentColor" strokeWidth="2">
                    <path d="M12 16V4m0 0l-4 4m4-4l4 4" strokeLinecap="round" strokeLinejoin="round" />
                    <path d="M4 16v2a2 2 0 002 2h12a2 2 0 002-2v-2" strokeLinecap="round" />
                  </svg>
                </div>
                <div className="text-sm font-semibold text-[#0f2342]">
                  {files.length > 0
                    ? `已选择 ${files.length} 个文件：${files.map((f) => f.name).join('、')}`
                    : '拖拽法规文件到此处，或点击选择（支持多选）'}
                </div>
                <div className="mt-1 text-xs text-slate-400">
                  支持 .md / .txt / .pdf（非扫描版），自动按「章/条」切分并提取文号与施行日期
                </div>
              </div>

              <div className="grid grid-cols-1 gap-2.5 sm:grid-cols-3">
                <input
                  value={docCode}
                  onChange={(e) => setDocCode(e.target.value)}
                  disabled={files.length > 1}
                  placeholder="标准/文号 (留空自动抽取)"
                  className="h-9 rounded-xl border border-slate-200 bg-slate-50 px-3 text-xs outline-none focus:border-blue-400 focus:bg-white disabled:opacity-50"
                />
                <input
                  value={effectiveDate}
                  onChange={(e) => setEffectiveDate(e.target.value)}
                  disabled={files.length > 1}
                  placeholder="施行日期 (YYYY-MM-DD)"
                  className="h-9 rounded-xl border border-slate-200 bg-slate-50 px-3 text-xs outline-none focus:border-blue-400 focus:bg-white disabled:opacity-50"
                />
                <div className="relative flex items-center">
                  <select
                    value={lawStatus}
                    onChange={(e) => setLawStatus(e.target.value as LawStatus)}
                    className="h-9 w-full appearance-none rounded-xl border border-slate-200 bg-slate-50 pl-3 pr-7 text-xs font-medium outline-none focus:border-blue-400 focus:bg-white"
                  >
                    <option value="active">现行有效</option>
                    <option value="abolished">已废止</option>
                    <option value="future">尚未施行</option>
                    <option value="unknown">状态未知</option>
                  </select>
                  <span className="pointer-events-none absolute right-2.5 text-[10px] text-slate-500">▾</span>
                </div>
              </div>

              <div className="flex items-center justify-between gap-3 pt-2">
                <div className="text-xs text-slate-500">{uploadStatus}</div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={uploading}
                    onClick={onClose}
                    className="h-9 rounded-xl border border-slate-200 px-4 text-xs font-semibold text-slate-600 transition hover:bg-slate-50 disabled:opacity-40"
                  >
                    取消
                  </button>
                  <button
                    type="button"
                    disabled={files.length === 0 || uploading}
                    onClick={handleUpload}
                    className="h-9 rounded-xl bg-gradient-to-r from-[#122d54] to-[#1d4ed8] px-5 text-xs font-semibold text-white shadow-sm transition hover:brightness-110 active:scale-[0.98] disabled:opacity-40"
                  >
                    {uploading ? '正在入库索引...' : `开始入库${files.length > 1 ? ` (${files.length})` : ''}`}
                  </button>
                </div>
              </div>
            </div>
          ) : (
            <div className="space-y-3.5">
              <input
                value={manualTitle}
                onChange={(e) => setManualTitle(e.target.value)}
                placeholder="文档标题，例如：GB 30871-2022 危险化学品企业特殊作业安全规范"
                className="w-full rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-2.5 text-sm outline-none focus:border-blue-400 focus:bg-white"
              />
              <textarea
                value={manualContent}
                onChange={(e) => setManualContent(e.target.value)}
                placeholder="粘贴法规正文或标准条款，系统将自动整理成 Markdown 结构并向量化入库..."
                className="light-scrollbar h-60 w-full resize-none rounded-xl border border-slate-200 bg-slate-50 px-3.5 py-3 text-sm leading-7 outline-none focus:border-blue-400 focus:bg-white"
              />
              <div className="flex items-center justify-between gap-3 pt-1">
                <div className="text-xs text-slate-500">{manualStatus}</div>
                <div className="flex gap-2">
                  <button
                    type="button"
                    disabled={creating}
                    onClick={onClose}
                    className="h-9 rounded-xl border border-slate-200 px-4 text-xs font-semibold text-slate-600 transition hover:bg-slate-50 disabled:opacity-40"
                  >
                    取消
                  </button>
                  <button
                    type="button"
                    disabled={!manualTitle.trim() || !manualContent.trim() || creating}
                    onClick={handleCreateManual}
                    className="h-9 rounded-xl bg-gradient-to-r from-[#122d54] to-[#1d4ed8] px-5 text-xs font-semibold text-white shadow-sm transition hover:brightness-110 active:scale-[0.98] disabled:opacity-40"
                  >
                    {creating ? '创建索引中...' : '自动排版并入库'}
                  </button>
                </div>
              </div>
            </div>
          )}
        </div>
      </div>
    </div>
  );
}
