// Coverage bar model (download-infokarte-plan §4.1), ausgegliedert aus
// model.ts, damit model.ts unter der 300-Zeilen-Grenze bleibt
// (coding-best-practice §1: modularisieren statt kürzen).
// WHY Re-Export in model.ts: bestehende Importe (StockBar, Panels,
// InfoCard) bleiben unverändert gültig (stabile Schnittstelle, §7).
import type { CoverageItem, RangeParam } from './model';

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
    // WHY observed/duplicates auch ohne Nenner anzeigen (Fixplan §3):
    // der bestätigte Umfang ist belegt; „Bestand unbekannt" bezieht
    // sich nur auf die Erwartung, nie auf die gespeicherten Minuten.
    const dupText = (item.duplicates ?? 0) > 0 ? ` · ${item.duplicates} doppelt` : '';
    return {
      known: false, present: 0, missing: 0, expected: 0, gaps: [],
      segments: [{ kind: 'unknown', flex: 1 }],
      summary: `${item.observedSlots ?? 0} gespeicherte Minuten${dupText} · Bestand unbekannt · ${item.reason ?? 'Verfügbarkeit offen'}`,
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
