import React, { useEffect, useRef, useState } from 'react';
import { format } from 'date-fns';
import { CheckCircle2, ClipboardPaste, Save, Sparkles } from 'lucide-react';
import {
  api,
  dataTypeLabel,
  isNumericDataType,
  type Instrument,
  type OutOfControlEvent,
  type QCRecord,
  type WorkbenchRow,
} from '../api/client';
import { Modal } from '../components/Modal';
import { Button } from '../components/ui/button';
import { Tabs, TabsList, TabsTrigger } from '../components/ui/tabs';
import { ImportWorkbench } from './ImportWorkbench';

interface EntryPageProps {
  operatorName: string;
  initialInstrumentId?: number;
  refreshKey: number;
  onDataChanged: () => void;
}

export const EntryPage: React.FC<EntryPageProps> = ({
  operatorName,
  initialInstrumentId,
  refreshKey,
  onDataChanged,
}) => {
  const [subTab, setSubTab] = useState<'manual' | 'import'>('manual');
  const [instruments, setInstruments] = useState<Instrument[]>([]);
  const [instId, setInstId] = useState<number>(initialInstrumentId || 0);

  // 手工录入状态
  const [measuredAt, setMeasuredAt] = useState<string>(() => format(new Date(), 'yyyy-MM-dd'));
  const [batchNo, setBatchNo] = useState<number>(1);
  const [runType, setRunType] = useState<'routine' | 'retest'>('routine');
  const [reagentLotNo, setReagentLotNo] = useState<string>('');
  const [rows, setRows] = useState<WorkbenchRow[]>([]);
  const [inputs, setInputs] = useState<Record<number, { raw: string; numeric: string; note: string }>>({});
  const [saving, setSaving] = useState(false);
  const [lastResults, setLastResults] = useState<QCRecord[]>([]);
  const [manualMsg, setManualMsg] = useState<string>('');
  const [onlyPending, setOnlyPending] = useState(false);
  const [pasteModalOpen, setPasteModalOpen] = useState(false);
  const [pasteText, setPasteText] = useState('');
  const [quickOOC, setQuickOOC] = useState<OutOfControlEvent | null>(null);
  const [quickCause, setQuickCause] = useState('');
  const [quickAction, setQuickAction] = useState('');
  const [quickRetestVal, setQuickRetestVal] = useState('');
  const inputRefs = useRef<(HTMLInputElement | HTMLSelectElement | null)[]>([]);

  useEffect(() => {
    api.listInstruments().then((list) => {
      setInstruments(list);
      if (initialInstrumentId && list.some((i) => i.id === initialInstrumentId)) {
        setInstId(initialInstrumentId);
      } else if (list.length > 0 && !list.some((i) => i.id === instId)) {
        setInstId(list[0].id);
      }
    });
  }, [refreshKey, initialInstrumentId]);

  const loadWorkbench = async (id: number, dt: string) => {
    if (!id || !dt) return;
    const data = await api.getWorkbench(id, dt);
    setRows(data);
    setInputs({});
  };

  useEffect(() => {
    if (instId <= 0) return;
    setReagentLotNo(window.localStorage.getItem(`lis_reagent_lot_${instId}`) || '');
    if (subTab === 'manual') {
      void loadWorkbench(instId, measuredAt);
    }
  }, [instId, measuredAt, subTab]);

  const handleSaveManual = async () => {
    const entries = rows
      .map((r) => {
        const inp = inputs[r.qc_lot_id];
        if (!inp || !inp.raw.trim()) return null;
        const numParsed = inp.numeric.trim() !== '' ? Number(inp.numeric) : null;
        return {
          test_item_id: r.test_item_id,
          qc_lot_id: r.qc_lot_id,
          raw_value: inp.raw.trim(),
          numeric_value: numParsed !== null && !Number.isNaN(numParsed) ? numParsed : null,
          note: inp.note.trim(),
        };
      })
      .filter(Boolean);

    if (entries.length === 0) {
      setManualMsg('请先输入至少一条测定结果');
      return;
    }

    setSaving(true);
    setManualMsg('');
    try {
      const saved = await api.batchRecords({
        measured_at: measuredAt,
        batch_no: batchNo,
        run_type: runType,
        operator_name: operatorName,
        reagent_lot_no: reagentLotNo.trim(),
        entries,
      });
      if (instId > 0) {
        if (reagentLotNo.trim()) window.localStorage.setItem(`lis_reagent_lot_${instId}`, reagentLotNo.trim());
        else window.localStorage.removeItem(`lis_reagent_lot_${instId}`);
      }
      setLastResults(saved);
      setManualMsg(`已保存 ${saved.length} 条记录并完成 Westgard 规则判读`);
      await loadWorkbench(instId, measuredAt);
      onDataChanged();
    } catch (e: unknown) {
      setManualMsg(e instanceof Error ? e.message : '保存失败');
    } finally {
      setSaving(false);
    }
  };

  const handleKeyDown = (e: React.KeyboardEvent, idx: number) => {
    if ((e.ctrlKey || e.metaKey) && e.key.toLowerCase() === 's') {
      e.preventDefault();
      void handleSaveManual();
      return;
    }
    if (e.key === 'Enter' || (e.key === 'ArrowDown' && (e.target as HTMLElement).tagName === 'INPUT')) {
      e.preventDefault();
      const next = inputRefs.current[idx + 1];
      if (next) {
        next.focus();
      } else if (e.key === 'Enter') {
        void handleSaveManual();
      }
      return;
    }
    if (e.key === 'ArrowUp' && (e.target as HTMLElement).tagName === 'INPUT') {
      e.preventDefault();
      inputRefs.current[idx - 1]?.focus();
    }
  };

  const visibleRows = onlyPending ? rows.filter((r) => r.today_records.length === 0) : rows;

  const handleApplyPaste = () => {
    const tokens = pasteText
      .split(/[\r\n\t,;，；]+/)
      .map((s) => s.trim())
      .filter(Boolean);
    if (tokens.length === 0) return;
    setInputs((prev) => {
      const next = { ...prev };
      visibleRows.forEach((r, idx) => {
        if (idx < tokens.length) {
          const cur = next[r.qc_lot_id] || { raw: '', numeric: '', note: '' };
          next[r.qc_lot_id] = { ...cur, raw: tokens[idx] };
        }
      });
      return next;
    });
    setPasteModalOpen(false);
    setPasteText('');
    setManualMsg(`已从剪贴板自动填充前 ${Math.min(tokens.length, visibleRows.length)} 行结果`);
  };

  const openQuickOOC = async (recordId: number) => {
    const list = await api.listOOCEvents(undefined, measuredAt.slice(0, 7));
    const found = list.find((e) => e.qc_record_id === recordId);
    if (found) {
      setQuickOOC(found);
      setQuickCause(found.cause_detail || found.auto_diagnosis?.draft_cause || '');
      setQuickAction(found.corrective_action || found.auto_diagnosis?.draft_action || '');
      setQuickRetestVal('');
    }
  };

  const handleSaveQuickOOC = async () => {
    if (!quickOOC) return;
    await api.updateOOCEvent(quickOOC.id, {
      cause_category: quickOOC.cause_category || '质控品因素',
      cause_detail: quickCause,
      corrective_action: quickAction,
      excluded_from_stats: quickOOC.excluded_from_stats,
      handler_name: operatorName,
    });
    if (quickRetestVal.trim()) {
      await api.retestOOCEvent(quickOOC.id, quickRetestVal.trim(), operatorName, '就地复测');
    }
    setQuickOOC(null);
    await loadWorkbench(instId, measuredAt);
    onDataChanged();
  };

  const resultMap = new Map<number, QCRecord>();
  for (const r of lastResults) resultMap.set(r.qc_lot_id, r);

  return (
    <div className="space-y-4">
      {/* 顶栏切换 */}
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="flex flex-wrap items-center gap-2">
            <h1 className="text-lg font-semibold tracking-tight text-[#111318]">质控数据录入</h1>
            <span className="hidden rounded-full bg-zinc-100 px-2.5 py-0.5 text-[11px] font-medium text-[#667085] sm:inline-block">
              Enter/↓ 换行 · ↑ 返回 · Ctrl+S 保存
            </span>
          </div>
          <p className="mt-0.5 text-xs text-[#667085]">支持按仪器一屏快录（全键盘流）及 Excel / CSV 模板化批量导入</p>
        </div>

        <Tabs value={subTab} onValueChange={(v) => setSubTab(v as 'manual' | 'import')}>
          <TabsList>
            <TabsTrigger value="manual">批量手工录入</TabsTrigger>
            <TabsTrigger value="import">Excel / CSV 导入</TabsTrigger>
          </TabsList>
        </Tabs>
      </div>

      {/* 手工录入 */}
      {subTab === 'manual' && (
        <>
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-xl border border-[#E4E7EC] bg-white p-3.5 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <div className="flex flex-wrap items-center gap-3">
              <label className="flex items-center gap-1.5">
                <span className="font-medium text-[#475467]">仪器</span>
                <select
                  value={instId}
                  onChange={(e) => setInstId(Number(e.target.value))}
                  className="h-8 rounded-lg border border-[#D8DCE3] bg-white px-2.5 text-xs focus:border-zinc-900 focus:outline-none"
                >
                  {instruments.map((inst) => (
                    <option key={inst.id} value={inst.id}>
                      {inst.section_name} - {inst.name}
                    </option>
                  ))}
                </select>
              </label>

              <label className="flex items-center gap-1.5">
                <span className="font-medium text-[#475467]">测定日期</span>
                <input
                  type="date"
                  value={measuredAt}
                  onChange={(e) => setMeasuredAt(e.target.value)}
                  className="h-8 rounded-lg border border-[#D8DCE3] px-2.5 text-xs tabular-nums focus:border-zinc-900 focus:outline-none"
                />
              </label>

              <label className="flex items-center gap-1.5">
                <span className="font-medium text-[#475467]">试剂批号</span>
                <input
                  type="text"
                  placeholder="可选，如 R2612A"
                  value={reagentLotNo}
                  onChange={(e) => setReagentLotNo(e.target.value)}
                  className="h-8 w-28 rounded-lg border border-[#D8DCE3] px-2.5 text-xs focus:border-zinc-900 focus:outline-none"
                />
              </label>

              <label className="flex items-center gap-1.5">
                <span className="font-medium text-[#475467]">当日批次</span>
                <input
                  type="number"
                  min={1}
                  max={20}
                  value={batchNo}
                  onChange={(e) => setBatchNo(Number(e.target.value) || 1)}
                  className="h-8 w-16 rounded-lg border border-[#D8DCE3] px-2 text-xs tabular-nums focus:border-zinc-900 focus:outline-none"
                />
              </label>

              <label className="flex items-center gap-1.5">
                <span className="font-medium text-[#475467]">测定类型</span>
                <select
                  value={runType}
                  onChange={(e) => setRunType(e.target.value as 'routine' | 'retest')}
                  className="h-8 rounded-lg border border-[#D8DCE3] bg-white px-2.5 text-xs focus:border-zinc-900 focus:outline-none"
                >
                  <option value="routine">常规测定</option>
                  <option value="retest">失控复测</option>
                </select>
              </label>
            </div>

            <div className="flex items-center gap-2">
              <label className="flex h-8 cursor-pointer items-center gap-1.5 rounded-lg border border-[#E4E7EC] px-2.5 text-xs text-[#475467] hover:bg-zinc-50">
                <input type="checkbox" checked={onlyPending} onChange={(e) => setOnlyPending(e.target.checked)} />
                <span>仅看今日未录</span>
              </label>
              <Button variant="outline" onClick={() => setPasteModalOpen(true)}>
                <ClipboardPaste className="h-3.5 w-3.5" />
                剪贴板粘贴
              </Button>
              <Button disabled={saving} onClick={handleSaveManual} title="快捷键 Ctrl+S">
                <Save className="h-3.5 w-3.5" />
                {saving ? '保存判读中...' : '保存并实时判读 (Ctrl+S)'}
              </Button>
            </div>
          </div>

          {manualMsg && (
            <div className="inline-flex items-center gap-1.5 rounded-lg border border-zinc-200 bg-zinc-100 px-3 py-1.5 text-xs font-medium text-[#111318]">
              <CheckCircle2 className="h-3.5 w-3.5 text-emerald-600" />
              {manualMsg}
            </div>
          )}

          <div className="overflow-x-auto rounded-xl border border-[#E4E7EC] bg-white shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
            <table className="w-full border-collapse text-left text-xs">
              <thead className="sticky top-0 z-10 bg-[#F8F9FB]/95 backdrop-blur-sm">
                <tr className="border-b border-[#E4E7EC] text-[#475467]">
                  <th className="px-3 py-2.5 font-medium">项目</th>
                  <th className="px-3 py-2.5 font-medium">水平 / 批号</th>
                  <th className="px-3 py-2.5 font-medium">靶值 / 预期</th>
                  <th className="px-3 py-2.5 font-medium">本次录入结果</th>
                  <th className="px-3 py-2.5 font-medium">附带数值 (S/CO等)</th>
                  <th className="px-3 py-2.5 font-medium">备注</th>
                  <th className="px-3 py-2.5 font-medium">当日已录 / 判读</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[#F1F5F9]">
                {visibleRows.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-10 text-center text-[#64748B]">
                      {onlyPending && rows.length > 0
                        ? '今日该仪器所有在用项目水平均已录入完成！'
                        : '该仪器下暂无在用项目与批号，请先在「系统设置」中配置。'}
                    </td>
                  </tr>
                ) : (
                  visibleRows.map((r, idx) => {
                    const cur = inputs[r.qc_lot_id] || { raw: '', numeric: '', note: '' };
                    const latest = resultMap.get(r.qc_lot_id);
                    return (
                      <tr key={r.qc_lot_id} className="hover:bg-[#F8FAFC]">
                        <td className="px-3 py-2">
                          <div className="font-semibold text-[#0F172A]">
                            {r.code} · {r.name}
                          </div>
                          <div className="text-[11px] text-[#64748B]">
                            {dataTypeLabel(r.data_type)}{r.unit ? ` (${r.unit})` : ''}
                          </div>
                        </td>
                        <td className="px-3 py-2 tabular-nums">
                          <span className="font-medium text-[#0F172A]">{r.level_name}</span>
                          <div className="text-[11px] text-[#64748B]">{r.lot_no}</div>
                        </td>
                        <td className="px-3 py-2 tabular-nums text-[#334155]">
                          {isNumericDataType(r.data_type) && !(r.data_type === 'pcr_ct' && r.target_sd <= 0 && r.expected_value)
                            ? `${r.target_mean} ± ${r.target_sd}${r.expected_value ? ` (${r.expected_value})` : ''}`
                            : `预期: ${r.expected_value || '-'}`}
                        </td>
                        <td className="px-3 py-2">
                          {isNumericDataType(r.data_type) ? (
                            <div className="flex items-center gap-1.5">
                              <input
                                ref={(el) => {
                                  inputRefs.current[idx] = el;
                                }}
                                type={r.data_type === 'pcr_ct' ? 'text' : 'number'}
                                step="any"
                                placeholder={r.data_type === 'pcr_ct' ? 'Ct值或Undetected' : '输入测定值'}
                                value={cur.raw}
                                onKeyDown={(e) => handleKeyDown(e, idx)}
                                onChange={(e) =>
                                  setInputs((prev) => ({ ...prev, [r.qc_lot_id]: { ...cur, raw: e.target.value } }))
                                }
                                className="h-7 w-28 rounded-md border border-[#D8DCE3] px-2 text-xs tabular-nums focus:border-zinc-900 focus:ring-2 focus:ring-zinc-900/12 focus:outline-none"
                              />
                              {r.data_type === 'pcr_ct' && (
                                <button
                                  type="button"
                                  onClick={() =>
                                    setInputs((prev) => ({ ...prev, [r.qc_lot_id]: { ...cur, raw: 'Undetected' } }))
                                  }
                                  className="rounded border border-[#D8DCE3] bg-[#F8FAFC] px-1.5 py-0.5 text-[10px] text-[#475467] hover:bg-zinc-200"
                                >
                                  Undetected
                                </button>
                              )}
                              {cur.raw.trim() !== '' && r.target_sd > 0 && !Number.isNaN(Number(cur.raw)) && (() => {
                                const z = (Number(cur.raw) - r.target_mean) / r.target_sd;
                                const absZ = Math.abs(z);
                                const pct = Math.max(0, Math.min(100, ((Math.max(-3.5, Math.min(3.5, z)) + 3.5) / 7) * 100));
                                const dotColor = absZ >= 3 ? 'bg-red-600' : absZ >= 2 ? 'bg-amber-500' : 'bg-zinc-900';
                                const cls =
                                  absZ > 6
                                    ? 'bg-red-600 text-white'
                                    : absZ > 3
                                      ? 'bg-red-50 text-red-700'
                                      : absZ > 2
                                        ? 'bg-amber-50 text-amber-800'
                                        : 'bg-zinc-100 text-zinc-700';
                                return (
                                  <div className="flex items-center gap-1.5">
                                    <div className="relative hidden h-1.5 w-14 rounded-full bg-zinc-200 sm:block" title={`Z = ${z.toFixed(2)}`}>
                                      <span className="absolute top-0 left-1/2 h-full w-px -translate-x-1/2 bg-zinc-400" />
                                      <span
                                        className={`absolute top-1/2 h-2 w-2 -translate-x-1/2 -translate-y-1/2 rounded-full ${dotColor}`}
                                        style={{ left: `${pct}%` }}
                                      />
                                    </div>
                                    <span className={`rounded-full px-1.5 py-0.5 text-[10px] font-medium tabular-nums ${cls}`}>
                                      {z >= 0 ? '+' : ''}{z.toFixed(1)}SD{absZ > 6 ? ' 疑似误录' : ''}
                                    </span>
                                  </div>
                                );
                              })()}
                            </div>
                          ) : (
                            <select
                              ref={(el) => {
                                inputRefs.current[idx] = el;
                              }}
                              value={cur.raw}
                              onKeyDown={(e) => handleKeyDown(e, idx)}
                              onChange={(e) =>
                                setInputs((prev) => ({ ...prev, [r.qc_lot_id]: { ...cur, raw: e.target.value } }))
                              }
                              className="w-28 rounded border border-[#CBD5E1] bg-white px-2 py-1 text-xs"
                            >
                              <option value="">-- 选择 --</option>
                              {(r.data_type === 'qualitative' ? r.qual_options : r.semi_levels).map((opt) => (
                                <option key={opt} value={opt}>
                                  {opt}
                                </option>
                              ))}
                            </select>
                          )}
                        </td>
                        <td className="px-3 py-2">
                          {!isNumericDataType(r.data_type) ? (
                            <input
                              type="number"
                              step="any"
                              placeholder="可选 S/CO 等"
                              value={cur.numeric}
                              onChange={(e) =>
                                setInputs((prev) => ({ ...prev, [r.qc_lot_id]: { ...cur, numeric: e.target.value } }))
                              }
                              className="w-24 rounded border border-[#CBD5E1] px-2 py-1 text-xs tabular-nums"
                            />
                          ) : (
                            <span className="text-[#94A3B8]">-</span>
                          )}
                        </td>
                        <td className="px-3 py-2">
                          <input
                            type="text"
                            placeholder="备注"
                            value={cur.note}
                            onChange={(e) =>
                              setInputs((prev) => ({ ...prev, [r.qc_lot_id]: { ...cur, note: e.target.value } }))
                            }
                            className="w-28 rounded border border-[#CBD5E1] px-2 py-1 text-xs"
                          />
                        </td>
                        <td className="px-3 py-2 tabular-nums">
                          <div className="flex flex-wrap gap-1">
                            {r.today_records.map((tr) =>
                              tr.status === 'out_of_control' ? (
                                <button
                                  key={tr.id}
                                  type="button"
                                  onClick={() => void openQuickOOC(tr.id)}
                                  className="inline-flex items-center gap-1 rounded bg-[#FEE2E2] px-1.5 py-0.5 text-[11px] font-medium text-[#B91C1C] hover:bg-[#FECACA]"
                                  title="点击就地处理失控"
                                >
                                  批{tr.batch_no}: {tr.raw_value} ({tr.violated_rules?.join('/')}) · 立即处理
                                </button>
                              ) : (
                                <span
                                  key={tr.id}
                                  className={`inline-flex items-center gap-1 rounded px-1.5 py-0.5 text-[11px] font-medium ${
                                    tr.status === 'warning'
                                      ? 'bg-[#FEF3C7] text-[#B45309]'
                                      : 'bg-[#DCFCE7] text-[#15803D]'
                                  }`}
                                >
                                  批{tr.batch_no}: {tr.raw_value}
                                  {tr.violated_rules?.length > 0 && ` (${tr.violated_rules.join('/')})`}
                                </span>
                              ),
                            )}
                            {latest && !r.today_records.some((x) => x.id === latest.id) && (
                              <span className="text-[11px] font-medium text-[#111318]">已判读: {latest.status}</span>
                            )}
                          </div>
                        </td>
                      </tr>
                    );
                  })
                )}
              </tbody>
            </table>
          </div>
        </>
      )}

      {/* 模板化导入 */}
      {subTab === 'import' && (
        <ImportWorkbench
          instruments={instruments}
          instId={instId}
          setInstId={setInstId}
          operatorName={operatorName}
          onDataChanged={onDataChanged}
        />
      )}

      {/* 剪贴板粘贴弹窗 */}
      <Modal open={pasteModalOpen} title="从剪贴板快速粘贴一列结果" onClose={() => setPasteModalOpen(false)}>
        <div className="space-y-3 text-xs">
          <p className="text-[#475569]">
            直接从 Excel 或仪器结果中复制一列数据粘贴到下方（按换行、Tab 或逗号分隔），将按当前表格顺序依次填入前{' '}
            <strong>{visibleRows.length}</strong> 行。
          </p>
          <textarea
            rows={6}
            autoFocus
            placeholder={'5.52\n14.85\n42.3\n...'}
            value={pasteText}
            onChange={(e) => setPasteText(e.target.value)}
            className="w-full rounded border border-[#CBD5E1] p-2.5 font-mono text-xs tabular-nums"
          />
          <div className="flex justify-end gap-2">
            <Button variant="outline" onClick={() => setPasteModalOpen(false)}>
              取消
            </Button>
            <Button onClick={handleApplyPaste}>填充到表格</Button>
          </div>
        </div>
      </Modal>

      {/* 就地失控处理弹窗 */}
      <Modal open={!!quickOOC} title={`就地处理失控：${quickOOC?.test_item_name} (${quickOOC?.level_name})`} onClose={() => setQuickOOC(null)}>
        {quickOOC && (
          <div className="space-y-3 text-xs">
            <div className="rounded-lg border border-zinc-200 bg-zinc-50 p-3 text-[#111318]">
              <div className="flex items-center gap-1 font-semibold">
                <Sparkles className="h-3.5 w-3.5 text-zinc-700" />
                自动诊断：{quickOOC.auto_diagnosis?.error_type_label}
              </div>
              <p className="mt-1 text-[11px] text-[#475467]">{quickOOC.auto_diagnosis?.scope_hint}</p>
            </div>
            <label className="block">
              <span className="font-medium text-[#475569]">原因分析</span>
              <textarea rows={2} value={quickCause} onChange={(e) => setQuickCause(e.target.value)} className="mt-1 w-full rounded border border-[#CBD5E1] p-2" />
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">纠正措施</span>
              <textarea rows={2} value={quickAction} onChange={(e) => setQuickAction(e.target.value)} className="mt-1 w-full rounded border border-[#CBD5E1] p-2" />
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">顺便补录复测值（可选，保存即自动入库并关联）</span>
              <input
                type="text"
                placeholder="输入复测在控结果"
                value={quickRetestVal}
                onChange={(e) => setQuickRetestVal(e.target.value)}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2.5 py-1.5 tabular-nums"
              />
            </label>
            <div className="flex justify-end gap-2 pt-2">
              <Button variant="outline" onClick={() => setQuickOOC(null)}>
                取消
              </Button>
              <Button onClick={() => void handleSaveQuickOOC()}>保存并完成处理</Button>
            </div>
          </div>
        )}
      </Modal>
    </div>
  );
};
