import React, { useState } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { Bot, Check, Copy, ExternalLink, KeyRound, Plus, Trash2 } from 'lucide-react';
import { toast } from 'sonner';
import { api } from '../../api/client';
import { useConfirm } from '../../components/ConfirmProvider';
import { Badge } from '../../components/ui/badge';
import { Button } from '../../components/ui/button';

const SCOPE_LABEL: Record<string, string> = {
  read: '只读 (read)',
  write: '读写录入 (write)',
  admin: '管理定靶 (admin)',
};

export const ApiMcpPanel: React.FC = () => {
  const qc = useQueryClient();
  const { confirm } = useConfirm();
  const [name, setName] = useState('');
  const [scope, setScope] = useState<'read' | 'write' | 'admin'>('read');
  const [newRawKey, setNewRawKey] = useState('');
  const [copiedId, setCopiedId] = useState('');

  const { data: keys = [] } = useQuery({
    queryKey: ['api-keys'],
    queryFn: () => api.listAPIKeys(),
  });

  const baseUrl = typeof window !== 'undefined' ? window.location.origin : 'http://127.0.0.1:18080';

  const stdioConfig = JSON.stringify(
    {
      mcpServers: {
        'lis-iqc': {
          command: 'lis-iqc.exe',
          args: ['-mcp', '-db', 'lis-iqc.db', '-mcp-scope', scope],
        },
      },
    },
    null,
    2,
  );

  const httpConfig = JSON.stringify(
    {
      mcpServers: {
        'lis-iqc-http': {
          type: 'http',
          url: `${baseUrl}/mcp`,
          headers: {
            Authorization: `Bearer ${newRawKey || '<你的_API_KEY>'}`,
          },
        },
      },
    },
    null,
    2,
  );

  const handleCopy = async (id: string, text: string, msg: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopiedId(id);
      toast.success(msg);
      setTimeout(() => setCopiedId(''), 1800);
    } catch {
      toast.error('剪贴板写入失败');
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) {
      toast.error('请输入密钥名称');
      return;
    }
    try {
      const res = await api.createAPIKey(name.trim(), scope);
      setNewRawKey(res.raw_key);
      setName('');
      await qc.invalidateQueries({ queryKey: ['api-keys'] });
      toast.success('已生成 API Key，请立即复制保存（关闭后不再显示明文）');
    } catch (err) {
      toast.error(err instanceof Error ? err.message : '生成失败');
    }
  };

  return (
    <div className="space-y-4 rounded-xl border border-[#E4E7EC] bg-white p-4">
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div>
          <div className="flex items-center gap-1.5 text-sm font-semibold text-[#111318]">
            <Bot className="h-4 w-4 text-[#111318]" />
            对外开放 API 与 MCP Server（供开发者与 AI 接入）
          </div>
          <p className="mt-0.5 text-[11px] text-[#667085]">
            OpenAPI 3.1 全量业务接口 + MCP（3 Resources · 14 Tools · 3 Prompts），支持本地 stdio 与远程 Streamable HTTP `/mcp`
          </p>
        </div>
        <div className="flex items-center gap-2">
          <a
            href="/api/v2/docs"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 rounded-md border border-[#D8DCE3] px-2.5 py-1 text-[11px] font-medium text-[#111318] hover:bg-[#F8F9FB]"
          >
            <ExternalLink className="h-3 w-3" /> API 文档 (/api/v2/docs)
          </a>
          <a
            href="/api/v2/openapi.json"
            target="_blank"
            rel="noreferrer"
            className="inline-flex items-center gap-1 rounded-md border border-[#D8DCE3] px-2.5 py-1 text-[11px] font-medium text-[#475467] hover:bg-[#F8F9FB]"
          >
            OpenAPI JSON
          </a>
        </div>
      </div>

      {/* 生成 API Key */}
      <form onSubmit={(e) => void handleCreate(e)} className="flex flex-wrap items-end gap-2 rounded-lg border border-[#EEF0F4] bg-[#F8F9FB] p-3">
        <label className="min-w-[180px] flex-1">
          <span className="text-[11px] font-medium text-[#475467]">密钥名称</span>
          <input
            type="text"
            placeholder="例如：Claude Desktop / 科室BI看板"
            value={name}
            onChange={(e) => setName(e.target.value)}
            className="mt-1 w-full rounded-md border border-[#D8DCE3] bg-white px-2.5 py-1.5 text-xs"
          />
        </label>
        <label className="w-44">
          <span className="text-[11px] font-medium text-[#475467]">权限范围</span>
          <select
            value={scope}
            onChange={(e) => setScope(e.target.value as 'read' | 'write' | 'admin')}
            className="mt-1 w-full rounded-md border border-[#D8DCE3] bg-white px-2 py-1.5 text-xs"
          >
            <option value="read">只读查询分析 (read)</option>
            <option value="write">读写质控录入 (write)</option>
            <option value="admin">管理定靶锁月 (admin)</option>
          </select>
        </label>
        <Button type="submit" size="sm">
          <Plus className="h-3.5 w-3.5" /> 生成 API Key
        </Button>
      </form>

      {newRawKey && (
        <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-emerald-200 bg-emerald-50/70 px-3 py-2 text-xs">
          <div className="min-w-0">
            <span className="font-semibold text-emerald-900">新密钥（仅本次显示明文）：</span>
            <code className="ml-1 font-mono text-emerald-800 select-all">{newRawKey}</code>
          </div>
          <Button
            type="button"
            variant="outline"
            size="xs"
            onClick={() => void handleCopy('raw', newRawKey, 'API Key 已复制')}
          >
            {copiedId === 'raw' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
            复制密钥
          </Button>
        </div>
      )}

      {/* 密钥列表 */}
      <div className="overflow-hidden rounded-lg border border-[#E4E7EC]">
        <div className="flex items-center gap-1.5 border-b border-[#E4E7EC] bg-[#F8F9FB] px-3 py-1.5 text-[11px] font-medium text-[#475467]">
          <KeyRound className="h-3.5 w-3.5" /> 已签发 API Key ({keys.length})
        </div>
        {keys.length === 0 ? (
          <div className="px-3 py-4 text-center text-[11px] text-[#667085]">
            暂未创建 API Key。创建后外部请求需携带 <code className="rounded bg-[#F1F3F6] px-1">Authorization: Bearer ...</code>
          </div>
        ) : (
          <div className="divide-y divide-[#F1F3F6]">
            {keys.map((k) => (
              <div key={k.id} className="flex flex-wrap items-center justify-between gap-2 px-3 py-2 text-xs">
                <div>
                  <span className="font-medium text-[#111318]">{k.name}</span>
                  <code className="ml-2 rounded bg-[#F1F3F6] px-1.5 py-0.5 font-mono text-[11px] text-[#475467]">
                    {k.key_prefix}
                  </code>
                  <Badge variant="outline" className="ml-2">
                    {SCOPE_LABEL[k.scope] || k.scope}
                  </Badge>
                </div>
                <div className="flex items-center gap-3 text-[11px] text-[#667085] tabular-nums">
                  <span>最近使用: {k.last_used_at || '未使用'}</span>
                  <button
                    type="button"
                    onClick={async () => {
                      const ok = await confirm({
                        title: '吊销 API Key',
                        description: `确认吊销「${k.name}」(${k.key_prefix})？使用此密钥的外部程序与 AI 将立即失去访问权限。`,
                        confirmText: '确认吊销',
                        destructive: true,
                      });
                      if (!ok) return;
                      await api.deleteAPIKey(k.id);
                      await qc.invalidateQueries({ queryKey: ['api-keys'] });
                      toast.success('已吊销密钥');
                    }}
                    className="inline-flex items-center gap-0.5 text-red-600 hover:text-red-800"
                  >
                    <Trash2 className="h-3 w-3" /> 吊销
                  </button>
                </div>
              </div>
            ))}
          </div>
        )}
      </div>

      {/* MCP 配置模板一键复制 */}
      <div className="grid grid-cols-1 gap-3 lg:grid-cols-2">
        <div className="rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3">
          <div className="mb-1.5 flex items-center justify-between">
            <span className="text-[11px] font-semibold text-[#111318]">方式 A：本地 AI 客户端 stdio 配置（推荐）</span>
            <Button
              type="button"
              variant="outline"
              size="xs"
              onClick={() => void handleCopy('stdio', stdioConfig, 'stdio MCP 配置已复制')}
            >
              {copiedId === 'stdio' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
              复制 JSON
            </Button>
          </div>
          <pre className="overflow-x-auto rounded bg-white p-2 font-mono text-[10px] text-[#334155]">{stdioConfig}</pre>
        </div>

        <div className="rounded-lg border border-[#E4E7EC] bg-[#F8F9FB] p-3">
          <div className="mb-1.5 flex items-center justify-between">
            <span className="text-[11px] font-semibold text-[#111318]">方式 B：远程 Streamable HTTP (/mcp) 配置</span>
            <Button
              type="button"
              variant="outline"
              size="xs"
              onClick={() => void handleCopy('http', httpConfig, 'HTTP MCP 配置已复制')}
            >
              {copiedId === 'http' ? <Check className="h-3 w-3" /> : <Copy className="h-3 w-3" />}
              复制 JSON
            </Button>
          </div>
          <pre className="overflow-x-auto rounded bg-white p-2 font-mono text-[10px] text-[#334155]">{httpConfig}</pre>
        </div>
      </div>
    </div>
  );
};
