import React, { useMemo, useState } from 'react';
import type { QCLot, QCRecord } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';

interface YoudenChartProps {
  lots: QCLot[];
  records: QCRecord[];
}

export const YoudenChart: React.FC<YoudenChartProps> = ({ lots, records }) => {
  const uniqueLevels = useMemo(() => {
    const map = new Map<string, QCLot>();
    lots.forEach((l) => {
      if (!map.has(l.level_name)) map.set(l.level_name, l);
    });
    return Array.from(map.values()).sort((a, b) => a.level_order - b.level_order);
  }, [lots]);

  const [xLevel, setXLevel] = useState<string>(uniqueLevels[0]?.level_name || '');
  const [yLevel, setYLevel] = useState<string>(uniqueLevels[1]?.level_name || '');

  const effX = uniqueLevels.some((l) => l.level_name === xLevel) ? xLevel : uniqueLevels[0]?.level_name || '';
  const effY = uniqueLevels.some((l) => l.level_name === yLevel) ? yLevel : uniqueLevels[1]?.level_name || '';

  const pairs = useMemo(() => {
    if (!effX || !effY || effX === effY) return [];
    const lotLevelMap = new Map<number, string>();
    lots.forEach((l) => lotLevelMap.set(l.id, l.level_name));

    const bucket = new Map<string, { date: string; batch: number; x?: QCRecord; y?: QCRecord }>();
    records.forEach((r) => {
      if (r.excluded_from_stats || r.z_score == null) return;
      const lvl = lotLevelMap.get(r.qc_lot_id);
      if (lvl !== effX && lvl !== effY) return;
      const key = `${r.measured_at}|${r.batch_no}`;
      const cur = bucket.get(key) || { date: r.measured_at, batch: r.batch_no };
      if (lvl === effX) cur.x = r;
      if (lvl === effY) cur.y = r;
      bucket.set(key, cur);
    });

    return Array.from(bucket.values())
      .filter((p) => p.x?.z_score != null && p.y?.z_score != null)
      .map((p) => ({
        date: p.date,
        batch: p.batch,
        xz: Number((p.x!.z_score!).toFixed(2)),
        yz: Number((p.y!.z_score!).toFixed(2)),
        xRaw: p.x!.raw_value,
        yRaw: p.y!.raw_value,
        ooc: p.x!.status === 'out_of_control' || p.y!.status === 'out_of_control',
      }));
  }, [lots, records, effX, effY]);

  if (uniqueLevels.length < 2) {
    return (
      <div className="rounded-lg border border-dashed border-[#D8DCE3] p-8 text-center text-xs text-[#667085]">
        Youden 双水平散点图至少需要 2 个质控水平（如水平1与水平2）。
      </div>
    );
  }

  const option: EChartOption = {
    grid: { left: 52, right: 24, top: 24, bottom: 44 },
    tooltip: {
      trigger: 'item',
      formatter: (params: unknown) => {
        const p = params as { data?: { date: string; batch: number; xz: number; yz: number; xRaw: string; yRaw: string } };
        if (!p.data) return '';
        return `${p.data.date} (第${p.data.batch}批)<br/>${effX}: ${p.data.xRaw} (Z=${p.data.xz})<br/>${effY}: ${p.data.yRaw} (Z=${p.data.yz})`;
      },
    },
    xAxis: {
      type: 'value',
      name: `${effX} (Z)`,
      nameLocation: 'middle',
      nameGap: 26,
      min: -4,
      max: 4,
      splitLine: { lineStyle: { color: '#F1F3F6' } },
    },
    yAxis: {
      type: 'value',
      name: `${effY} (Z)`,
      min: -4,
      max: 4,
      splitLine: { lineStyle: { color: '#F1F3F6' } },
    },
    series: [
      {
        type: 'scatter',
        symbolSize: 8,
        data: pairs.map((p) => ({
          value: [p.xz, p.yz],
          ...p,
          itemStyle: { color: p.ooc ? '#DC2626' : '#18181B' },
        })),
        markLine: {
          silent: true,
          symbol: 'none',
          lineStyle: { type: 'dashed', width: 1, color: '#CBD5E1' },
          data: [
            { xAxis: 0 },
            { yAxis: 0 },
            { xAxis: 2, lineStyle: { color: '#F59E0B' } },
            { xAxis: -2, lineStyle: { color: '#F59E0B' } },
            { yAxis: 2, lineStyle: { color: '#F59E0B' } },
            { yAxis: -2, lineStyle: { color: '#F59E0B' } },
            [
              { coord: [-3.8, -3.8], lineStyle: { color: '#94A3B8', type: 'dotted' } },
              { coord: [3.8, 3.8] },
            ],
          ],
        },
      },
    ],
  };

  return (
    <div className="space-y-2">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-2">
          <span className="text-[#475467]">X 轴：</span>
          <select value={effX} onChange={(e) => setXLevel(e.target.value)} className="rounded border border-[#D8DCE3] px-2 py-1">
            {uniqueLevels.map((l) => (
              <option key={l.level_name} value={l.level_name}>{l.level_name}</option>
            ))}
          </select>
          <span className="text-[#475467]">Y 轴：</span>
          <select value={effY} onChange={(e) => setYLevel(e.target.value)} className="rounded border border-[#D8DCE3] px-2 py-1">
            {uniqueLevels.map((l) => (
              <option key={l.level_name} value={l.level_name}>{l.level_name}</option>
            ))}
          </select>
          <span className="text-[#667085] tabular-nums">共配对 {pairs.length} 组</span>
        </div>
        <span className="text-[11px] text-[#667085]">
          沿 45° 对角线同向偏离多为系统误差；分散于二/四象限或单轴偏离多为随机误差
        </span>
      </div>
      <EChart option={option} style={{ height: 340, width: '100%' }} />
    </div>
  );
};
