import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { StateBox, useOp, UtcRangePicker } from '../components/Common';
import { selectionParts } from '../api';
import type { ChartSeries, ViewProps } from './types';

// Lazy: chart libraries load only when the Chart view is opened (05).
const CandleCanvas = lazy(() => import('../components/CandleCanvas'));
const HeatmapCanvas = lazy(() => import('../components/HeatmapCanvas'));

interface ChartData { series: ChartSeries[]; raster: string }

export function ChartView({ cfg, sel, patch }: ViewProps) {
  const [period, setPeriod] = useState(20);
  const [showHeatmap, setShowHeatmap] = useState(false);
  const q = useOp<ChartData>(cfg, sel, 'chart_get', {
    snapshotId: sel.snapshotId, seriesIds: sel.seriesId ? [sel.seriesId] : [],
    ...selectionParts(sel), pointBudget: 200,
  }, Boolean(sel.seriesId && sel.snapshotId));
  // Indicator uses the same service (04); no client-side recomputation.
  const ind = useOp<{ indicators: { points: { time: string; value: string | null; reason?: string }[] }[] }>(
    cfg, sel, 'indicator_get', {
      snapshotId: sel.snapshotId, seriesIds: sel.seriesId ? [sel.seriesId] : [],
      ...selectionParts(sel), indicatorId: 'sma', indicatorVersion: 1,
      parameters: { period },
    }, Boolean(sel.seriesId && sel.snapshotId));
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <UtcRangePicker start={sel.rangeStart} end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => patch({ rangeStart, rangeEnd })} />
      <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
        <label className="md-label">Raster
          <select aria-label="raster" value={sel.raster} onChange={(e) => patch({ raster: e.target.value })}>
            <option value="PT1M">PT1M</option><option value="PT5M">PT5M</option><option value="PT1H">PT1H</option>
          </select>
        </label>
        <label className="md-label">SMA
          <input aria-label="sma-period" type="number" min={2} max={500} value={period}
            onChange={(e) => setPeriod(Math.max(2, Math.min(500, Number(e.target.value) || 20)))} style={{ width: 64 }} />
        </label>
        <button className="md-btn" onClick={() => setShowHeatmap((v) => !v)}>Verteilungs-Heatmap</button>
      </div>
      <StateBox query={q} empty={!q.data?.series.length} />
      {q.data?.series[0] && (
        <Suspense fallback={<div className="md-label">Chartmodul laden …</div>}>
          <CandleCanvas series={q.data.series[0]} sma={ind.data?.indicators[0]?.points ?? []} />
        </Suspense>
      )}
      {showHeatmap && (
        <Suspense fallback={<div className="md-label">Heatmapmodul laden …</div>}>
          <HeatmapCanvas rows={(q.data?.series[0]?.points ?? []).slice(0, 200)} />
        </Suspense>
      )}
      <div className="md-label">Chartbefunde zusätzlich als Tabelle (Barrierefreiheit): {(q.data?.series[0]?.gapMask.length ?? 0)} Lücken ·
        {(q.data?.series[0]?.partialMask.length ?? 0)} Teilbuckets · {(q.data?.series[0]?.provisionalMask.length ?? 0)} vorläufig ·
        Raster {q.data?.raster ?? sel.raster}. TradingView Lightweight Charts · Apache-2.0.</div>
      <table className="md-table tabular">
        <thead><tr><th>UTC</th><th>Open</th><th>High</th><th>Low</th><th>Close</th><th>Volume</th></tr></thead>
        <tbody>{(q.data?.series[0]?.points ?? []).slice(0, 20).map((p) => (
          <tr key={p.time}><td>{p.time}</td><td>{p.open ?? '—'}</td><td>{p.high ?? '—'}</td><td>{p.low ?? '—'}</td><td>{p.close ?? '—'}</td><td>{p.volume ?? '—'}</td></tr>
        ))}</tbody>
      </table>
    </div>
  );
}

// 150 ms zoom debounce + abort older request (05), cleanup on unmount.
export function useDebouncedZoom(fn: () => void, ms = 150) {
  const ref = useRef<number | null>(null);
  useEffect(() => {
    ref.current = window.setTimeout(fn, ms);
    return () => { if (ref.current !== null) window.clearTimeout(ref.current); };
  }, [fn, ms]);
}
