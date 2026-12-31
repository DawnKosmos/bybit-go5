import { useEffect, useRef } from 'react';
import { createChart, ColorType, CandlestickSeries, HistogramSeries, LineSeries, type UTCTimestamp } from 'lightweight-charts';
import type { ChartSeries } from '../views/types';

interface SMA { time: string; value: string | null }

// Lightweight Charts (Apache-2.0, TradingView attribution shown in view).
// WHY effect cleanup: chart.remove() on unmount prevents leaked canvas
// instances across mount/unmount cycles (05).
export default function CandleCanvas({ series, sma }: { series: ChartSeries; sma: SMA[] }) {
  const host = useRef<HTMLDivElement>(null);
  useEffect(() => {
    const el = host.current;
    if (!el) return;
    const chart = createChart(el, {
      height: 320, width: el.clientWidth || 640,
      layout: { background: { type: ColorType.Solid, color: '#1d2227' }, textColor: '#e8edf0' },
      grid: { vertLines: { color: '#323940' }, horzLines: { color: '#323940' } },
      timeScale: { timeVisible: true, secondsVisible: false },
      rightPriceScale: { borderColor: '#323940' },
    });
    const candles = chart.addSeries(CandlestickSeries);
    candles.setData(series.points.filter((p) => p.open && p.high && p.low && p.close).map((p) => ({
      time: Math.floor(Date.parse(p.time) / 1000) as UTCTimestamp,
      open: Number(p.open), high: Number(p.high), low: Number(p.low), close: Number(p.close),
    })));
    const volumes = chart.addSeries(HistogramSeries, { priceFormat: { type: 'volume' }, priceScaleId: '' });
    volumes.priceScale().applyOptions({ scaleMargins: { top: 0.82, bottom: 0 } });
    volumes.setData(series.points.filter((p) => p.volume).map((p) => ({
      time: Math.floor(Date.parse(p.time) / 1000) as UTCTimestamp,
      value: Number(p.volume), color: '#2dd4bf88',
    })));
    const line = chart.addSeries(LineSeries, { color: '#f0b429', lineWidth: 1 });
    line.setData(sma.filter((p) => p.value !== null).map((p) => ({
      time: Math.floor(Date.parse(p.time) / 1000) as UTCTimestamp, value: Number(p.value),
    })));
    const onResize = () => chart.applyOptions({ width: el.clientWidth || 640 });
    const ro = new ResizeObserver(onResize);
    ro.observe(el);
    return () => { ro.disconnect(); chart.remove(); };
  }, [series, sma]);
  return <div ref={host} style={{ width: '100%', minHeight: 320 }} role="img" aria-label="Kerzen-, Volumen- und SMA-Chart" />;
}
