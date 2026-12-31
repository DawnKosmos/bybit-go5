// HISTORISCH (2026-12-30): nicht mehr von der Infokarte verwendet.
// WHY kein „Budget überschritten — Zeitraum aufteilen" mehr: Profilladen
// hat keine selbst gesetzte Schranke; der Worker checkpointet Seiten im
// Parquet-Katalog und setzt nach Abbruch an den restlichen Daten fort
// (docs/round-two/keine-selbstgesetzten-budgets.md).
import { formatBytes } from './file';
import { formatGaps } from './coverage';
import type { FetchPlanResp, PreviewResp } from './types';

// Plan panel (plan §4 mockup): slots/requests/bytes forecast, visible
// "already present" exclusions, warnings and the explicit Start button.
// No provider call happens before Start; an empty fetch list shows
// "Kein Provider-Abruf nötig" instead of starting a no-op job.
export function PlanPanel({
  plan, hasWork, locked, onStart,
}: {
  plan: FetchPlanResp; hasWork: boolean; locked: boolean; onStart: () => void;
}) {
  const sp = plan.series?.[0];
  return (
    <div style={{ border: '1px solid var(--line)', padding: 8, display: 'grid', gap: 4 }}>
      <div className="tabular">
        Plan: {plan.estimatedRows} Slots · Anfragen ≤ {plan.estimatedRequests} · Bytes ≤ {formatBytes(plan.estimatedBytes)}
      </div>
      {sp && (
        <div className="md-label tabular" style={{ textTransform: 'none' }}>
          Bereits vorhanden: {sp.observed}{sp.expected > 0 ? `/${sp.expected}` : ''} Slots · {sp.reusable?.length ?? 0} Abschnitt(e) ·
          Nachladen: {formatGaps(sp.fetch ?? []) || '—'}
        </div>
      )}
      {(plan.warnings ?? []).map((w) => <div key={w} className="md-warn">{w}</div>)}
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={!plan.feasible || !hasWork || locked} onClick={onStart}>Start</button>
        {!plan.feasible && <span className="md-warn">Budget überschritten — Zeitraum aufteilen.</span>}
        {plan.feasible && !hasWork && (
          <span className="md-label" style={{ textTransform: 'none' }}>Kein Provider-Abruf nötig.</span>
        )}
      </div>
    </div>
  );
}

// Preview panel: server-side rows/bytes/qualityDecision of the pinned
// snapshot+range+fields; quality fail stays visibly red.
export function PreviewPanel({ p }: { p: PreviewResp }) {
  return (
    <div style={{ border: '1px solid var(--line)', padding: 8, display: 'grid', gap: 4 }}>
      <div className="tabular">
        Zeilen {p.rows} · ≈ {formatBytes(p.estimatedBytes)} · Qualität:{' '}
        <span className={p.qualityDecision === 'pass' ? '' : 'md-err'}>{p.qualityDecision}</span>
      </div>
      <div className="md-label" style={{ textTransform: 'none' }}>
        Profil {p.profile} · Inhaltshash {p.contentHash.slice(0, 12)}…
      </div>
    </div>
  );
}
