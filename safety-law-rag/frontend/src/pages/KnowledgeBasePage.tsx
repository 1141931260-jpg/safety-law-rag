import { useEffect, useState } from 'react';
import FileUploader from '../components/FileUploader';
import DocumentList from '../components/DocumentList';
import { listDocuments } from '../api/documents';
import type { DocumentItem } from '../types/document';

export default function KnowledgeBasePage() {
  const [documents, setDocuments] = useState<DocumentItem[]>([]);

  async function refresh() {
    setDocuments(await listDocuments());
  }

  useEffect(() => {
    refresh().catch(console.error);
  }, []);

  return (
    <div className="h-full overflow-y-auto px-10 py-8">
      <div className="mb-8">
        <h1 className="text-3xl font-semibold">知识库</h1>
        <p className="mt-2 text-[var(--color-muted)]">上传并索引法规、制度、标准文件</p>
      </div>
      <div className="space-y-6">
        <FileUploader onUploaded={refresh} />
        <DocumentList documents={documents} onChanged={refresh} />
      </div>
    </div>
  );
}
