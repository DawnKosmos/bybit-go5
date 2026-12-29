// Pure infocard helpers: snapshot resolution, coverage bar model and
// field-presence aggregation (download-infokarte-plan §4.1). WHY no React
// in this file: rules like newest-wins and unknown-is-not-red stay
// deterministic and reviewable without component state.

export interface SnapshotInfo {
  snapshotId: string;
  createdAt: string;
  start?: string;
  end?: string;
  barObjectCount: number;
  bytes: number;
}

export interface RangeParam { start: string; end: string }

export interface CoverageItem {
  seriesId: string;
  window: RangeParam;
  gaps: RangeParam[];
  evidenceIds: string[];
  local: boolean;
  remoteStatus: string;
  expectedSlots?: number;
  observedSlots?: number;
  duplicates?: number;
  denominatorOk?: boolean;
  coverage?: string;
  reason?: string;
}

export interface FieldInfo {
  fieldId: string;
  path: string;
  types: string[];
  unit: string;
  status: string;
}

export interface QualityRow {
  seriesId: string;
  window?: RangeParam;
  metricId: string;
  metricVersion?: number;
  value?: string | number | null;
  unit?: string;
  validCount: number;
  excludedCount: number;
  reason?: string | null;
}

// Provider catalog IDs end in the logical column name
// (bybit/bars/v1/list/5/volume -> volume) used by export fieldIds.
export function fieldLogicalName(fieldId: string): string {
  const parts = fieldId.split('/');
  return parts[parts.length - 1] || fieldId;
}

export interface ResolvedStand {
  mode: 'latest' | 'single';
  ids: string[];
  items: SnapshotInfo[];
  primary?: SnapshotInfo;
  note?: string;
}

function snapshotBounds(s: SnapshotInfo): [number, number] | null {
  const a = s.start ? Date.parse(s.start) : NaN;
  const b = s.end ? Date.parse(s.end) : NaN;
  if (!Number.isFinite(a) || !Number.isFinite(b) || b <= a) return null;
  return [a, b];
}

// resolveSnapshots implements §4.1: "Neuester Stand" pins all valid
// chunks in the window together (newest wins on same/overlapping chunks,
// older overlapping chunks are never mixed in). An explicit older stand
// selects exactly that one snapshot — never supplemented with newer ones.
export function resolveSnapshots(
  snapshots: SnapshotInfo[], startIso: string, endIso: string, choice: string,
): ResolvedStand {
  const start = Date.parse(startIso);
  const end = Date.parse(endIso);
  const windowValid = Number.isFinite(start) && Number.isFinite(end) && end > start;
  const intersects = (b: [number, number]) => windowValid && b[1] > start && b[0] < end;

  if (choice !== 'latest') {
    const one = snapshots.find((s) => s.snapshotId === choice);
    if (!one) {
      return { mode: 'single', ids: [], items: [], note: `Stand ${choice} nicht gefunden` };
    }
    const b = snapshotBounds(one);
    if (!b || !intersects(b)) {
      return { mode: 'single', ids: [], items: [one], primary: one,
        note: `Stand ${choice} liegt nicht im gewählten Zeitraum` };
    }
    return { mode: 'single', ids: [one.snapshotId], items: [one], primary: one };
  }
  if (!windowValid) {
    return { mode: 'latest', ids: [], items: [], note: 'Zeitraum ungültig (Ende muss nach Start liegen)' };
  }
  // WHY sorted interval set + binary search: a year-long window yields
  // thousands of 200-minute chunk snapshots; the naive O(n^2) overlap
  // scan would block the UI during render.
  const kept: { s: SnapshotInfo; b: [number, number] }[] = [];
  for (const s of snapshots) { // snapshots_list is newest first
    const b = snapshotBounds(s);
    if (!b || !intersects(b)) continue;
    let lo = 0;
    let hi = kept.length;
    while (lo < hi) {
      const mid = (lo + hi) >> 1;
      if (kept[mid]!.b[1] <= b[0]) lo = mid + 1;
      else hi = mid;
    }
    const cand = kept[lo];
    // WHY skip older overlap: mixing both would duplicate boundary rows
    // and "Ältere Stände niemals mit späteren Abschnitten ergänzen".
    if (cand && cand.b[0] < b[1]) continue;
    kept.splice(lo, 0, { s, b });
  }
  kept.sort((x, y) => x.b[0] - y.b[0] || x.s.snapshotId.localeCompare(y.s.snapshotId));
  const selected = kept.map((k) => k.s);
  const primary = selected.reduce<SnapshotInfo | undefined>(
    (best, s) => (!best || Date.parse(s.createdAt) > Date.parse(best.createdAt) ? s : best),
    undefined,
  );
  return { mode: 'latest', ids: selected.map((s) => s.snapshotId), items: selected, primary };
}

// WHY kein Runtime-Re-Export: coverage helpers moved to ./coverage.ts
// (300-line modularization, coding-best-practice §1); Aufrufer
// importieren sie direkt von dort. Ein extensionloser Runtime-Re-Export
// (`from './coverage'`) wäre für den Node-ESM-Testloader nicht
// auflösbar (ERR_MODULE_NOT_FOUND) — der Typ-Re-Export wird dagegen
// beim Type-Stripping entfernt und bleibt unkritisch.
export type { BarSegment, CoverageDisplay } from './coverage';


export interface PresenceEntry {
  field: string;
  state: 'present' | 'missing' | 'unknown';
  text: string;
}

// aggregatePresence merges per-snapshot quality_get rows (metric
// field-missing). A set 0 with excluded=0 stays "vorhanden"; missing
// evidence (no rows/missing values) is "unbekannt" (plan §4.1).
export function aggregatePresence(rowsBySnapshot: QualityRow[][], fields: string[]): PresenceEntry[] {
  const agg = new Map<string, { valid: number; excluded: number; missing: number; nulls: number }>();
  for (const rows of rowsBySnapshot) {
    for (const row of rows) {
      const reason = row.reason ?? '';
      const fm = /field=(\S+)/.exec(reason);
      const field = fm?.[1];
      if (!field) continue;
      const cur = agg.get(field) ?? { valid: 0, excluded: 0, missing: 0, nulls: 0 };
      cur.valid += row.validCount;
      cur.excluded += row.excludedCount;
      const mm = /missing=(\d+)\s+null=(\d+)/.exec(reason);
      if (mm) {
        cur.missing += Number(mm[1]);
        cur.nulls += Number(mm[2]);
      }
      agg.set(field, cur);
    }
  }
  return fields.map((field) => {
    const a = agg.get(field);
    if (!a || (a.valid === 0 && a.excluded === 0)) {
      return { field, state: 'unknown', text: 'unbekannt' };
    }
    if (a.excluded === 0) {
      return { field, state: 'present', text: `vorhanden (${a.valid} Zeilen)` };
    }
    return {
      field, state: 'missing',
      text: `fehlt (${a.excluded} von ${a.valid + a.excluded}; missing=${a.missing}, null=${a.nulls})`,
    };
  });
}

// ── Karten-Abschnittszustände (Fixplan infokarte-unbekannt §1) ──────────
// WHY pure Ableitung statt Komponenten-State: jede Karte-Aussage (laden /
// Fehler / veraltet / leer / bereit) muss deterministisch aus den vier
// Abfrage-Ergebnissen folgen; ein erratischer Abschnitt darf nie als
// vollständige Belegung erscheinen ("Teilweise geprüft").
export type SectionState = 'loading' | 'error' | 'stale' | 'empty' | 'ready';

export interface SectionInput {
  isPending: boolean;
  isError: boolean;
  hasData: boolean;
  isEmpty: boolean;
}

export function sectionState(o: SectionInput): SectionState {
  // WHY stale vor empty/ready: ein fehlgeschlagener Refresh hält alte
  // Werte sichtbar, markiert sie aber als veraltet — Aktionen bleiben
  // gesperrt, bis die Abfrage erneut bestätigt (Fixplan §1).
  if (o.isError && o.hasData) return 'stale';
  if (o.isPending && !o.hasData) return 'loading';
  if (o.isError) return 'error';
  if (o.isEmpty) return 'empty';
  return 'ready';
}

export interface CheckedSummary { checked: string[]; missing: string[] }

// summarizeSections: geprüft = ready oder erfolgreich leer beantwortet;
// fehlt = loading/error/stale. WHY: nur so darf die Karte "vollständig
// geprüft" behaupten; sonst steht "Teilweise geprüft" mit beiden Listen.
export function summarizeSections(states: Record<string, SectionState>): CheckedSummary {
  const checked: string[] = [];
  const missing: string[] = [];
  for (const [name, s] of Object.entries(states)) {
    if (s === 'ready' || s === 'empty') checked.push(name);
    else missing.push(name);
  }
  return { checked, missing };
}

// outsideWindowBounds liefert die UTC-Grenzen vorhandener Stände, die
// alle außerhalb des Fensters liegen (Fixplan §1). undefined, wenn kein
// Stand existiert oder einer das Fenster schneidet.
export function outsideWindowBounds(
  snapshots: SnapshotInfo[], startIso: string, endIso: string,
): { start: string; end: string } | undefined {
  const start = Date.parse(startIso);
  const end = Date.parse(endIso);
  if (!Number.isFinite(start) || !Number.isFinite(end) || end <= start) return undefined;
  let lo = Infinity;
  let hi = -Infinity;
  for (const s of snapshots) {
    const b = snapshotBounds(s);
    if (!b) continue;
    if (b[1] > start && b[0] < end) return undefined;
    lo = Math.min(lo, b[0]);
    hi = Math.max(hi, b[1]);
  }
  if (!Number.isFinite(lo)) return undefined;
  return { start: new Date(lo).toISOString(), end: new Date(hi).toISOString() };
}
