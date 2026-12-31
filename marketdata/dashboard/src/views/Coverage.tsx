import { useState } from 'react';
import { DataTable, StateBox, useOp, UtcRangePicker } from '../components/Common';
import { call } from '../api';
import type { JobRow, ViewProps } from './types';

interface CoverageData {
  items: { seriesId: string; window: { start: string; end: string }; gaps: { start: string; end: string }[];
    evidenceIds: string[]; local: boolean; remoteStatus: string }[];
}
interface PlanData { planId: string; planHash: string; estimatedBytes?: number; warnings?: string[]; series?: unknown[] }

// Abdeckung und Abruf (05): two tracks (source/stock), hatching for
// unchecked, plan with savings/requests/exclusions, separate modes.
export function CoverageView({ cfg, sel, patch }: ViewProps) {
  // WHY no selectionParts here: coverage_get/fetch_plan schemas accept
  // only seriesIds+range+discoveryVersion(+mode/budget); timeAxis/raster
  // are rejected as unknown fields (verified live 2026-12-29). Those two
  // fields belong to the analysis ops (chart/indicator), not coverage.
  const range = { start: sel.rangeStart, end: sel.rangeEnd };
  const cov = useOp<CoverageData>(cfg, sel, 'coverage_get', {
    seriesIds: sel.seriesId ? [sel.seriesId] : [], discoveryVersion: 'local', range,
  }, Boolean(sel.seriesId));
  const [mode, setMode] = useState<'history' | 'backfill' | 'live'>('history');
  const [plan, setPlan] = useState<PlanData | null>(null);
  const [err, setErr] = useState<string>('');
  const makePlan = async () => {
    setErr(''); setPlan(null);
    try {
      const res = await call<PlanData>(cfg, 'fetch_plan', {
        seriesIds: [sel.seriesId], range, discoveryVersion: 'local',
        mode, budget: { maxRequests: 100, maxBytes: 536870912 },
      });
      setPlan(res);
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)); }
  };
  const start = async () => {
    if (!plan) return;
    setErr('');
    try {
      await call(cfg, 'fetch_start', { planId: plan.planId, planHash: plan.planHash, idempotencyKey: `ui_${plan.planId}` });
    } catch (e) { setErr(e instanceof Error ? e.message : String(e)); }
  };
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <UtcRangePicker start={sel.rangeStart} end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => { setPlan(null); patch({ rangeStart, rangeEnd }); }} />
      <div style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
        <span className="md-label">Modus</span>
        <select aria-label="mode" value={mode} onChange={(e) => { setMode(e.target.value as typeof mode); setPlan(null); }}>
          <option value="history">Historie</option>
          <option value="backfill">Backfill</option>
          <option value="live">Live (separat freizugeben)</option>
        </select>
        <button className="md-btn" disabled={!sel.seriesId} onClick={makePlan}>Plan vorschauen</button>
        <button className="md-btn" disabled={!plan} onClick={start}>Start</button>
        {err && <span className="md-err" role="alert">{err}</span>}
      </div>
      <StateBox query={cov} empty={!cov.data?.items.length} />
      <div className="md-hatch" style={{ height: 18, border: '1px solid var(--line)' }} title="Schraffur: ungeprüft" />
      {(cov.data?.items ?? []).map((it) => (
        <div key={it.seriesId} style={{ display: 'grid', gap: 4 }}>
          <div><span className="md-label">Quelle</span> · {it.seriesId} · Remote {it.remoteStatus}</div>
          <div style={{ border: '1px solid var(--active)', padding: 4 }}><span className="md-label">Bestand</span> · {it.evidenceIds.length} Belege · {it.gaps.length} Lücken</div>
        </div>
      ))}
      {plan && <div className="md-warn">Plan {plan.planId} · Schätzung {plan.estimatedBytes ?? '—'} Bytes · {(plan.warnings ?? []).join('; ')}</div>}
    </div>
  );
}

// Jobs (05): phases, checkpoints, budget, pause/resume/cancel only in
// valid states; polling only while visible active jobs exist.
export function JobsView({ cfg, sel }: ViewProps) {
  const jobs = useOp<{ items: JobRow[] }>(cfg, sel, 'jobs_list', {}, true);
  const [actionErr, setActionErr] = useState('');
  const control = async (op: string, j: JobRow) => {
    setActionErr('');
    try {
      await call(cfg, op, { jobId: j.jobId, expectedVersion: j.version, idempotencyKey: `${op}_${j.jobId}_${j.version}` });
    } catch (e) { setActionErr(e instanceof Error ? e.message : String(e)); }
  };
  const canPause = (s: string) => ['queued', 'running', 'retry_wait'].includes(s);
  return (
    <div style={{ display: 'grid', gap: 12 }}>
      <div className="md-label">Jobs · {jobs.data?.items.length ?? 0} Einträge</div>
      {actionErr && <div className="md-err" role="alert">{actionErr}</div>}
      <StateBox query={jobs} empty={!jobs.data?.items.length} />
      {/* WHY height 200 + wide id/checkpoint columns: this table also
          renders inside the bottom job bar; the default 360px height
          overflowed the viewport and clipped the rows (2026-12-29). */}
      <DataTable<JobRow> rows={jobs.data?.items ?? []} height={200} columns={[
        { key: 'id', header: 'Job', render: (r) => r.jobId, width: 300 },
        { key: 'state', header: 'Phase', render: (r) => <span className={r.state === 'failed' ? 'md-err' : r.state === 'succeeded' ? '' : 'md-warn'}>{r.state}</span>, width: 110 },
        { key: 'checkpoint', header: 'Checkpoint', render: (r) => r.checkpoint ?? '—', width: 210 },
        { key: 'error', header: 'Fehler', render: (r) => r.error ?? '—', width: 240 },
        { key: 'ctrl', header: 'Aktion', render: (r) => (
          <span style={{ display: 'inline-flex', gap: 4 }}>
            <button className="md-btn" disabled={!canPause(r.state)} onClick={() => control('job_pause', r)}>Pause</button>
            <button className="md-btn" disabled={r.state !== 'paused'} onClick={() => control('job_resume', r)}>Fortsetzen</button>
            <button className="md-btn" disabled={!canPause(r.state) && r.state !== 'paused'} onClick={() => control('job_cancel', r)}>Abbrechen</button>
          </span>
        ), width: 240 },
      ]} />
    </div>
  );
}
