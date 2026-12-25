import { useEffect, useRef } from 'react';
import * as echarts from 'echarts/core';
import { HeatmapChart } from 'echarts/charts';
import { GridComponent, TooltipComponent } from 'echarts/components';
import { CanvasRenderer } from 'echarts/renderers';

echarts.use([HeatmapChart, GridComponent, TooltipComponent, CanvasRenderer]);

// Modular ECharts only for statistical heatmaps (05), lazy-loaded.
export default function HeatmapCanvas({ rows }: { rows: { time: string; close?: string; volume?: string }[] }) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const chart = echarts.init(el, undefined, { renderer: 'canvas' });
    const data = rows.map((r, i) => [i, 0, Number(r.volume ?? 0)]);
    chart.setOption({
      backgroundColor: 'transparent',
      xAxis: { type: 'category', data: rows.map((_, i) => String(i)) },
      yAxis: { type: 'category', data: ['Volumen'] },
      visualMap: { min: 0, max: Math.max(1, ...data.map((d) => d[2] ?? 0)), show: false, inRange: { color: ['#1d2227', '#2dd4bf'] } },
      series: [{ type: 'heatmap', data }],
    });
    const ro = new ResizeObserver(() => chart.resize());
    ro.observe(el);
    return () => { ro.disconnect(); chart.dispose(); };
  }, [rows]);
  return <div ref={host} style={{ width: '100%', height: 180 }} role="img" aria-label="Volumen-Heatmap" />;
}
