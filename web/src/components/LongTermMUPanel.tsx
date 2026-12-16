import React, { useEffect, useMemo, useState } from 'react';
import { api, isNumericDataType, type LongTermMUResponse, type TestItem } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';

interface LongTermMUPanelProps {
  instrumentId: number;
}

export const LongTermMUPanel: React.FC<LongTermMUPanelProps> = ({ instrumentId }) => {
  const [items, setItems] = useState<TestItem[]>([]);
  const [itemId, setItemId] = useState<number>(0);
  const [months, setMonths] = useState<number>(6);
  const [uCal, setUCal] = useState<number>(0);
  const [data, setData] = useState<LongTermMUResponse | null>(null);

  useEffect(() => {
    api.listItems(instrumentId > 0 ? instrumentId : undefined).then((list) => {
      const quants = list.filter((i) => isNumericDataType(i.data_type));
      setItems(quants);
      if (quants.length > 0 && !quants.some((i) => i.id === itemId)) {
        setItemId(quants[0].id);
      }
    });
  }, [instrumentId]);

  useEffect(() => {
    if (itemId <= 0) {
      setData(null);
      return;
    }
    api.v2LongTermMU(itemId, months, uCal).then(setData).catch(() => setData(null));
  }, [itemId, months, uCal]);

  const trendOption: EChartOption = useMemo(() => {
    if (!data || data.monthly_trends.length === 0) return {};
    const monthsArr = Array.from(new Set(data.monthly_trends.map((t) => t.month))).sort();
    const levels = Array.from(new Set(data.monthly_trends.map((t) => t.level_name)));
    const colors = ['#18181B', '#0F766E', '#D97706'];

    const series = levels.map((lvl, idx) => ({
      name: `${lvl} CV%`,
      type: 'line',
      smooth: false,
      lineStyle: { color: colors[idx % colors.length], width: 2 },
      itemStyle: { color: colors[idx % colors.length] },
      data: monthsArr.map((m) => {
        const hit = data.monthly_trends.find((t) => t.month === m && t.level_name === lvl);
        return hit?.cv_percent ?? null;
      }),
    }));

    return {
      animation: false,
      grid: { left: 46, right: 20, top: 32, bottom: 28 },
      legend: { top: 4, textStyle: { fontSize: 11, color: '#475467' } },
      tooltip: { trigger: 'axis', backgroundColor: 'rgba(24,24,27,0.95)', textStyle: { color: '#F4F4F5', fontSize: 11 } },
      xAxis: { type: 'category', data: monthsArr, axisLabel: { fontSize: 10, color: '#667085' } },
      yAxis: {
        type: 'value',
        name: 'CV%',
        nameTextStyle: { fontSize: 10, color: '#667085' },
        axisLabel: { fontSize: 10, color: '#667085', formatter: '{value}%' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      series,
    };
  }, [data]);

  if (items.length === 0) return null;

  return (
    <div className="space-y-4 rounded-xl border border-[#E4E7EC] bg-white p-4 text-xs shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div>
          <div className="font-semibold text-[#111318]">ISO/TS 20914 长期测量不确定度 (MU) 与跨月精密度趋势</div>
          <div className="mt-0.5 text-[11px] text-[#667085]">
            基于 ≥6 个月跨批号/操作员长期室内精密度 uRw 合成校准品不确定度 uCal (k=2)
          </div>
        </div>
        <div className="flex flex-wrap items-center gap-2">
          <select
            value={itemId}
            onChange={(e) => setItemId(Number(e.target.value))}
            className="h-8 rounded-lg border border-[#D8DCE3] bg-white px-2.5 text-xs"
          >
            {items.map((it) => (
              <option key={it.id} value={it.id}>
                {it.code} · {it.name}
              </option>
            ))}
          </select>
          <select
            value={months}
            onChange={(e) => setMonths(Number(e.target.value))}
            className="h-8 rounded-lg border border-[#D8DCE3] bg-white px-2 text-xs tabular-nums"
          >
            <option value={6}>近 6 个月</option>
            <option value={12}>近 12 个月</option>
          </select>
          <label className="flex items-center gap-1">
            <span className="text-[#475467]">uCal(%):</span>
            <input
              type="number"
              step="0.1"
              min={0}
              value={uCal}
              onChange={(e) => setUCal(Number(e.target.value) || 0)}
              className="h-8 w-16 rounded-lg border border-[#D8DCE3] px-2 text-xs tabular-nums"
            />
          </label>
        </div>
      </div>

      {data && data.levels.length > 0 && (
        <div className="overflow-x-auto rounded-lg border border-[#E4E7EC]">
          <table className="w-full border-collapse text-left tabular-nums">
            <thead>
              <tr className="border-b border-[#E4E7EC] bg-[#F8F9FB] text-[#475467]">
                <th className="px-3 py-2">质控水平 / 批号</th>
                <th className="px-3 py-2 text-right">覆盖月数 / 次数</th>
                <th className="px-3 py-2 text-right">uRw (%)</th>
                <th className="px-3 py-2 text-right">uBias (%)</th>
                <th className="px-3 py-2 text-right">uCal (%)</th>
                <th className="px-3 py-2 text-right">合成 uc (%)</th>
                <th className="px-3 py-2 text-right">扩展不确定度 U (k=2)</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-[#F1F3F6]">
              {data.levels.map((lv) => (
                <tr key={lv.qc_lot_id}>
                  <td className="px-3 py-2 font-medium text-[#111318]">
                    {lv.level_name} ({lv.lot_no})
                  </td>
                  <td className="px-3 py-2 text-right">
                    {lv.months_covered} 月 / {lv.valid_count} 次
                  </td>
                  <td className="px-3 py-2 text-right">{lv.u_rw_percent.toFixed(2)}%</td>
                  <td className="px-3 py-2 text-right">{lv.u_bias_percent.toFixed(2)}%</td>
                  <td className="px-3 py-2 text-right">{lv.u_cal_percent.toFixed(2)}%</td>
                  <td className="px-3 py-2 text-right">{lv.combined_u.toFixed(2)}%</td>
                  <td className="px-3 py-2 text-right font-semibold text-[#111318]">±{lv.expanded_u.toFixed(2)}%</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      )}

      {data && data.monthly_trends.length > 0 && <EChart option={trendOption} style={{ height: 220 }} />}
    </div>
  );
};
