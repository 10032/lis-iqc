import React, { useEffect, useState } from 'react';
import { format } from 'date-fns';
import { CheckCircle2, ChevronDown, ChevronRight, Layers, RefreshCw, Sparkles, Trash2 } from 'lucide-react';
import {
  api,
  isNumericDataType,
  type GeneratedRecord,
  type Instrument,
  type PreviewChartBundle,
  type SimulatorPreviewResult,
  type SimulatorRequest,
  type TestItem,
} from '../api/client';
import { LJChart } from './LJChart';
import { QualTimeline } from './QualTimeline';
import { Button } from './ui/button';

interface SimulatorPanelProps {
  instruments: Instrument[];
  items: TestItem[];
  operatorName: string;
  onRefreshAll: () => Promise<void>;
  onDataChanged: () => void;
}

export const SimulatorPanel: React.FC<SimulatorPanelProps> = ({
  instruments,
  items,
  operatorName,
  onRefreshAll,
  onDataChanged,
}) => {
  const today = format(new Date(), 'yyyy-MM-dd');
  const [simForm, setSimForm] = useState<SimulatorRequest>({
    instrument_id: instruments[0]?.id || 0,
    test_item_id: 0,
    start_date: `${today.slice(0, 7)}-01`,
    end_date: today,
    skip_weekends: false,
    batches_per_day: 1,
    mode: 'stable',
    ooc_count: 1,
    ooc_type: 'random',
    auto_retest: true,
    skip_existing: true,
    operator_name: operatorName,
    note: '',
    sd_scale: 0.75,
    bias_sd: 0,
    drift_total_sd: 1.4,
    drift_start_ratio: 0.5,
    precision_decimals: -1,
    correlated_levels: false,
    exclude_ooc_from_stats: false,
  });

  const [preview, setPreview] = useState<SimulatorPreviewResult | null>(null);
  const [previewViewTab, setPreviewViewTab] = useState<'charts' | 'table'>('charts');
  const [selectedPreviewItemId, setSelectedPreviewItemId] = useState<number>(0);
  const [showAdvanced, setShowAdvanced] = useState(false);
  const [autoResolveOOC, setAutoResolveOOC] = useState(false);
  const [busy, setBusy] = useState(false);
  const [msg, setMsg] = useState('');
  const [err, setErr] = useState('');

  useEffect(() => {
    if (instruments.length > 0 && !instruments.some((i) => i.id === simForm.instrument_id)) {
      setSimForm((p) => ({ ...p, instrument_id: instruments[0].id }));
    }
  }, [instruments]);

  const simInstItems = items.filter((it) => it.instrument_id === simForm.instrument_id);

  const runPreview = async (overrideSeed?: number) => {
    setBusy(true);
    setErr('');
    setMsg('');
    try {
      const res = await api.simulatorPreview({
        ...simForm,
        operator_name: operatorName,
        seed: overrideSeed ?? Date.now(),
      });
      setPreview(res);
      if (res.chart_bundles && res.chart_bundles.length > 0) {
        setSelectedPreviewItemId(res.chart_bundles[0].item.id);
      }
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : '生成预览失败');
    } finally {
      setBusy(false);
    }
  };

  const handleInitFramework = async () => {
    setBusy(true);
    setErr('');
    setMsg('');
    try {
      await api.initFramework();
      await onRefreshAll();
      onDataChanged();
      setMsg('已创建常用科室仪器与项目框架（含生化/免疫/临检），现在可直接模拟生成数据。');
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : '初始化失败');
    } finally {
      setBusy(false);
    }
  };

  const handleCommit = async () => {
    if (!preview || preview.records.length === 0) return;
    if ((preview.existing_record_count ?? 0) > 0) {
      const ok = window.confirm(
        `当前数据库已有 ${preview.existing_record_count} 条质控记录。确认写入这 ${preview.records.length} 条模拟数据吗？（系统将自动为其备注加注 [模拟] 标记）`,
      );
      if (!ok) return;
    }
    setBusy(true);
    setErr('');
    try {
      const res = await api.simulatorCommit(preview.records, autoResolveOOC);
      setPreview(null);
      setMsg(`已成功写入 ${res.inserted} 条质控记录并完成 Westgard 规则判读。`);
      onDataChanged();
    } catch (e: unknown) {
      setErr(e instanceof Error ? e.message : '写入失败');
    } finally {
      setBusy(false);
    }
  };

  // 直接在预览表修改单条记录的值并即时联动刷新预览图与 Z 值
  const handleEditPreviewRecord = (recId: number, newRaw: string) => {
    if (!preview) return;
    const updateList = (list: GeneratedRecord[], bundles?: PreviewChartBundle[]) => {
      const lotMap = new Map<number, { mean: number; sd: number }>();
      bundles?.forEach((b) =>
        b.lots.forEach((l) => {
          lotMap.set(l.id, { mean: l.target_mean, sd: l.target_sd });
        }),
      );
      return list.map((r) => {
        if (r.id !== recId) return r;
        const num = newRaw.trim() !== '' && !Number.isNaN(Number(newRaw)) ? Number(newRaw) : null;
        const lm = lotMap.get(r.qc_lot_id);
        const z = num !== null && lm && lm.sd > 0 ? (num - lm.mean) / lm.sd : r.z_score;
        return { ...r, raw_value: newRaw, numeric_value: num, z_score: z };
      });
    };

    const nextRecords = updateList(preview.records, preview.chart_bundles);
    const nextBundles = preview.chart_bundles?.map((b) => ({
      ...b,
      records: updateList(b.records, preview.chart_bundles),
    }));
    setPreview({ ...preview, records: nextRecords, chart_bundles: nextBundles });
  };

  const handleDeletePreviewRecord = (recId: number) => {
    if (!preview) return;
    const nextRecords = preview.records.filter((r) => r.id !== recId);
    const nextBundles = preview.chart_bundles?.map((b) => ({
      ...b,
      records: b.records.filter((r) => r.id !== recId),
    }));
    setPreview({ ...preview, total_count: nextRecords.length, records: nextRecords, chart_bundles: nextBundles });
  };

  const activeBundle =
    preview?.chart_bundles?.find((b) => b.item.id === selectedPreviewItemId) || preview?.chart_bundles?.[0];

  return (
    <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-2">
        <div>
          <h2 className="flex items-center gap-1.5 text-sm font-semibold text-[#111318]">
            <Sparkles className="h-4 w-4 text-zinc-700" />
            可视化精细质控数据模拟器
          </h2>
          <p className="mt-0.5 text-[#667085]">支持精密度/偏倚/漂移/跨水平相关性精细调控，预览即看真实质控图与完整明细并可直接微调</p>
        </div>
        {instruments.length === 0 && (
          <Button disabled={busy} onClick={() => void handleInitFramework()}>
            <Layers className="h-3.5 w-3.5" />
            快速创建常用科室项目框架
          </Button>
        )}
      </div>

      {instruments.length > 0 && (
        <div className="space-y-3">
          {/* 基础范围与日期 */}
          <div className="grid grid-cols-1 gap-3 md:grid-cols-5">
            <label className="block">
              <span className="font-medium text-[#475569]">目标仪器</span>
              <select
                value={simForm.instrument_id}
                onChange={(e) => setSimForm({ ...simForm, instrument_id: Number(e.target.value), test_item_id: 0 })}
                className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1.5"
              >
                {instruments.map((inst) => (
                  <option key={inst.id} value={inst.id}>
                    {inst.section_name} · {inst.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">目标项目</span>
              <select
                value={simForm.test_item_id}
                onChange={(e) => setSimForm({ ...simForm, test_item_id: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1.5"
              >
                <option value={0}>全部在用项目 ({simInstItems.length} 项)</option>
                {simInstItems.map((it) => (
                  <option key={it.id} value={it.id}>
                    {it.code} · {it.name}
                  </option>
                ))}
              </select>
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">开始日期</span>
              <input
                type="date"
                value={simForm.start_date}
                onChange={(e) => setSimForm({ ...simForm, start_date: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1.5 tabular-nums"
              />
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">结束日期</span>
              <input
                type="date"
                value={simForm.end_date}
                onChange={(e) => setSimForm({ ...simForm, end_date: e.target.value })}
                className="mt-1 w-full rounded border border-[#CBD5E1] px-2 py-1.5 tabular-nums"
              />
            </label>
            <label className="block">
              <span className="font-medium text-[#475569]">每日批次数</span>
              <select
                value={simForm.batches_per_day}
                onChange={(e) => setSimForm({ ...simForm, batches_per_day: Number(e.target.value) })}
                className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1.5"
              >
                <option value={1}>每日 1 批</option>
                <option value={2}>每日 2 批</option>
              </select>
            </label>
          </div>

          {/* 一键临床场景预设 */}
          <div className="flex flex-wrap items-center gap-2">
            <span className="font-medium text-[#475569]">临床场景预设：</span>
            {(
              [
                {
                  label: '日常稳定月',
                  patch: { mode: 'stable', sd_scale: 0.7, bias_sd: 0, ooc_count: 0, auto_retest: false },
                },
                {
                  label: '试剂缓慢漂移',
                  patch: { mode: 'drift', sd_scale: 0.75, bias_sd: 0, drift_total_sd: 1.8, drift_start_ratio: 0.45 },
                },
                {
                  label: '校准偏倚 (2-2s)',
                  patch: { mode: 'ooc', ooc_type: 'systematic', ooc_count: 1, bias_sd: 0.8, auto_retest: true },
                },
                {
                  label: '偶发随机失控+复测',
                  patch: { mode: 'ooc', ooc_type: 'random', ooc_count: 2, bias_sd: 0, auto_retest: true },
                },
              ] as const
            ).map((preset) => (
              <button
                key={preset.label}
                type="button"
                onClick={() => setSimForm((p) => ({ ...p, ...preset.patch }))}
                className="rounded-md border border-[#CBD5E1] bg-[#F8FAFC] px-2.5 py-1 text-[11px] font-medium text-[#334155] hover:bg-zinc-200/70"
              >
                {preset.label}
              </button>
            ))}
          </div>

          {/* 运行模式与精细现实参数 */}
          <div className="space-y-3 rounded border border-[#E2E8F0] bg-[#F8FAFC] p-3">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div className="flex flex-wrap items-center gap-4">
                <span className="font-semibold text-[#0F172A]">运行模式：</span>
                <label className="flex items-center gap-1.5">
                  <input type="radio" checked={simForm.mode === 'stable'} onChange={() => setSimForm({ ...simForm, mode: 'stable' })} />
                  <span>稳定在控</span>
                </label>
                <label className="flex items-center gap-1.5">
                  <input type="radio" checked={simForm.mode === 'drift'} onChange={() => setSimForm({ ...simForm, mode: 'drift' })} />
                  <span>系统趋势漂移</span>
                </label>
                <label className="flex items-center gap-1.5">
                  <input type="radio" checked={simForm.mode === 'ooc'} onChange={() => setSimForm({ ...simForm, mode: 'ooc' })} />
                  <span>含偶发失控</span>
                </label>

                {simForm.mode === 'ooc' && (
                  <div className="flex flex-wrap items-center gap-3">
                    <label className="flex items-center gap-1">
                      <span>次数</span>
                      <input
                        type="number"
                        min={1}
                        max={5}
                        value={simForm.ooc_count}
                        onChange={(e) => setSimForm({ ...simForm, ooc_count: Number(e.target.value) || 1 })}
                        className="w-12 rounded border border-[#CBD5E1] bg-white px-1.5 py-0.5 tabular-nums"
                      />
                    </label>
                    <select
                      value={simForm.ooc_type}
                      onChange={(e) => setSimForm({ ...simForm, ooc_type: e.target.value as 'random' | 'systematic' })}
                      className="rounded border border-[#CBD5E1] bg-white px-2 py-0.5"
                    >
                      <option value="random">随机误差 (1-3s)</option>
                      <option value="systematic">系统误差 (2-2s)</option>
                    </select>
                    <label className="flex items-center gap-1">
                      <input
                        type="checkbox"
                        checked={simForm.auto_retest}
                        onChange={(e) => setSimForm({ ...simForm, auto_retest: e.target.checked })}
                      />
                      <span>自动补复测</span>
                    </label>
                    <label className="flex items-center gap-1">
                      <input
                        type="checkbox"
                        checked={simForm.exclude_ooc_from_stats}
                        onChange={(e) => setSimForm({ ...simForm, exclude_ooc_from_stats: e.target.checked })}
                      />
                      <span>失控点预标剔除</span>
                    </label>
                  </div>
                )}
              </div>

              <button
                type="button"
                onClick={() => setShowAdvanced((v) => !v)}
                className="flex items-center gap-1 text-[11px] font-medium text-[#475569] hover:text-[#111318]"
              >
                {showAdvanced ? <ChevronDown className="h-3.5 w-3.5" /> : <ChevronRight className="h-3.5 w-3.5" />}
                高级模拟参数
              </button>
            </div>

            {showAdvanced && (
              <div className="grid grid-cols-1 gap-3 border-t border-[#E2E8F0] pt-2.5 md:grid-cols-4">
              <label className="block">
                <div className="flex justify-between text-[11px]">
                  <span className="text-[#475569]">离散度 (SD 倍数)</span>
                  <strong className="tabular-nums text-[#111318]">{simForm.sd_scale.toFixed(2)}×</strong>
                </div>
                <input
                  type="range"
                  min={0.2}
                  max={1.6}
                  step={0.05}
                  value={simForm.sd_scale}
                  onChange={(e) => setSimForm({ ...simForm, sd_scale: Number(e.target.value) })}
                  className="mt-1 w-full"
                />
              </label>

              <label className="block">
                <div className="flex justify-between text-[11px]">
                  <span className="text-[#475569]">系统固定偏倚</span>
                  <strong className="tabular-nums text-[#111318]">
                    {simForm.bias_sd >= 0 ? '+' : ''}{simForm.bias_sd.toFixed(2)} SD
                  </strong>
                </div>
                <input
                  type="range"
                  min={-1.8}
                  max={1.8}
                  step={0.1}
                  value={simForm.bias_sd}
                  onChange={(e) => setSimForm({ ...simForm, bias_sd: Number(e.target.value) })}
                  className="mt-1 w-full"
                />
              </label>

              {simForm.mode === 'drift' && (
                <>
                  <label className="block">
                    <div className="flex justify-between text-[11px]">
                      <span className="text-[#475569]">漂移终点偏移</span>
                      <strong className="tabular-nums text-[#111318]">
                        {simForm.drift_total_sd >= 0 ? '+' : ''}{simForm.drift_total_sd.toFixed(1)} SD
                      </strong>
                    </div>
                    <input
                      type="range"
                      min={-2.8}
                      max={2.8}
                      step={0.2}
                      value={simForm.drift_total_sd}
                      onChange={(e) => setSimForm({ ...simForm, drift_total_sd: Number(e.target.value) })}
                      className="mt-1 w-full"
                    />
                  </label>
                  <label className="block">
                    <div className="flex justify-between text-[11px]">
                      <span className="text-[#475569]">漂移起始点</span>
                      <strong className="tabular-nums text-[#111318]">{Math.round(simForm.drift_start_ratio * 100)}%</strong>
                    </div>
                    <input
                      type="range"
                      min={0.1}
                      max={0.85}
                      step={0.05}
                      value={simForm.drift_start_ratio}
                      onChange={(e) => setSimForm({ ...simForm, drift_start_ratio: Number(e.target.value) })}
                      className="mt-1 w-full"
                    />
                  </label>
                </>
              )}

              <label className="block">
                <span className="text-[11px] text-[#475569]">小数位数</span>
                <select
                  value={simForm.precision_decimals}
                  onChange={(e) => setSimForm({ ...simForm, precision_decimals: Number(e.target.value) })}
                  className="mt-1 w-full rounded border border-[#CBD5E1] bg-white px-2 py-1"
                >
                  <option value={-1}>按 SD 自动推断</option>
                  <option value={0}>整数 (0位)</option>
                  <option value={1}>1 位小数</option>
                  <option value={2}>2 位小数</option>
                  <option value={3}>3 位小数</option>
                </select>
              </label>
              </div>
            )}

            <div className="flex flex-wrap items-center gap-4 border-t border-[#E2E8F0] pt-2 text-[11px]">
              <label className="flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={autoResolveOOC}
                  onChange={(e) => setAutoResolveOOC(e.target.checked)}
                />
                <span>同步自动闭合模拟失控事件（演练迎检闭环）</span>
              </label>
              <label className="flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={simForm.correlated_levels}
                  onChange={(e) => setSimForm({ ...simForm, correlated_levels: e.target.checked })}
                />
                <span>多水平同日同向波动（还原仪器共因）</span>
              </label>
              <label className="flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={simForm.skip_weekends}
                  onChange={(e) => setSimForm({ ...simForm, skip_weekends: e.target.checked })}
                />
                <span>仅工作日（跳过周末）</span>
              </label>
              <label className="flex items-center gap-1.5">
                <input
                  type="checkbox"
                  checked={simForm.skip_existing}
                  onChange={(e) => setSimForm({ ...simForm, skip_existing: e.target.checked })}
                />
                <span>跳过已有记录</span>
              </label>
            </div>
          </div>

          <div className="flex flex-wrap items-center justify-between gap-2">
            <input
              type="text"
              placeholder="备注标签（可选，如：模拟演练）"
              value={simForm.note}
              onChange={(e) => setSimForm({ ...simForm, note: e.target.value })}
              className="w-64 rounded border border-[#CBD5E1] px-2.5 py-1.5"
            />
            <div className="flex items-center gap-2">
              <Button variant="outline" disabled={busy} onClick={() => void runPreview()}>
                <RefreshCw className="h-3.5 w-3.5" />
                {preview ? '换一批曲线 (重新预览)' : '生成预览 (含质控图)'}
              </Button>
              {preview && preview.total_count > 0 && (
                <Button disabled={busy} onClick={() => void handleCommit()}>
                  确认写入数据库 ({preview.total_count} 条)
                </Button>
              )}
            </div>
          </div>
        </div>
      )}

      {err && <div className="mt-3 rounded bg-[#FEF2F2] px-3 py-2 text-[#B91C1C]">{err}</div>}
      {msg && (
        <div className="mt-3 flex items-center gap-1.5 rounded bg-[#F0FDF4] px-3 py-2 font-medium text-[#15803D]">
          <CheckCircle2 className="h-4 w-4" />
          {msg}
        </div>
      )}

      {/* 完整可视化预览区：质控图 + 可编辑数据明细表 */}
      {preview && (
        <div className="mt-4 space-y-3 rounded-xl border border-[#E4E7EC] bg-[#F8F9FB] p-3.5">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <div className="flex flex-wrap items-center gap-2">
              <span className="font-semibold text-[#111318] tabular-nums">
                预览总计 {preview.total_count} 条（共 {preview.chart_bundles?.length || 0} 个项目）
                {preview.skipped_existing_count > 0 && `，已跳过已有 ${preview.skipped_existing_count} 条`}
              </span>
              {preview.chart_bundles && preview.chart_bundles.length > 0 && (
                <select
                  value={activeBundle?.item.id ?? 0}
                  onChange={(e) => setSelectedPreviewItemId(Number(e.target.value))}
                  className="h-7 rounded-md border border-[#D8DCE3] bg-white px-2 text-xs"
                >
                  {preview.chart_bundles.map((b) => (
                    <option key={b.item.id} value={b.item.id}>
                      {b.item.code} · {b.item.name} ({b.records.length} 条)
                    </option>
                  ))}
                </select>
              )}
            </div>

            <div className="flex rounded-lg bg-[#ECEEF2] p-0.5">
              <button
                type="button"
                onClick={() => setPreviewViewTab('charts')}
                className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                  previewViewTab === 'charts' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'
                }`}
              >
                预览质控图
              </button>
              <button
                type="button"
                onClick={() => setPreviewViewTab('table')}
                className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                  previewViewTab === 'table' ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]' : 'text-[#667085]'
                }`}
              >
                完整数据明细 ({preview.records.length} 条，可微调)
              </button>
            </div>
          </div>

          {preview.skipped_no_lot_items && preview.skipped_no_lot_items.length > 0 && (
            <div className="rounded border border-amber-200 bg-amber-50 px-3 py-1.5 text-[11px] text-amber-800">
              以下项目因尚未配置在用质控品批号与靶值，本次已跳过：
              <strong className="ml-1">{preview.skipped_no_lot_items.join('、')}</strong>
              （请先在「仪器与项目配置」中为它们添加批号）
            </div>
          )}

          {previewViewTab === 'charts' && activeBundle && (
            <div className="rounded bg-white p-2">
              {isNumericDataType(activeBundle.item.data_type) ? (
                <LJChart records={activeBundle.records} lots={activeBundle.lots} item={activeBundle.item} height={220} />
              ) : (
                <QualTimeline item={activeBundle.item} lots={activeBundle.lots} records={activeBundle.records} />
              )}
            </div>
          )}

          {previewViewTab === 'table' && (
            <div className="max-h-80 overflow-auto rounded border border-[#E2E8F0] bg-white">
              <table className="w-full border-collapse text-left text-[11px] tabular-nums">
                <thead>
                  <tr className="border-b border-[#E2E8F0] bg-[#F8FAFC] text-[#475569]">
                    <th className="px-2.5 py-1.5">日期 / 批次</th>
                    <th className="px-2.5 py-1.5">项目</th>
                    <th className="px-2.5 py-1.5">水平 / 批号</th>
                    <th className="px-2.5 py-1.5">模拟结果 (可直接改)</th>
                    <th className="px-2.5 py-1.5">Z值</th>
                    <th className="px-2.5 py-1.5">预判状态 / 规则</th>
                    <th className="px-2.5 py-1.5 text-right">删</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[#F1F5F9]">
                  {preview.records.map((r) => (
                    <tr key={r.id} className="hover:bg-[#F8FAFC]">
                      <td className="px-2.5 py-1">
                        {r.measured_at} 批{r.batch_no}
                        {r.run_type === 'retest' && <span className="ml-1 text-[#0D9488]">[复测]</span>}
                      </td>
                      <td className="px-2.5 py-1 font-medium">{r.test_item_code}</td>
                      <td className="px-2.5 py-1">
                        {r.level_name} ({r.lot_no})
                      </td>
                      <td className="px-2.5 py-1">
                        <input
                          type="text"
                          value={r.raw_value}
                          onChange={(e) => handleEditPreviewRecord(r.id, e.target.value)}
                          className="w-20 rounded border border-[#CBD5E1] px-1.5 py-0.5 font-semibold tabular-nums"
                        />
                      </td>
                      <td className="px-2.5 py-1 text-[#475569]">{r.z_score !== null ? r.z_score.toFixed(2) : '-'}</td>
                      <td className="px-2.5 py-1">
                        <span
                          className={`rounded px-1.5 py-0.5 font-medium ${
                            r.status === 'out_of_control'
                              ? 'bg-[#FEE2E2] text-[#B91C1C]'
                              : r.status === 'warning'
                                ? 'bg-[#FEF3C7] text-[#B45309]'
                                : 'bg-[#DCFCE7] text-[#15803D]'
                          }`}
                        >
                          {r.status === 'out_of_control' ? '失控' : r.status === 'warning' ? '警告' : '在控'}
                          {r.violated_rules?.length > 0 && ` (${r.violated_rules.join(',')})`}
                        </span>
                      </td>
                      <td className="px-2.5 py-1 text-right">
                        <button type="button" onClick={() => handleDeletePreviewRecord(r.id)} className="text-[#DC2626]">
                          <Trash2 className="inline h-3.5 w-3.5" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </div>
      )}
    </div>
  );
};
