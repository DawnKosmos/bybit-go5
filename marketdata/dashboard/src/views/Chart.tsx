import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { StateBox, useOp, UtcRangePicker } from '../components/Common';
import { SnapshotPicker } from '../components/SnapshotPicker';
import { selectionParts } from '../api';
import { ContextHelp } from '../components/ContextHelp';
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
      {/* WHY picker here too (Befund B3): chart queries require a
          snapshotId; without the handoff the chart stayed empty. */}
      <SnapshotPicker cfg={cfg} sel={sel} patch={patch} />
      <UtcRangePicker start={sel.rangeStart} end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => patch({ rangeStart, rangeEnd })} />
      <div className="md-chart-tools">
        <div className="md-context-row">
          <label className="md-label">Zeitraster{' '}
            <select aria-label="raster" value={sel.raster} onChange={(e) => patch({ raster: e.target.value })}>
              <option value="PT1M">1 Minute</option><option value="PT5M">5 Minuten</option><option value="PT1H">1 Stunde</option>
            </select>
          </label>
          <ContextHelp topic="Zeitraster">Das Raster bestimmt, wie viel Zeit ein Datenpunkt im Chart umfasst.
            Die SMA-Periode zählt Punkte in diesem Raster. Ein Rasterwechsel ändert deshalb den Zeitraum, über den die SMA mittelt.</ContextHelp>
        </div>
        <div className="md-context-row">
          <strong>SMA</strong>
          <ContextHelp topic="SMA · Einfacher gleitender Durchschnitt">Die SMA bildet den gleich gewichteten Durchschnitt der letzten Schlusskurse.
            Sie glättet kurzfristige Ausschläge und folgt Kursänderungen mit Verzögerung.
            Nach einer Lücke oder einem ungültigen Schlusskurs baut sich das Berechnungsfenster erneut auf.</ContextHelp>
          <label className="md-label">Periode{' '}
            <input aria-label="sma-period" type="number" min={2} max={500} step={1} value={period}
              onChange={(e) => setPeriod(Math.max(2, Math.min(500, Math.trunc(Number(e.target.value)) || 20)))} style={{ width: 64 }} />
          </label>
          <ContextHelp topic="SMA-Periode">Anzahl aufeinanderfolgender, abgeschlossener Rasterpunkte, die in den Durchschnitt eingehen.
            Möglich sind 2 bis 500. Beispiel: 20 Punkte im 5-Minuten-Raster entsprechen 100 Minuten.
            Kleinere Werte reagieren schneller, größere glätten stärker.</ContextHelp>
        </div>
        <div className="md-context-row">
          <button className="md-btn" onClick={() => setShowHeatmap((v) => !v)}>Verteilungs-Heatmap</button>
          <ContextHelp topic="Verteilungs-Heatmap">Zeigt das Volumen je angezeigtem Chartpunkt als Farbzelle. Die Ansicht umfasst bis zu 200 Punkte in Chartreihenfolge.</ContextHelp>
        </div>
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
