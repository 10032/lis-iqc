import React, { useMemo } from 'react';
import type { RiskDesignResult } from '../api/client';
import { EChart, type EChartOption } from '../lib/echarts';
import { Badge } from './ui/badge';

interface PowerCurveChartProps {
  data: RiskDesignResult;
}

export const PowerCurveChart: React.FC<PowerCurveChartProps> = ({ data }) => {
  const option: EChartOption = useMemo(
    () => ({
      animation: false,
      grid: { left: 50, right: 24, top: 24, bottom: 42 },
      tooltip: {
        trigger: 'axis',
        backgroundColor: 'rgba(24, 24, 27, 0.95)',
        borderColor: 'rgba(255, 255, 255, 0.12)',
        textStyle: { color: '#F4F4F5', fontSize: 11 },
        formatter: (params: unknown) => {
          const list = Array.isArray(params) ? params : [params];
          const p = list[0] as { data?: [number, number] } | undefined;
          if (!p?.data) return '';
          return `ΔSE = <b>${p.data[0]} SD</b><br/>检出概率 Ped = <b>${(p.data[1] * 100).toFixed(1)}%</b>`;
        },
      },
      xAxis: {
        name: '系统误差偏移 ΔSE (SD)',
        nameLocation: 'middle',
        nameGap: 25,
        type: 'value',
        min: 0,
        max: 5,
        axisLabel: { fontSize: 10, color: '#667085' },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      yAxis: {
        name: '误差检出概率 (Ped)',
        type: 'value',
        min: 0,
        max: 1,
        axisLabel: { fontSize: 10, color: '#667085', formatter: (v: number) => `${Math.round(v * 100)}%` },
        splitLine: { lineStyle: { color: '#F1F3F6' } },
      },
      series: [
        {
          name: '功效曲线 Ped',
          type: 'line',
          smooth: true,
          lineStyle: { color: '#18181B', width: 2 },
          itemStyle: { color: '#18181B' },
          symbolSize: 6,
          data: data.power_curve.points.map((pt) => [pt.delta_se, pt.ped]),
          markLine: {
            silent: true,
            symbol: ['none', 'none'],
            data: [
              {
                xAxis: data.critical_se,
                lineStyle: { color: '#DC2626', width: 1.3, type: 'dashed' },
                label: { formatter: `关键误差 ΔSEc=${data.critical_se}`, fontSize: 10, color: '#DC2626' },
              },
              {
                yAxis: 0.9,
                lineStyle: { color: '#15803D', width: 1, type: 'dotted' },
                label: { formatter: '90% 检出线', fontSize: 9.5, color: '#15803D' },
              },
            ],
          },
        },
      ],
    }),
    [data],
  );

  return (
    <div className="space-y-4">
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5">
          <div className="text-[11px] text-[#667085]">实测/参考 σ 与评级</div>
          <div className="mt-1 flex items-center gap-2 tabular-nums">
            <span className="text-xl font-semibold text-[#111318]">{data.sigma.toFixed(2)}σ</span>
            <Badge variant={data.sigma >= 5 ? 'success' : data.sigma >= 4 ? 'secondary' : 'destructive'}>
              {data.sigma_recommendation.grade}
            </Badge>
          </div>
        </div>
        <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5">
          <div className="text-[11px] text-[#667085]">假失控率 Pfr / 关键 Ped</div>
          <div className="mt-1 text-xl font-semibold tabular-nums text-[#111318]">
            {(data.pfr * 100).toFixed(1)}% <span className="text-xs font-normal text-[#667085]">/ {(data.ped_at_critical_se * 100).toFixed(1)}%</span>
          </div>
        </div>
        <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5">
          <div className="text-[11px] text-[#667085]">最大允许批长度 (Run Size)</div>
          <div className="mt-1 text-xl font-semibold tabular-nums text-[#111318]">
            {data.recommended_run_size} <span className="text-xs font-normal text-[#667085]">份标本/批</span>
          </div>
        </div>
        <div className="rounded-xl border border-[#E4E7EC] bg-white p-3.5">
          <div className="text-[11px] text-[#667085]">建议每日质控频次</div>
          <div className="mt-1 text-xl font-semibold tabular-nums text-[#111318]">
            {data.daily_qc_frequency} <span className="text-xs font-normal text-[#667085]">次/天</span>
          </div>
        </div>
      </div>

      <div className="rounded-xl border border-[#E4E7EC] bg-white p-4 shadow-[0_1px_2px_rgba(15,23,42,0.04)]">
        <div className="mb-2 flex flex-wrap items-center justify-between gap-2 text-xs">
          <div>
            <span className="font-semibold text-[#111318]">CLSI C24-Ed4 蒙特卡洛功效曲线（{data.power_curve.trials} 次模拟）</span>
            <p className="mt-0.5 text-[11px] text-[#667085]">{data.strategy_summary}</p>
          </div>
          <div className="flex flex-wrap gap-1">
            {data.sigma_recommendation.recommended_rules.map((r) => (
              <Badge key={r} variant="default">
                {r}
              </Badge>
            ))}
          </div>
        </div>
        <EChart option={option} renderer="svg" style={{ height: '270px', width: '100%' }} />
      </div>
    </div>
  );
};
