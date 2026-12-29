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
  // WHY listingState (Fixplan §3): confirmed|missing_listing|
  // not_registered|read_error vom Backend — Anzeige und Freigabe
  // lesen denselben Beleg statt Reason-Text zu erraten.
  listingState?: string;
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
  // WHY strukturiert (Fixplan §2): fieldId/missingCount/nullCount/
  // observedRows kommen vom Backend je (Stand, Feld); fehlen sie in
  // alten Antworten, fällt die Auswertung nur bei eindeutig lesbarem
  // Reason auf die Regex zurück.
  fieldId?: string;
  missingCount?: number;
  nullCount?: number;
  observedRows?: number;
  reason?: string | null;
}

// WHY hier statt in InfoCard: die Asset-Anzeige ist reine Formatierung
// ohne Komponenten-State und gehört zu den Modell-Helfern
// (Modularisieren statt kürzen, coding-best-practice §1).
const assetNames: Readonly<Record<string, string>> = {
  ADA: 'Cardano', BTC: 'Bitcoin', ETH: 'Ether', SOL: 'Solana', USDC: 'USD Coin', USDT: 'Tether',
};

export function assetLabel(ticker: string): string {
  return Object.hasOwn(assetNames, ticker) ? `${ticker} (${assetNames[ticker]})` : ticker;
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


// WHY ausgelagert: PresenceEntry + aggregatePresence leben in
// ./presence.ts (eigene Verantwortung, 300-Zeilen-Modularisierung);
// Importeure lesen sie von dort, nicht aus diesem Modul.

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
