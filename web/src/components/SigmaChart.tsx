import React, { useMemo } from 'react';
import { isNumericDataType, type LotStats } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';

interface SigmaChartProps {
  rows: (LotStats & { instrument_name?: string })[];
}

export const SigmaChart: React.FC<SigmaChartProps> = ({ rows }) => {
  const pts = useMemo(
    () =>
      rows
        .filter((r) => isNumericDataType(r.data_type) && r.tea_percent > 0 && r.cv_percent !== null && r.bias_percent !== null)
        .map((r) => ({
          row: r,
          x: Math.min(50, Math.max(0, ((r.cv_percent as number) / r.tea_percent) * 100)),
          y: Math.min(100, Math.max(0, (Math.abs(r.bias_percent as number) / r.tea_percent) * 100)),
        })),
    [rows],
  );

  const option: EChartOption = useMemo(() => {
    const sigmaLines = [
      { s: 6, label: '6σ (世界级)', color: '#15803D' },
      { s: 5, label: '5σ (优秀)', color: '#0F766E' },
      { s: 4, label: '4σ (良好)', color: '#18181B' },
      { s: 3, label: '3σ (临界)', color: '#D97706' },
    ];

    return {
      animation: false,
      grid: { left: 54, right: 24, top: 24, bottom: 44 },
      tooltip: {
        backgroundColor: 'rgba(24, 24, 27, 0.95)',
        borderColor: 'rgba(255, 255, 255, 0.12)',
        textStyle: { color: '#F4F4F5', fontSize: 11 },
        formatter: (params: unknown) => {
          const p = params as { data?: { row?: LotStats } };
          const r = p.data?.row;
          if (!r) return '';
          return `<div><b>${r.test_item_code} · ${r.test_item_name} (${r.level_name})</b></div><div>CV%: ${r.cv_percent}% | Bias%: ${r.bias_percent}% | TEa: ${r.tea_percent}%</div><div><b>σ = ${r.sigma?.toFixed(2)}</b></div>`;
        },
      },
      xAxis: {
        name: '不精密度 (CV% / TEa%)',
        nameLocation: 'middle',
        nameGap: 26,
        type: 'value',
        min: 0,
        max: 50,
        axisLabel: { fontSize: 10, color: '#667085', formatter: '{value}%' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      yAxis: {
        name: '偏倚 (|Bias%| / TEa%)',
        nameLocation: 'middle',
        nameGap: 38,
        type: 'value',
        min: 0,
        max: 100,
        axisLabel: { fontSize: 10, color: '#667085', formatter: '{value}%' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      series: [
        ...sigmaLines.map((sl) => {
          const xEnd = Math.min(50, 100 / sl.s);
          const yAtEnd = Math.max(0, 100 - sl.s * xEnd);
          return {
            name: sl.label,
            type: 'line',
            symbol: 'none',
            silent: true,
            lineStyle: { color: sl.color, width: 1.3, type: 'dashed', opacity: 0.8 },
            data: [
              [0, 100],
              [xEnd, yAtEnd],
            ],
            endLabel: { show: true, formatter: sl.label, fontSize: 9.5, color: sl.color },
          };
        }),
        {
          type: 'scatter',
          symbolSize: 9,
          label: {
            show: true,
            position: 'right',
            fontSize: 9.5,
            color: '#475467',
            formatter: (p: { data?: { row?: LotStats } }) =>
              p.data?.row ? `${p.data.row.test_item_code}(${p.data.row.level_name})` : '',
          },
          data: pts.map((pt) => {
            const sig = pt.row.sigma ?? 0;
            const color = sig >= 6 ? '#15803D' : sig >= 4 ? '#18181B' : sig >= 3 ? '#D97706' : '#DC2626';
            return {
              value: [pt.x, pt.y],
              row: pt.row,
              itemStyle: { color: '#FFFFFF', borderColor: color, borderWidth: 2 },
            };
          }),
        },
      ],
    };
  }, [pts]);

  const counts = useMemo(() => {
    let s6 = 0, s4 = 0, s3 = 0, low = 0;
    for (const p of pts) {
      const sig = p.row.sigma ?? 0;
      if (sig >= 6) s6++;
      else if (sig >= 4) s4++;
      else if (sig >= 3) s3++;
      else low++;
    }
    return { s6, s4, s3, low };
  }, [pts]);

  if (pts.length === 0) {
    return (
      <div className="flex h-48 items-center justify-center rounded-xl border border-dashed border-[#D8DCE3] bg-[#F8F9FB] text-xs text-[#667085]">
        当前区间暂无配置 TEa% 的定量项目（请在项目配置中填写 TEa% 后查看西格玛性能分布图）
      </div>
    );
  }

  return (
    <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
        <span className="font-semibold text-[#111318]">标准化西格玛（σ）方法决策图 (Normalized OPSpecs)</span>
        <div className="flex flex-wrap items-center gap-2 text-[11px] tabular-nums">
          <span className="rounded bg-emerald-50 px-2 py-0.5 font-medium text-emerald-700">≥6σ 优秀 {counts.s6}</span>
          <span className="rounded bg-zinc-100 px-2 py-0.5 font-medium text-zinc-800">4~6σ 良好 {counts.s4}</span>
          <span className="rounded bg-amber-50 px-2 py-0.5 font-medium text-amber-700">3~4σ 临界 {counts.s3}</span>
          <span className="rounded bg-red-50 px-2 py-0.5 font-medium text-red-700">&lt;3σ 待改进 {counts.low}</span>
        </div>
      </div>
      <div className="max-w-[700px]">
        <EChart option={option} renderer="svg" style={{ height: '320px', width: '100%' }} />
      </div>
    </div>
  );
};
