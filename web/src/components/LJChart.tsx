import React, { useMemo, useState } from 'react';
import type { LevelEWMA, QCEvent, QCLot, QCRecord, TestItem } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';

interface LJChartProps {
  records: QCRecord[];
  lots: QCLot[];
  item?: TestItem;
  events?: QCEvent[];
  ewmaLevels?: LevelEWMA[];
  highlightRecordIds?: number[];
  height?: number;
  compact?: boolean;
  onSelectRecord?: (rec: QCRecord) => void;
}

const LEVEL_COLORS = ['#18181B', '#0F766E', '#6366F1'];

interface LevelStatsSummary {
  validCount: number;
  mean: number | null;
  sd: number | null;
  cv: number | null;
  bias: number | null;
  sigma: number | null;
  cvPass: boolean | null;
  inControlRate: number;
}

export function calcSummary(records: QCRecord[], activeLot?: QCLot, item?: TestItem): LevelStatsSummary {
  const valid = records.filter((r) => !r.excluded_from_stats);
  const vals = valid.map((r) => r.numeric_value).filter((v): v is number => v !== null);
  const inCtrl = valid.filter((r) => r.status !== 'out_of_control').length;
  const rate = valid.length > 0 ? (inCtrl / valid.length) * 100 : 100;

  let mean: number | null = null;
  let sd: number | null = null;
  let cv: number | null = null;
  let bias: number | null = null;
  let sigma: number | null = null;
  let cvPass: boolean | null = null;

  if (vals.length > 0) {
    mean = vals.reduce((a, b) => a + b, 0) / vals.length;
    if (activeLot && activeLot.target_mean !== 0) {
      bias = ((mean - activeLot.target_mean) / Math.abs(activeLot.target_mean)) * 100;
    }
    if (vals.length >= 2) {
      const sq = vals.reduce((acc, v) => acc + (v - mean!) ** 2, 0);
      sd = Math.sqrt(sq / (vals.length - 1));
      if (Math.abs(mean) > 1e-9) {
        cv = (sd / Math.abs(mean)) * 100;
        if (item && item.allowed_cv > 0) cvPass = cv <= item.allowed_cv;
        if (item && item.tea_percent > 0 && cv > 0) {
          sigma = (item.tea_percent - Math.abs(bias ?? 0)) / cv;
        }
      }
    }
  }
  return { validCount: valid.length, mean, sd, cv, bias, sigma, cvPass, inControlRate: rate };
}

export const LJChart: React.FC<LJChartProps> = ({
  records,
  lots,
  item,
  events = [],
  ewmaLevels = [],
  highlightRecordIds = [],
  height = 280,
  compact = false,
  onSelectRecord,
}) => {
  const [viewMode, setViewMode] = useState<'split' | 'overlay'>(compact ? 'overlay' : 'split');
  const [showValues, setShowValues] = useState(false);
  const [showEWMA, setShowEWMA] = useState(false);
  const [showActualMean, setShowActualMean] = useState(false);

  const levelBuckets = useMemo(() => {
    const lotMap = new Map<number, QCLot>();
    for (const l of lots) lotMap.set(l.id, l);

    const byName = new Map<
      string,
      { levelOrder: number; levelName: string; color: string; lots: QCLot[]; activeLot?: QCLot; records: QCRecord[] }
    >();

    let seq = 0;
    for (const l of lots) {
      const key = l.level_name || `水平${l.level_order || 1}`;
      if (!byName.has(key)) {
        byName.set(key, {
          levelOrder: seq++,
          levelName: key,
          color: LEVEL_COLORS[byName.size % LEVEL_COLORS.length],
          lots: [],
          records: [],
        });
      }
      const b = byName.get(key)!;
      b.lots.push(l);
      if (l.active) b.activeLot = l;
    }

    for (const r of records) {
      const l = lotMap.get(r.qc_lot_id);
      const key = l?.level_name || r.level_name || '水平1';
      if (!byName.has(key)) {
        byName.set(key, {
          levelOrder: seq++,
          levelName: key,
          color: LEVEL_COLORS[byName.size % LEVEL_COLORS.length],
          lots: l ? [l] : [],
          activeLot: l,
          records: [],
        });
      }
      byName.get(key)!.records.push(r);
    }

    return Array.from(byName.values())
      .filter((b) => b.records.length > 0)
      .sort((a, b) => a.levelOrder - b.levelOrder);
  }, [records, lots]);

  if (records.length === 0) {
    return (
      <div className="flex h-44 items-center justify-center rounded-xl border border-dashed border-[#D8DCE3] bg-[#F8F9FB] text-xs text-[#667085]">
        当前筛选区间暂无定量质控数据
      </div>
    );
  }

  return (
    <div className="space-y-3">
      {!compact && (
        <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
          <div className="flex items-center gap-1 rounded-lg bg-[#ECEEF2] p-1">
            <button
              type="button"
              onClick={() => setViewMode('split')}
              className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                viewMode === 'split'
                  ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]'
                  : 'text-[#667085] hover:text-[#111318]'
              }`}
            >
              分水平独立图 (双Y轴)
            </button>
            <button
              type="button"
              onClick={() => setViewMode('overlay')}
              className={`rounded-md px-2.5 py-1 font-medium transition-colors ${
                viewMode === 'overlay'
                  ? 'bg-white text-[#111318] shadow-[0_1px_2px_rgba(0,0,0,0.06)]'
                  : 'text-[#667085] hover:text-[#111318]'
              }`}
            >
              多水平叠加图
            </button>
          </div>

          <div className="flex flex-wrap items-center gap-3 text-[#475467]">
            <label className="flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={showValues} onChange={(e) => setShowValues(e.target.checked)} />
              <span>显示点位数值</span>
            </label>
            <label className="flex cursor-pointer items-center gap-1.5">
              <input type="checkbox" checked={showActualMean} onChange={(e) => setShowActualMean(e.target.checked)} />
              <span>叠加实测均值线</span>
            </label>
            {ewmaLevels.length > 0 && (
              <label className="flex cursor-pointer items-center gap-1.5">
                <input type="checkbox" checked={showEWMA} onChange={(e) => setShowEWMA(e.target.checked)} />
                <span>EWMA 早期漂移副图</span>
              </label>
            )}
            <span className="inline-flex items-center gap-1">
              <span className="inline-block h-2.5 w-2.5 rotate-45 border-2 border-[#0F766E] bg-white" /> 复测点
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full border-2 border-red-600 bg-white" /> 失控
            </span>
            <span className="inline-flex items-center gap-1">
              <span className="h-2.5 w-2.5 rounded-full border-2 border-amber-500 bg-white" /> 警告
            </span>
          </div>
        </div>
      )}

      {viewMode === 'split' ? (
        <div className="space-y-3">
          {levelBuckets.map((b) => {
            const hasNumeric = b.records.some((r) => r.z_score !== null);
            const lot = b.activeLot || b.lots[b.lots.length - 1];
            if (!hasNumeric && (lot?.target_sd ?? 0) <= 0) {
              return (
                <div
                  key={b.levelOrder}
                  className="rounded-xl border border-[#E4E7EC] bg-[#F8FAFC] px-3.5 py-2 text-xs text-[#475467]"
                >
                  <strong className="text-[#111318]">{b.levelName}</strong>
                  {lot ? ` · 批号 ${lot.lot_no}` : ''}：非数值对照（共 {b.records.length} 条记录，详见下方明细）
                </div>
              );
            }
            return (
              <EChartsLJCanvas
                key={b.levelOrder}
                title={`${b.levelName}${b.activeLot ? ` · 批号 ${b.activeLot.lot_no}` : ''}`}
                records={b.records}
                lots={b.lots}
                activeLot={lot}
                item={item}
                events={events}
                highlightRecordIds={highlightRecordIds}
                height={height}
                compact={compact}
                showValues={showValues}
                showActualMean={showActualMean}
                dualAxis
                onSelectRecord={onSelectRecord}
              />
            );
          })}
        </div>
      ) : (
        <EChartsLJCanvas
          title="多水平叠加 L-J 质控图 (Z 分数)"
          records={records}
          lots={lots}
          item={item}
          events={events}
          highlightRecordIds={highlightRecordIds}
          height={height}
          compact={compact}
          showValues={showValues}
          showActualMean={showActualMean}
          dualAxis={false}
          onSelectRecord={onSelectRecord}
        />
      )}

      {!compact && showEWMA && ewmaLevels.length > 0 && <EWMASubChart levels={ewmaLevels} />}
    </div>
  );
};

interface CanvasProps {
  title: string;
  records: QCRecord[];
  lots: QCLot[];
  activeLot?: QCLot;
  item?: TestItem;
  events: QCEvent[];
  highlightRecordIds: number[];
  height: number;
  compact: boolean;
  showValues: boolean;
  showActualMean: boolean;
  dualAxis: boolean;
  onSelectRecord?: (rec: QCRecord) => void;
}

const EChartsLJCanvas: React.FC<CanvasProps> = ({
  title,
  records,
  lots,
  activeLot,
  item,
  events,
  highlightRecordIds,
  height,
  compact,
  showValues,
  showActualMean,
  dualAxis,
  onSelectRecord,
}) => {
  const summary = useMemo(() => calcSummary(records, activeLot, item), [records, activeLot, item]);
  const hlSet = useMemo(() => new Set(highlightRecordIds), [highlightRecordIds]);

  const { option, recordByKey } = useMemo(() => {
    const sorted = [...records].sort((a, b) => {
      if (a.measured_at !== b.measured_at) return a.measured_at.localeCompare(b.measured_at);
      if (a.batch_no !== b.batch_no) return a.batch_no - b.batch_no;
      return a.id - b.id;
    });

    const xKeys: string[] = [];
    const xSet = new Set<string>();
    for (const r of sorted) {
      const k = `${r.measured_at.slice(5)} #${r.batch_no}`;
      if (!xSet.has(k)) {
        xSet.add(k);
        xKeys.push(k);
      }
    }

    const lotMap = new Map<number, QCLot>();
    for (const l of lots) lotMap.set(l.id, l);

    const byLevel = new Map<string, { color: string; pts: (QCRecord | null)[] }>();
    const lotChangeLabels: string[] = [];
    const prevLot = new Map<string, number>();

    for (const r of sorted) {
      const lot = lotMap.get(r.qc_lot_id);
      const lvl = lot?.level_name || r.level_name || '水平1';
      if (!byLevel.has(lvl)) {
        byLevel.set(lvl, {
          color: LEVEL_COLORS[byLevel.size % LEVEL_COLORS.length],
          pts: new Array(xKeys.length).fill(null),
        });
      }
      const xIdx = xKeys.indexOf(`${r.measured_at.slice(5)} #${r.batch_no}`);
      byLevel.get(lvl)!.pts[xIdx] = r;
      if (prevLot.has(lvl) && prevLot.get(lvl) !== r.qc_lot_id) {
        lotChangeLabels.push(xKeys[xIdx]);
      }
      prevLot.set(lvl, r.qc_lot_id);
    }

    const recMap = new Map<number, QCRecord>();
    for (const r of sorted) recMap.set(r.id, r);

    const markLineData: Record<string, unknown>[] = [
      { yAxis: 0, lineStyle: { color: '#18181B', width: 1.3, type: 'solid' }, label: { show: false } },
      { yAxis: 1, lineStyle: { color: '#CBD5E1', width: 1, type: 'dotted' }, label: { show: false } },
      { yAxis: -1, lineStyle: { color: '#CBD5E1', width: 1, type: 'dotted' }, label: { show: false } },
      { yAxis: 2, lineStyle: { color: '#F59E0B', width: 1, opacity: 0.65, type: 'dashed' }, label: { show: false } },
      { yAxis: -2, lineStyle: { color: '#F59E0B', width: 1, opacity: 0.65, type: 'dashed' }, label: { show: false } },
      { yAxis: 3, lineStyle: { color: '#EF4444', width: 1, opacity: 0.7, type: 'dashed' }, label: { show: false } },
      { yAxis: -3, lineStyle: { color: '#EF4444', width: 1, opacity: 0.7, type: 'dashed' }, label: { show: false } },
    ];

    for (const chg of lotChangeLabels) {
      markLineData.push({
        xAxis: chg,
        lineStyle: { color: '#18181B', width: 1.2, type: 'dashed', opacity: 0.55 },
        label: { formatter: '换批号', fontSize: 9, color: '#18181B', position: 'insideStartTop' },
      });
    }
    for (const ev of events) {
      const k = xKeys.find((x) => x.startsWith(ev.event_date.slice(5)));
      if (k) {
        markLineData.push({
          xAxis: k,
          lineStyle: { color: '#6366F1', width: 1.1, type: 'dotted' },
          label: { formatter: ev.event_type, fontSize: 9, color: '#4338CA', position: 'insideEndTop' },
        });
      }
    }
    if (showActualMean) {
      const validZs = sorted.filter((r) => !r.excluded_from_stats && r.z_score !== null).map((r) => r.z_score as number);
      if (validZs.length >= 2) {
        const meanZ = validZs.reduce((a, b) => a + b, 0) / validZs.length;
        markLineData.push({
          yAxis: Number(meanZ.toFixed(3)),
          lineStyle: { color: '#7C3AED', width: 1.4, type: 'dashed' },
          label: {
            formatter: `实测均值 ${meanZ >= 0 ? '+' : ''}${meanZ.toFixed(2)}SD`,
            fontSize: 9,
            color: '#6D28D9',
            position: 'insideEndTop',
          },
        });
      }
    }

    const series: Record<string, unknown>[] = Array.from(byLevel.entries()).map(([lvl, g], idx) => ({
      name: lvl,
      type: 'line',
      smooth: false,
      connectNulls: true,
      lineStyle: { color: g.color, width: 1.8 },
      itemStyle: { color: g.color },
      symbolSize: 7,
      label: {
        show: showValues,
        position: 'top',
        fontSize: 9,
        color: '#475467',
        formatter: (p: { data?: { rec?: QCRecord } }) => p.data?.rec?.raw_value ?? '',
      },
      data: g.pts.map((rec) => {
        if (!rec || rec.z_score === null) return null;
        const isOOC = rec.status === 'out_of_control';
        const isWarn = rec.status === 'warning';
        const isHL = hlSet.has(rec.id);
        const clampedZ = Math.max(-4, Math.min(4, rec.z_score));
        return {
          value: clampedZ,
          rec,
          symbol: rec.run_type === 'retest' ? 'diamond' : 'circle',
          symbolSize: isHL ? 11 : isOOC ? 9 : 7,
          itemStyle: {
            color: rec.excluded_from_stats ? '#F8FAFC' : isOOC ? '#DC2626' : '#FFFFFF',
            borderColor: isHL ? '#111318' : isOOC ? '#DC2626' : isWarn ? '#D97706' : g.color,
            borderWidth: isHL ? 3 : 2,
          },
        };
      }),
      ...(idx === 0
        ? {
            markLine: { silent: true, symbol: ['none', 'none'], data: markLineData },
            markArea: {
              silent: true,
              data: [
                [{ yAxis: -1 }, { yAxis: 1, itemStyle: { color: 'rgba(248,250,252,0.85)' } }],
                [{ yAxis: 2 }, { yAxis: 3, itemStyle: { color: 'rgba(255,251,235,0.55)' } }],
                [{ yAxis: -3 }, { yAxis: -2, itemStyle: { color: 'rgba(255,251,235,0.55)' } }],
                [{ yAxis: 3 }, { yAxis: 4, itemStyle: { color: 'rgba(254,242,242,0.55)' } }],
                [{ yAxis: -4 }, { yAxis: -3, itemStyle: { color: 'rgba(254,242,242,0.55)' } }],
              ],
            },
          }
        : {}),
    }));

    // 高亮违规证据点连线（可解释性关键特征）
    if (highlightRecordIds.length >= 2) {
      const hlPts = sorted
        .filter((r) => hlSet.has(r.id) && r.z_score !== null)
        .map((r) => [
          `${r.measured_at.slice(5)} #${r.batch_no}`,
          Math.max(-4, Math.min(4, r.z_score!)),
        ]);
      if (hlPts.length >= 2) {
        series.push({
          name: '规则证据连线',
          type: 'line',
          data: hlPts,
          lineStyle: { color: '#DC2626', width: 2.5, type: 'dashed' },
          symbol: 'circle',
          symbolSize: 11,
          itemStyle: { color: '#DC2626', borderColor: '#FFFFFF', borderWidth: 2 },
          z: 10,
        });
      }
    }

    const opt: EChartOption = {
      animation: false,
      grid: {
        left: 46,
        right: dualAxis && activeLot ? 54 : 18,
        top: 18,
        bottom: !compact && xKeys.length > 18 ? 46 : 26,
      },
      tooltip: {
        trigger: 'axis',
        backgroundColor: 'rgba(24, 24, 27, 0.95)',
        borderColor: 'rgba(255, 255, 255, 0.12)',
        borderWidth: 1,
        textStyle: { color: '#F4F4F5', fontSize: 11 },
        formatter: (params: unknown) => {
          const list = Array.isArray(params) ? params : [params];
          const first = list[0] as { data?: { rec?: QCRecord }; axisValueLabel?: string } | undefined;
          const lines: string[] = [];
          if (first?.axisValueLabel) {
            lines.push(`<div style="font-weight:600;margin-bottom:3px">${first.axisValueLabel}</div>`);
          }
          for (const p of list as { seriesName?: string; data?: { rec?: QCRecord } }[]) {
            const r = p.data?.rec;
            if (!r) continue;
            const rules = r.violated_rules?.length ? ` <span style="color:#F87171">[${r.violated_rules.join(',')}]</span>` : '';
            const excl = r.excluded_from_stats ? ' <span style="color:#A1A1AA">(已剔除)</span>' : '';
            lines.push(
              `<div>${p.seriesName}: <b>${r.raw_value}</b> · Z=${r.z_score?.toFixed(2)}${rules}${excl}</div>`,
            );
          }
          return lines.join('');
        },
      },
      toolbox: compact
        ? undefined
        : {
            right: 8,
            top: -4,
            itemSize: 12,
            feature: {
              saveAsImage: { title: '保存图片', pixelRatio: 2 },
            },
          },
      xAxis: {
        type: 'category',
        data: xKeys,
        axisLine: { lineStyle: { color: '#E4E7EC' } },
        axisLabel: { color: '#667085', fontSize: 10 },
      },
      yAxis: [
        {
          type: 'value',
          min: -4,
          max: 4,
          interval: 1,
          axisLine: { show: false },
          splitLine: { show: false },
          axisLabel: {
            color: (val?: string) => (Number(val) === 0 ? '#111318' : Math.abs(Number(val)) === 3 ? '#B91C1C' : '#667085'),
            fontWeight: (val?: string) => (Number(val) === 0 ? 'bold' : 'normal'),
            fontSize: 10,
            formatter: (v: number) => (v === 0 ? 'Mean' : v === 4 || v === -4 ? '' : `${v > 0 ? '+' : ''}${v}SD`),
          },
        },
        ...(dualAxis && activeLot
          ? [
              {
                type: 'value',
                min: -4,
                max: 4,
                interval: 1,
                axisLine: { show: false },
                splitLine: { show: false },
                axisLabel: {
                  color: '#475467',
                  fontSize: 10,
                  formatter: (v: number) =>
                    v === 4 || v === -4 ? '' : (activeLot.target_mean + v * activeLot.target_sd).toFixed(2),
                },
              },
            ]
          : []),
      ],
      dataZoom:
        !compact && xKeys.length > 18
          ? [{ type: 'inside' }, { type: 'slider', height: 14, bottom: 4 }]
          : undefined,
      series,
    };

    return { option: opt, recordByKey: recMap };
  }, [records, lots, activeLot, events, compact, showValues, showActualMean, dualAxis, hlSet, highlightRecordIds.length]);

  return (
    <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="mb-1.5 flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-semibold text-[#111318]">{title}</span>
          {dualAxis && activeLot && (
            <div className="flex flex-wrap items-center gap-1.5 tabular-nums text-[11px]">
              <span className="rounded-full bg-[#F1F3F6] px-2 py-0.5 text-[#344054]">N={summary.validCount}</span>
              {summary.mean !== null && (
                <span className="rounded-full bg-[#F1F3F6] px-2 py-0.5 text-[#344054]">均值 {summary.mean.toFixed(2)}</span>
              )}
              {summary.sd !== null && (
                <span className="rounded-full bg-[#F1F3F6] px-2 py-0.5 text-[#344054]">SD {summary.sd.toFixed(3)}</span>
              )}
              {summary.cv !== null && (
                <span
                  className={`rounded-full px-2 py-0.5 font-medium ${
                    summary.cvPass === false
                      ? 'bg-red-50 text-red-700'
                      : summary.cvPass === true
                        ? 'bg-emerald-50 text-emerald-700'
                        : 'bg-[#F1F3F6] text-[#344054]'
                  }`}
                >
                  CV {summary.cv.toFixed(2)}%{summary.cvPass === true ? ' ✓' : summary.cvPass === false ? ' ✗' : ''}
                </span>
              )}
              {summary.sigma !== null && (
                <span className="rounded-full bg-zinc-900 px-2 py-0.5 font-medium text-white">
                  σ={summary.sigma.toFixed(2)}
                </span>
              )}
              <span className="rounded-full bg-emerald-50 px-2 py-0.5 text-emerald-700">
                在控率 {summary.inControlRate.toFixed(1)}%
              </span>
            </div>
          )}
        </div>
      </div>

      <EChart
        option={option}
        renderer="svg"
        style={{ height: `${height}px`, width: '100%' }}
        onClick={(params) => {
          const data = params.data as { rec?: QCRecord } | undefined;
          if (data?.rec && onSelectRecord) {
            const full = recordByKey.get(data.rec.id) || data.rec;
            onSelectRecord(full);
          }
        }}
      />
    </div>
  );
};

const EWMASubChart: React.FC<{ levels: LevelEWMA[] }> = ({ levels }) => {
  const option: EChartOption = useMemo(() => {
    const first = levels[0];
    const xData = first ? first.points.map((p) => `${p.measured_at.slice(5)} #${p.batch_no}`) : [];
    const ucl = first ? first.points.map((p) => p.ucl) : [];
    const lcl = first ? first.points.map((p) => p.lcl) : [];

    return {
      animation: false,
      grid: { left: 46, right: 20, top: 24, bottom: 26 },
      tooltip: {
        trigger: 'axis',
        backgroundColor: 'rgba(24, 24, 27, 0.95)',
        borderColor: 'rgba(255, 255, 255, 0.12)',
        textStyle: { color: '#F4F4F5', fontSize: 11 },
      },
      legend: { top: 0, right: 12, textStyle: { fontSize: 10, color: '#667085' } },
      xAxis: { type: 'category', data: xData, axisLabel: { fontSize: 10, color: '#667085' } },
      yAxis: {
        type: 'value',
        axisLabel: { fontSize: 10, color: '#667085' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      series: [
        {
          name: 'UCL (+LσE)',
          type: 'line',
          data: ucl,
          symbol: 'none',
          lineStyle: { color: '#DC2626', width: 1, type: 'dashed' },
        },
        {
          name: 'LCL (-LσE)',
          type: 'line',
          data: lcl,
          symbol: 'none',
          lineStyle: { color: '#DC2626', width: 1, type: 'dashed' },
        },
        ...levels.map((lv, idx) => ({
          name: `${lv.level_name} EWMA`,
          type: 'line',
          data: lv.points.map((p) => ({
            value: p.ewma,
            itemStyle: p.alert ? { color: '#DC2626' } : undefined,
          })),
          symbolSize: 5,
          lineStyle: { color: LEVEL_COLORS[idx % LEVEL_COLORS.length], width: 1.6 },
          itemStyle: { color: LEVEL_COLORS[idx % LEVEL_COLORS.length] },
        })),
      ],
    };
  }, [levels]);

  return (
    <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="mb-1 flex items-center justify-between text-xs">
        <span className="font-semibold text-[#111318]">EWMA 早期均值漂移监控副图（λ=0.2, L=2.7）</span>
        <span className="text-[11px] text-[#667085]">仅用于 1–1.5SD 缓慢漂移预警，不参与常规失控判定</span>
      </div>
      <EChart option={option} renderer="svg" style={{ height: '185px', width: '100%' }} />
    </div>
  );
};
