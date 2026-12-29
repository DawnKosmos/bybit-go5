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

export interface BarSegment { kind: 'ok' | 'gap' | 'unknown'; flex: number }

export interface CoverageDisplay {
  known: boolean;
  present: number;
  missing: number;
  expected: number;
  gaps: RangeParam[];
  segments: BarSegment[];
  summary: string;
  gapsText: string;
}

export function formatUtc(iso?: string): string {
  if (!iso) return '—';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toISOString().replace('T', ' ').replace(/:\d{2}(\.\d+)?Z$/, ' UTC').replace(/Z$/, ' UTC');
}

export function formatGap(g: RangeParam): string {
  const a = formatUtc(g.start);
  const b = formatUtc(g.end);
  const dayA = a.slice(0, 10);
  const dayB = b.slice(0, 10);
  if (dayA === dayB) {
    const tA = a.slice(11, 16);
    const tB = b.slice(11, 16);
    return `${dayA} ${tA}–${tB}`;
  }
  return `${a} – ${b}`;
}

export function formatGaps(gaps: RangeParam[]): string {
  return gaps.map(formatGap).join(', ');
}

// coverageDisplay maps coverage_get to the §4 bar: green = present slots,
// red = confirmed gaps, neutral hatched = unknown denominator (never
// painted red or green, plan §4.1). Counts/gap list are taken verbatim
// from coverage_get so UI numbers match the API.
export function coverageDisplay(item?: CoverageItem): CoverageDisplay {
  if (!item) {
    return {
      known: false, present: 0, missing: 0, expected: 0, gaps: [],
      segments: [{ kind: 'unknown', flex: 1 }],
      summary: 'Bestand unbekannt · keine Antwort', gapsText: '',
    };
  }
  if (!item.denominatorOk) {
    return {
      known: false, present: 0, missing: 0, expected: 0, gaps: [],
      segments: [{ kind: 'unknown', flex: 1 }],
      summary: `${item.observedSlots ?? 0} gespeicherte Minuten · Bestand unbekannt · ${item.reason ?? 'Verfügbarkeit offen'}`,
      gapsText: '',
    };
  }
  const expected = item.expectedSlots ?? 0;
  const present = item.observedSlots ?? 0;
  const missing = Math.max(0, expected - present);
  const gaps = [...(item.gaps ?? [])].sort((a, b) => Date.parse(a.start) - Date.parse(b.start));
  const segments = buildSegments(item, expected, present, missing, gaps);
  const summary = expected === 0 && gaps.length === 0
    ? 'Vorhanden: 0 Slots · Fehlt: 0 Slots · keine erwarteten Slots im Fenster'
    : `Vorhanden: ${present} Slots · Fehlt: ${missing} Slots · ${gaps.length} Lücke(n)`;
  return {
    known: true, present, missing, expected, gaps, segments, summary,
    gapsText: gaps.length > 0 ? formatGaps(gaps) : '',
  };
}

// WHY grid-aligned segments: CheckSlots yields gridEnd = window.end and
// gridStart = gridEnd - expectedSlots minutes (listing truncates the
// start). That reconstructs gap positions without inventing a listing
// epoch; inconsistent data falls back to count-proportional segments.
function buildSegments(
  item: CoverageItem, expected: number, present: number, missing: number, gaps: RangeParam[],
): BarSegment[] {
  const end = Date.parse(item.window?.end ?? '');
  const minute = 60000;
  if (Number.isFinite(end) && expected > 0) {
    const gridStart = end - expected * minute;
    const clip = gaps
      .map((g) => ({ a: Math.max(Date.parse(g.start), gridStart), b: Math.min(Date.parse(g.end), end) }))
      .filter((g) => Number.isFinite(g.a) && Number.isFinite(g.b) && g.b > g.a);
    const gapMinutes = clip.reduce((n, g) => n + (g.b - g.a) / minute, 0);
    if (Math.round(gapMinutes) === missing) {
      const segs: BarSegment[] = [];
      let cursor = gridStart;
      for (const g of clip) {
        if (g.a > cursor) segs.push({ kind: 'ok', flex: (g.a - cursor) / minute });
        segs.push({ kind: 'gap', flex: (g.b - g.a) / minute });
        cursor = g.b;
      }
      if (cursor < end) segs.push({ kind: 'ok', flex: (end - cursor) / minute });
      if (segs.length > 0) return segs;
    }
  }
  const segs: BarSegment[] = [];
  if (present > 0) segs.push({ kind: 'ok', flex: present });
  if (missing > 0) segs.push({ kind: 'gap', flex: missing });
  if (segs.length === 0) segs.push({ kind: 'unknown', flex: 1 });
  return segs;
}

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
