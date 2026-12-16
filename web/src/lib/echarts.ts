import React, { useEffect, useRef } from 'react';
import * as echarts from 'echarts/core';
import { LineChart, ScatterChart } from 'echarts/charts';
import {
  DataZoomComponent,
  GridComponent,
  LegendComponent,
  MarkAreaComponent,
  MarkLineComponent,
  ToolboxComponent,
  TooltipComponent,
} from 'echarts/components';
import { CanvasRenderer, SVGRenderer } from 'echarts/renderers';
import type { EChartsCoreOption } from 'echarts/core';

echarts.use([
  LineChart,
  ScatterChart,
  GridComponent,
  TooltipComponent,
  MarkLineComponent,
  MarkAreaComponent,
  DataZoomComponent,
  ToolboxComponent,
  LegendComponent,
  SVGRenderer,
  CanvasRenderer,
]);

export type EChartOption = EChartsCoreOption;

interface EChartProps {
  option: EChartOption;
  className?: string;
  style?: React.CSSProperties;
  renderer?: 'svg' | 'canvas';
  onClick?: (params: Record<string, unknown>) => void;
}

export const EChart: React.FC<EChartProps> = ({
  option,
  className,
  style,
  renderer = 'svg',
  onClick,
}) => {
  const containerRef = useRef<HTMLDivElement | null>(null);
  const instanceRef = useRef<echarts.ECharts | null>(null);
  const onClickRef = useRef(onClick);
  onClickRef.current = onClick;

  useEffect(() => {
    const el = containerRef.current;
    if (!el) return;
    const chart = echarts.init(el, undefined, { renderer });
    instanceRef.current = chart;

    chart.on('click', (params) => {
      onClickRef.current?.(params as unknown as Record<string, unknown>);
    });

    const ro = new ResizeObserver(() => {
      chart.resize();
    });
    ro.observe(el);

    return () => {
      ro.disconnect();
      chart.dispose();
      instanceRef.current = null;
    };
  }, [renderer]);

  useEffect(() => {
    instanceRef.current?.setOption(option, { notMerge: true });
  }, [option]);

  return React.createElement('div', { ref: containerRef, className, style });
};
