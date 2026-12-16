import React, { useEffect, useState } from 'react';
import { Download, Save, Trash2, Upload } from 'lucide-react';
import { toast } from 'sonner';
import { api, type ImportTemplate, type Instrument, type PreviewRow } from '../api/client';
import { Button } from '../components/ui/button';

const STANDARD_FIELDS: { key: string; label: string; required?: boolean }[] = [
  { key: 'measured_at', label: '测定日期', required: true },
  { key: 'item_code', label: '项目代码', required: true },
  { key: 'level_name', label: '质控水平', required: true },
  { key: 'raw_value', label: '测定结果', required: true },
  { key: 'lot_no', label: '质控批号' },
  { key: 'batch_no', label: '批次' },
  { key: 'run_type', label: '测定类型' },
  { key: 'numeric_value', label: '原始数值(S/CO等)' },
  { key: 'operator_name', label: '操作人' },
  { key: 'note', label: '备注' },
];

interface ImportWorkbenchProps {
  instruments: Instrument[];
  instId: number;
  setInstId: (id: number) => void;
  operatorName: string;
  onDataChanged: () => void;
}

export const ImportWorkbench: React.FC<ImportWorkbenchProps> = ({
  instruments,
  instId,
  setInstId,
  operatorName,
  onDataChanged,
}) => {
  const [importing, setImporting] = useState(false);
  const [templates, setTemplates] = useState<ImportTemplate[]>([]);
  const [selectedTplId, setSelectedTplId] = useState<number | ''>('');
  const [file, setFile] = useState<File | null>(null);
  const [headers, setHeaders] = useState<string[]>([]);
  const [mapping, setMapping] = useState<Record<string, string>>({
    measured_at: '测定日期',
    batch_no: '批次',
    run_type: '测定类型',
    item_code: '项目代码',
    level_name: '质控水平',
    lot_no: '质控批号',
    raw_value: '测定结果',
    numeric_value: '原始数值',
    operator_name: '操作人',
    note: '备注',
  });
  const [previewRows, setPreviewRows] = useState<PreviewRow[]>([]);
  const [skipDuplicates, setSkipDuplicates] = useState<boolean>(true);
  const [onlyProblemRows, setOnlyProblemRows] = useState<boolean>(false);
  const [tplName, setTplName] = useState<string>('');
  const [importMsg, setImportMsg] = useState<string>('');

  useEffect(() => {
    if (instId > 0) {
      api.listImportTemplates(instId).then(setTemplates);
    }
  }, [instId]);

  const handleSelectTemplate = (idStr: string) => {
    setSelectedTplId(idStr === '' ? '' : Number(idStr));
    const tpl = templates.find((t) => t.id === Number(idStr));
    if (tpl) setMapping(tpl.mapping);
  };

  const handlePreview = async (customMapping?: Record<string, string>) => {
    if (!file || instId <= 0) {
      setImportMsg('请先选择目标仪器并上传 .xlsx 或 .csv 文件');
      return;
    }
    const fd = new FormData();
    fd.append('instrument_id', String(instId));
    fd.append('operator_name', operatorName);
    fd.append('mapping_json', JSON.stringify(customMapping || mapping));
    fd.append('file', file);
    setImportMsg('');
    try {
      const res = await api.importPreview(fd);
      setHeaders(res.headers);
      setPreviewRows(res.rows);
    } catch (e: unknown) {
      setImportMsg(e instanceof Error ? e.message : '解析失败');
    }
  };

  const handleSaveTemplate = async () => {
    if (!tplName.trim() || instId <= 0) return;
    await api.saveImportTemplate({ name: tplName.trim(), instrument_id: instId, mapping });
    setTplName('');
    setTemplates(await api.listImportTemplates(instId));
    setImportMsg('已保存列映射模板');
  };

  const handleCommitImport = async () => {
    if (importing) return;
    const validCount = previewRows.filter((r) => r.valid && (!skipDuplicates || !r.duplicate)).length;
    if (validCount === 0) {
      setImportMsg('没有可导入的有效数据行');
      return;
    }
    setImporting(true);
    try {
      const res = await api.importCommit(skipDuplicates, previewRows);
      setImportMsg(`成功导入 ${res.imported} 条质控记录并完成规则判读`);
      setPreviewRows([]);
      onDataChanged();
    } catch (e: unknown) {
      setImportMsg(e instanceof Error ? e.message : '导入失败');
    } finally {
      setImporting(false);
    }
  };

  return (
    <div className="space-y-4">
      <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h3 className="text-sm font-semibold text-[#111318]">批量导入 Excel / CSV</h3>
            <p className="mt-0.5 text-[#667085]">支持标准模板，也支持把医院 LIS 或仪器导出的表头映射保存为常用模板</p>
          </div>
          <a
            href="/api/v1/import/template"
            className="inline-flex items-center gap-1.5 rounded-lg border border-[#E4E7EC] bg-white px-3 py-1.5 font-medium text-[#111318] hover:bg-zinc-50"
          >
            <Download className="h-3.5 w-3.5" />
            下载标准导入模板 (.xlsx)
          </a>
        </div>

        <div className="mt-4 grid grid-cols-1 gap-3 md:grid-cols-4">
          <label className="block">
            <span className="font-medium text-[#475569]">1. 目标仪器</span>
            <select
              value={instId}
              onChange={(e) => setInstId(Number(e.target.value))}
              className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
            >
              {instruments.map((inst) => (
                <option key={inst.id} value={inst.id}>
                  {inst.section_name} - {inst.name}
                </option>
              ))}
            </select>
          </label>

          <label className="block">
            <span className="font-medium text-[#475569]">2. 选择映射模板（可选）</span>
            <div className="mt-1 flex gap-1.5">
              <select
                value={selectedTplId}
                onChange={(e) => handleSelectTemplate(e.target.value)}
                className="w-full rounded border border-[#CBD5E1] bg-white px-2.5 py-1.5"
              >
                <option value="">标准默认列名</option>
                {templates.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </select>
              {selectedTplId !== '' && (
                <button
                  type="button"
                  onClick={async () => {
                    await api.deleteImportTemplate(Number(selectedTplId));
                    setSelectedTplId('');
                    setTemplates(await api.listImportTemplates(instId));
                  }}
                  className="rounded border border-[#FECACA] px-2 text-[#DC2626]"
                  title="删除模板"
                >
                  <Trash2 className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          </label>

          <label className="block">
            <span className="font-medium text-[#475569]">3. 上传数据文件 (.xlsx / .csv)</span>
            <input
              type="file"
              accept=".xlsx,.xlsm,.csv"
              onChange={(e) => setFile(e.target.files?.[0] || null)}
              className="mt-1 block w-full text-xs file:mr-2 file:rounded-md file:border file:border-[#E4E7EC] file:bg-zinc-100 file:px-2.5 file:py-1 file:text-xs file:font-medium file:text-zinc-900"
            />
          </label>

          <div className="flex items-end">
            <Button onClick={() => void handlePreview()}>
              <Upload className="h-3.5 w-3.5" />
              解析并预览校验
            </Button>
          </div>
        </div>

        {importMsg && <div className="mt-3 rounded-lg border border-zinc-200 bg-zinc-100 px-3 py-2 font-medium text-[#111318]">{importMsg}</div>}
      </div>

      {headers.length > 0 && (
        <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
          <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <span className="font-semibold text-[#111318]">列映射配置（非标准表头请匹配后点“重新预览”）</span>
            <div className="flex items-center gap-2">
              <input
                type="text"
                placeholder="输入模板名称保存"
                value={tplName}
                onChange={(e) => setTplName(e.target.value)}
                className="h-7 rounded-md border border-[#D8DCE3] px-2 text-xs"
              />
              <Button variant="outline" size="xs" onClick={() => void handleSaveTemplate()}>
                <Save className="h-3 w-3" /> 存为模板
              </Button>
              <Button size="xs" onClick={() => void handlePreview(mapping)}>
                重新预览
              </Button>
            </div>
          </div>
          <div className="grid grid-cols-2 gap-2 md:grid-cols-5">
            {STANDARD_FIELDS.map((f) => (
              <label key={f.key} className="block">
                <span className="text-[11px] text-[#475569]">
                  {f.label}
                  {f.required && <span className="text-[#DC2626]">*</span>}
                </span>
                <select
                  value={mapping[f.key] || ''}
                  onChange={(e) => setMapping((prev) => ({ ...prev, [f.key]: e.target.value }))}
                  className="mt-0.5 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1"
                >
                  <option value="">-- 忽略 --</option>
                  {headers.map((h) => (
                    <option key={h} value={h}>
                      {h}
                    </option>
                  ))}
                </select>
              </label>
            ))}
          </div>
        </div>
      )}

      {previewRows.length > 0 && (
        <div className="rounded-md border border-[#E2E8F0] bg-white">
          <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[#E2E8F0] px-4 py-2.5 text-xs">
            <div className="tabular-nums">
              共解析 <strong>{previewRows.length}</strong> 行，有效{' '}
              <strong className="text-[#15803D]">{previewRows.filter((r) => r.valid).length}</strong> 行，异常{' '}
              <strong className="text-[#DC2626]">{previewRows.filter((r) => !r.valid).length}</strong> 行，重复{' '}
              <strong className="text-[#D97706]">{previewRows.filter((r) => r.duplicate).length}</strong> 行
            </div>
            <div className="flex flex-wrap items-center gap-3">
              <label className="flex items-center gap-1.5">
                <input type="checkbox" checked={onlyProblemRows} onChange={(e) => setOnlyProblemRows(e.target.checked)} />
                仅看异常/重复行
              </label>
              {previewRows.some((r) => !r.valid) && (
                <button
                  type="button"
                  onClick={() => {
                    const txt = previewRows
                      .filter((r) => !r.valid)
                      .map((r) => `第${r.row_num}行 [${r.item_code || '-'} / ${r.level_name || '-'}] ${r.error_msg}`)
                      .join('\n');
                    void navigator.clipboard.writeText(txt);
                    toast.success('已复制异常行原因清单');
                  }}
                  className="rounded border border-red-200 bg-red-50 px-2.5 py-1 text-[11px] font-medium text-red-700 hover:bg-red-100"
                >
                  复制异常清单
                </button>
              )}
              <label className="flex items-center gap-1.5">
                <input type="checkbox" checked={skipDuplicates} onChange={(e) => setSkipDuplicates(e.target.checked)} />
                自动跳过重复记录
              </label>
              <button
                type="button"
                disabled={importing}
                onClick={() => void handleCommitImport()}
                className="rounded bg-[#15803D] px-3.5 py-1.5 font-medium text-white hover:bg-[#166534] disabled:opacity-50"
              >
                {importing ? '导入判读中...' : '确认导入并判读'}
              </button>
            </div>
          </div>
          <div className="max-h-96 overflow-auto">
            <table className="w-full border-collapse text-left text-xs tabular-nums">
              <thead>
                <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475469]">
                  <th className="px-3 py-2">行</th>
                  <th className="px-3 py-2">日期/批次</th>
                  <th className="px-3 py-2">项目代码</th>
                  <th className="px-3 py-2">水平/批号</th>
                  <th className="px-3 py-2">结果</th>
                  <th className="px-3 py-2">校验状态</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {previewRows
                  .filter((r) => !onlyProblemRows || !r.valid || r.duplicate)
                  .map((r) => (
                  <tr key={r.row_num} className={!r.valid ? 'bg-[#FEF2F2]' : r.duplicate ? 'bg-[#FFFBEB]' : ''}>
                    <td className="px-3 py-1.5">{r.row_num}</td>
                    <td className="px-3 py-1.5">
                      {r.measured_at} (批{r.batch_no})
                    </td>
                    <td className="px-3 py-1.5 font-medium">{r.item_code}</td>
                    <td className="px-3 py-1.5">
                      {r.level_name} / {r.lot_no}
                    </td>
                    <td className="px-3 py-1.5 font-semibold">{r.raw_value}</td>
                    <td className="px-3 py-1.5">
                      {!r.valid ? (
                        <span className="text-[#DC2626]">{r.error_msg}</span>
                      ) : r.duplicate ? (
                        <span className="text-[#B45309]">同日同批号已存在</span>
                      ) : (
                        <span className="text-[#15803D]">校验通过</span>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </div>
      )}
    </div>
  );
};
