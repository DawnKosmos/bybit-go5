import { useState } from 'react';
import { DataTable, StateBox, useOp, UtcRangePicker } from '../components/Common';
import { SnapshotPicker } from '../components/SnapshotPicker';
import { ContextHelp } from '../components/ContextHelp';
import { selectionParts, call } from '../api';
import type { QualityRow, ViewProps } from './types';

interface QualData { rows: QualityRow[] }

const metricHelp: Readonly<Record<string, { label: string; text: string }>> = {
  'slot-coverage': {
    label: 'Abdeckung',
    text: 'Anteil der erwarteten Zeitpunkte, für die eine Beobachtung vorliegt. Wenn die erwartete Anzahl nicht belegbar ist, bleibt der Anteil offen.',
  },
  'field-missing': {
    label: 'Fehlende Feldwerte',
    text: 'Anteil der Datensätze, in denen das ausgewertete Feld fehlt oder leer übermittelt wurde. Eine eingetragene Null ist ein vorhandener Wert.',
  },
  'price-p50': {
    label: 'Preis-p50',
    text: '50. Perzentil der vorhandenen Schlusskurse im gewählten Zeitraum. Dazu werden die Werte sortiert und der Rang bei 50 Prozent aufgerundet. Bei gerader Anzahl verwendet die Berechnung den unteren mittleren Wert.',
  },
};

// Analyse und Metadaten (05): metric definition beside value,
// compare two series, save recipe and small aggregate export.
export function AnalysisView({ cfg, sel, patch }: ViewProps) {
  const [metrics, setMetrics] = useState<string[]>(['slot-coverage', 'field-missing']);
  const [compare, setCompare] = useState(false);
  const [msg, setMsg] = useState('');
  // WHY explicit range/timeAxis instead of selectionParts (Befund B4):
  // selectionParts also carries `raster`, which profile_get/compare_get
  // reject as unknown field (operations.go analysisBase has no raster —
  // only chart_get/indicator_get take it). Sending it made every
  // analysis fail with INVALID_INPUT in the browser.
  const params = {
    snapshotId: sel.snapshotId,
    seriesIds: compare ? [sel.seriesId, 'series_2'] : (sel.seriesId ? [sel.seriesId] : []),
    range: { start: sel.rangeStart, end: sel.rangeEnd }, timeAxis: sel.timeAxis,
    metricIds: metrics, groupBy: 'series',
  };
  const q = useOp<QualData>(cfg, sel, compare ? 'compare_get' : 'profile_get', params, Boolean(sel.seriesId));
  const saveRecipe = async () => {
    setMsg('');
    try {
      const pv = await call<{ planId: string; planHash: string }>(cfg, 'recipe_preview', {
        snapshotIds: [sel.snapshotId], analysisOperation: 'profile', parameters: params,
      });
      const sv = await call<{ recipeId: string; version: number }>(cfg, 'recipe_save', {
        planId: pv.planId, planHash: pv.planHash, expectedVersion: 1, idempotencyKey: `ui_${pv.planId}`,
      });
      setMsg(`Rezept ${sv.recipeId} v${sv.version} gespeichert`);
    } catch (e) { setMsg(e instanceof Error ? e.message : String(e)); }
  };
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <SnapshotPicker cfg={cfg} sel={sel} patch={patch} />
      <UtcRangePicker start={sel.rangeStart} end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => patch({ rangeStart, rangeEnd })} />
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        {(['slot-coverage', 'price-p50'] as const).map((id) => {
          const help = metricHelp[id]!;
          return <div key={id} className="md-context-row">
            <label><input type="checkbox" checked={metrics.includes(id)} onChange={(e) =>
              setMetrics(e.target.checked ? [...metrics, id] : metrics.filter((metric) => metric !== id))} /> {help.label}</label>
            <ContextHelp topic={help.label}>{help.text}</ContextHelp>
          </div>;
        })}
        <label><input type="checkbox" checked={compare} onChange={(e) => setCompare(e.target.checked)} /> Vergleich A/B</label>
        {/* WHY disabled without snapshot: recipe_preview answered
            "snapshot not found:" for the empty id (Befund B4) — the
            picker above is the handoff; until a stand exists the
            action must stay visibly locked, not fail silently. */}
        <button className="md-btn" disabled={!sel.snapshotId} onClick={saveRecipe}>Rezept speichern</button>
        {msg && <span className="md-warn">{msg}</span>}
      </div>
      <StateBox query={q} empty={!q.data?.rows.length} />
      <DataTable<QualityRow> rows={q.data?.rows ?? []} columns={[
        { key: 'series', header: 'Serie', render: (r) => r.seriesId },
        { key: 'metric', header: 'Metrik', render: (r) => {
          const help = Object.hasOwn(metricHelp, r.metricId) ? metricHelp[r.metricId] : undefined;
          return <span className="md-context-row">
            <span title={`Version ${r.metricVersion}`}>{help?.label ?? r.metricId}</span>
            {help && <ContextHelp topic={help.label}>{help.text}</ContextHelp>}
          </span>;
        } },
        { key: 'value', header: 'Wert', render: (r) => r.value ?? 'null' },
        { key: 'unit', header: 'Einheit', render: (r) => r.unit },
        { key: 'reason', header: 'Grund', render: (r) => r.reason ?? '—', width: 260 },
      ]} />
    </div>
  );
}

interface CurateData { planId: string; planHash: string; rowsOut: number; qualityDecision: string; report: { steps: { step: number; type: string; affected: number; excluded: number }[] } }

// Kuration und Dataset (05): ordered steps, preview before/after,
// separate export window and explicit publication.
export function CurationView({ cfg, sel, patch }: ViewProps) {
  const [preview, setPreview] = useState<CurateData | null>(null);
  const [msg, setMsg] = useState('');
  const runPreview = async () => {
    setMsg(''); setPreview(null);
    try {
      const res = await call<CurateData>(cfg, 'curate_preview', {
        snapshotIds: [sel.snapshotId],
        recipe: {
          version: 1, seriesIds: [sel.seriesId], range: selectionParts(sel).range,
          timeAxis: sel.timeAxis, steps: [{ type: 'project', fieldIds: ['open', 'high', 'low', 'close', 'volume'] }],
        },
      });
      setPreview(res);
    } catch (e) { setMsg(e instanceof Error ? e.message : String(e)); }
  };
  const publish = async () => {
    if (!preview) return;
    setMsg('');
    try {
      const j = await call<{ state: string }>(cfg, 'curate_start', {
        planId: preview.planId, planHash: preview.planHash, idempotencyKey: `cur_${preview.planId}`,
      });
      setMsg(`Publikation: ${j.state}`);
    } catch (e) { setMsg(e instanceof Error ? e.message : String(e)); }
  };
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <SnapshotPicker cfg={cfg} sel={sel} patch={patch} />
      <UtcRangePicker start={sel.rangeStart} end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => { setPreview(null); patch({ rangeStart, rangeEnd }); }} />
      <div style={{ display: 'flex', gap: 8 }}>
        <button className="md-btn" disabled={!sel.snapshotId} onClick={runPreview}>Vorschau</button>
        <button className="md-btn" disabled={!preview || preview.qualityDecision !== 'pass'} onClick={publish}>Explizit publizieren</button>
        {msg && <span className="md-warn">{msg}</span>}
      </div>
      {preview && (
        <div style={{ display: 'grid', gap: 6 }}>
          <div className="md-label">Zeilen {preview.rowsOut} · Qualität {preview.qualityDecision}</div>
          <DataTable<{ step: number; type: string; affected: number; excluded: number }>
            rows={preview.report.steps} columns={[
              { key: 'step', header: '#', render: (r) => r.step, width: 60 },
              { key: 'type', header: 'Schritt', render: (r) => r.type },
              { key: 'affected', header: 'Betroffen', render: (r) => r.affected },
              { key: 'excluded', header: 'Ausgeschlossen', render: (r) => r.excluded },
            ]} />
        </div>
      )}
    </div>
  );
}
