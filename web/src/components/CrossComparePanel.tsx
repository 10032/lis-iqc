import React, { useEffect, useMemo, useState } from 'react';
import { api, type CrossCompareResult } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';

interface CrossComparePanelProps {
  initialCode?: string;
  startDate: string;
  endDate: string;
}

const INST_COLORS = ['#18181B', '#0F766E', '#D97706', '#6366F1', '#DC2626'];

export const CrossComparePanel: React.FC<CrossComparePanelProps> = ({ initialCode, startDate, endDate }) => {
  const [code, setCode] = useState(initialCode || '');
  const [data, setData] = useState<CrossCompareResult | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    if (initialCode) setCode(initialCode);
  }, [initialCode]);

  useEffect(() => {
    setLoading(true);
    api
      .v2CrossCompare({ code: code || undefined, start_date: startDate, end_date: endDate })
      .then((res) => {
        setData(res);
        if (!code && res.code) setCode(res.code);
      })
      .finally(() => setLoading(false));
  }, [code, startDate, endDate]);

  const option: EChartOption = useMemo(() => {
    if (!data || data.instruments.length === 0) return {};
    const dateSet = new Set<string>();
    for (const inst of data.instruments) {
      for (const r of inst.records) {
        if (r.z_score !== null && !r.excluded_from_stats) dateSet.add(r.measured_at);
      }
    }
    const dates = Array.from(dateSet).sort();
    const series = data.instruments.map((inst, idx) => {
      // 按测定日期取该仪器所有有效记录的平均 Z-Score，直观反映仪器间系统漂移差异
      const byDate = new Map<string, number[]>();
      for (const r of inst.records) {
        if (r.z_score !== null && !r.excluded_from_stats) {
          const arr = byDate.get(r.measured_at) || [];
          arr.push(r.z_score);
          byDate.set(r.measured_at, arr);
        }
      }
      const color = INST_COLORS[idx % INST_COLORS.length];
      return {
        name: inst.instrument_name,
        type: 'line',
        smooth: false,
        connectNulls: true,
        lineStyle: { color, width: 2 },
        itemStyle: { color },
        data: dates.map((d) => {
          const arr = byDate.get(d);
          if (!arr || arr.length === 0) return null;
          return Number((arr.reduce((a, b) => a + b, 0) / arr.length).toFixed(3));
        }),
      };
    });

    return {
      animation: false,
      grid: { left: 48, right: 20, top: 34, bottom: 32 },
      legend: { top: 4, textStyle: { fontSize: 11, color: '#475467' } },
      tooltip: {
        trigger: 'axis',
        backgroundColor: 'rgba(24,24,27,0.95)',
        textStyle: { color: '#F4F4F5', fontSize: 11 },
      },
      xAxis: {
        type: 'category',
        data: dates.map((d) => d.slice(5)),
        axisLabel: { fontSize: 10, color: '#667085' },
      },
      yAxis: {
        type: 'value',
        name: '日均 Z-Score (SD)',
        nameTextStyle: { fontSize: 10, color: '#667085' },
        min: -3.5,
        max: 3.5,
        axisLabel: { fontSize: 10, color: '#667085' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      series,
    };
  }, [data]);

  if (loading && !data) {
    return <div className="py-10 text-center text-xs text-[#667085]">正在汇总跨仪器比对数据...</div>;
  }

  if (!data || data.available_codes.length === 0) {
    return (
      <div className="rounded-xl border border-dashed border-[#D8DCE3] bg-[#F8F9FB] p-8 text-center text-xs text-[#667085]">
        暂无跨多台仪器的同名项目代码（当两台及以上仪器均开展同一代码项目如 GLU、ALT 时可在此同屏比对）。
      </div>
    );
  }

  return (
    <div className="space-y-4">
      <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
        <div className="flex items-center gap-2">
          <span className="font-medium text-[#475467]">比对项目代码：</span>
          <select
            value={code}
            onChange={(e) => setCode(e.target.value)}
            className="h-8 rounded-lg border border-[#D8DCE3] bg-white px-2.5 text-xs font-medium"
          >
            {data.available_codes.map((c) => (
              <option key={c} value={c}>
                {c}
              </option>
            ))}
          </select>
        </div>
        <span className="text-[11px] text-[#667085]">展示同项目在各在用仪器上的日均 Z-Score 偏移走势与统计对比</span>
      </div>

      <EChart option={option} style={{ height: 280 }} />

      <div className="overflow-x-auto rounded-xl border border-[#E4E7EC]">
        <table className="w-full border-collapse text-left text-xs tabular-nums">
          <thead>
            <tr className="border-b border-[#E4E7EC] bg-[#F8F9FB] text-[#475467]">
              <th className="px-3 py-2">仪器</th>
              <th className="px-3 py-2">质控水平 / 批号</th>
              <th className="px-3 py-2 text-right">有效数</th>
              <th className="px-3 py-2 text-right">靶值 ± SD</th>
              <th className="px-3 py-2 text-right">实测均值</th>
              <th className="px-3 py-2 text-right">CV%</th>
              <th className="px-3 py-2 text-right">偏倚 Bias%</th>
              <th className="px-3 py-2 text-right">σ 水平</th>
            </tr>
          </thead>
          <tbody className="divide-y divide-[#F1F3F6]">
            {data.instruments.flatMap((inst) =>
              inst.lot_stats.map((st) => (
                <tr key={`${inst.instrument_id}-${st.qc_lot_id}`} className="hover:bg-[#F8F9FB]">
                  <td className="px-3 py-2 font-medium text-[#111318]">{inst.instrument_name}</td>
                  <td className="px-3 py-2">
                    {st.level_name} ({st.lot_no})
                  </td>
                  <td className="px-3 py-2 text-right">{st.valid_count}</td>
                  <td className="px-3 py-2 text-right text-[#667085]">
                    {st.target_mean} ± {st.target_sd}
                  </td>
                  <td className="px-3 py-2 text-right font-semibold">{st.mean ?? '-'}</td>
                  <td className="px-3 py-2 text-right">{st.cv_percent !== null ? `${st.cv_percent}%` : '-'}</td>
                  <td className="px-3 py-2 text-right">{st.bias_percent !== null ? `${st.bias_percent}%` : '-'}</td>
                  <td className="px-3 py-2 text-right font-semibold">{st.sigma !== null ? st.sigma.toFixed(2) : '-'}</td>
                </tr>
              )),
            )}
          </tbody>
        </table>
      </div>
    </div>
  );
};
