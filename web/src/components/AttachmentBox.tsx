import React, { useRef, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Paperclip, Trash2, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { api } from '../api/client';

interface AttachmentBoxProps {
  entityType: 'ooc' | 'event';
  entityId: number;
}

export const AttachmentBox: React.FC<AttachmentBoxProps> = ({ entityType, entityId }) => {
  const inputRef = useRef<HTMLInputElement | null>(null);
  const [uploading, setUploading] = useState(false);

  const { data: list = [], refetch } = useQuery({
    queryKey: ['attachments', entityType, entityId],
    queryFn: () => api.listAttachments(entityType, entityId),
    enabled: entityId > 0,
  });

  const handleUpload = async (e: React.ChangeEvent<HTMLInputElement>) => {
    const file = e.target.files?.[0];
    e.target.value = '';
    if (!file) return;
    setUploading(true);
    try {
      const fd = new FormData();
      fd.append('entity_type', entityType);
      fd.append('entity_id', String(entityId));
      fd.append('file', file);
      await api.uploadAttachment(fd);
      await refetch();
      toast.success('附件已随库保存');
    } catch (err: unknown) {
      toast.error(err instanceof Error ? err.message : '上传失败');
    } finally {
      setUploading(false);
    }
  };

  return (
    <div className="space-y-1.5 rounded-lg border border-[#E4E7EC] bg-[#F8FAFC] p-2.5 text-[11px]">
      <div className="flex items-center justify-between gap-2">
        <span className="flex items-center gap-1 font-medium text-[#334155]">
          <Paperclip className="h-3 w-3" />
          凭证附件 ({list.length})
        </span>
        <input
          ref={inputRef}
          type="file"
          accept=".png,.jpg,.jpeg,.webp,.pdf"
          className="hidden"
          onChange={(e) => void handleUpload(e)}
        />
        <button
          type="button"
          disabled={uploading}
          onClick={() => inputRef.current?.click()}
          className="inline-flex items-center gap-1 rounded border border-[#CBD5E1] bg-white px-2 py-0.5 text-[#111318] hover:bg-zinc-100 disabled:opacity-50"
        >
          <Upload className="h-3 w-3" />
          {uploading ? '上传中...' : '上传图片/PDF'}
        </button>
      </div>
      {list.length > 0 && (
        <div className="space-y-1">
          {list.map((a) => (
            <div key={a.id} className="flex items-center justify-between gap-2 rounded bg-white px-2 py-1">
              <a
                href={`/api/v1/attachments/${a.id}/file`}
                target="_blank"
                rel="noreferrer"
                className="truncate text-blue-700 hover:underline"
              >
                {a.filename} ({Math.max(1, Math.round(a.size_bytes / 1024))} KB)
              </a>
              <button
                type="button"
                onClick={async () => {
                  await api.deleteAttachment(a.id);
                  await refetch();
                  toast.success('已删除附件');
                }}
                className="shrink-0 text-[#667085] hover:text-red-600"
                title="删除附件"
              >
                <Trash2 className="h-3 w-3" />
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  );
};
