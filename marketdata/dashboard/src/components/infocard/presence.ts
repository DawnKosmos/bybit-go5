// Field-presence aggregation (Fixplan infokarte-unbekannt §2), als
// eigenes Modul aus model.ts ausgegliedert (coding-best-practice §1:
// modularisieren statt kürzen — die Logik bleibt vollständig erhalten,
// bekommt aber eine eigene Verantwortung und Datei).
// WHY getrennt von model.ts: Snapshot-Auflösung, Coverage-Darstellung
// und Feldbelegung sind drei verschiedene Regeln; wer eine ändert,
// liest nur ihr Modul.
import type { QualityRow } from './model';

export interface PresenceEntry {
  field: string;
  state: 'present' | 'missing' | 'unknown';
  text: string;
  // WHY observedRows (Fixplan §2): 0 belegte Zeilen je Feld ist von
  // "ungeprüft" (keine strukturierte Antwort) unterscheidbar.
  observedRows?: number;
}

interface Acc {
  valid: number;
  excluded: number;
  missing: number;
  nulls: number;
  observed?: number;
}

// presenceContribution liest genau eine quality_get-Zeile (metric
// field-missing) für genau ein Feld. WHY strukturiert vor Reason:
// fieldId/missingCount/nullCount/observedRows sind die belegten Werte
// des Backends (compute/quality.go, Fixplan §2); der Reason-Regex ist
// nur noch Fallback für alte Antworten und nur dann eindeutig, wenn
// beide Muster (field=…, missing=… null=…) vollständig greifen.
function presenceContribution(row: QualityRow): { field: string; missing: number; nulls: number; observed?: number } | undefined {
  const reason = row.reason ?? '';
  const structuredCounts = row.missingCount !== undefined && row.nullCount !== undefined;
  let field = row.fieldId && row.fieldId.trim() !== '' ? row.fieldId : undefined;
  if (!field) {
    const fm = /field=(\S+)/.exec(reason);
    field = fm?.[1];
  }
  if (!field) return undefined;
  if (structuredCounts) {
    return { field, missing: row.missingCount ?? 0, nulls: row.nullCount ?? 0, observed: row.observedRows };
  }
  const mm = /missing=(\d+)\s+null=(\d+)/.exec(reason);
  if (!mm) return undefined;
  return { field, missing: Number(mm[1]), nulls: Number(mm[2]), observed: row.observedRows };
}

// aggregatePresence merges per-snapshot quality_get rows (metric
// field-missing). A set 0 with excluded=0 stays "vorhanden"; missing
// evidence (no rows/missing values) is "unbekannt" (plan §4.1).
// WHY genau einmal je (Stand, Feld): doppelte Zeilen desselben Standes
// würden sonst doppelt zählen — der Handler liefert je Kombination
// genau eine Zeile, hier ist das hart abgesichert (Fixplan §2).
export function aggregatePresence(rowsBySnapshot: QualityRow[][], fields: string[]): PresenceEntry[] {
  const agg = new Map<string, Acc>();
  for (const rows of rowsBySnapshot) {
    const seen = new Set<string>();
    for (const row of rows) {
      const c = presenceContribution(row);
      if (!c || seen.has(c.field)) continue;
      seen.add(c.field);
      const cur = agg.get(c.field) ?? { valid: 0, excluded: 0, missing: 0, nulls: 0 };
      cur.valid += row.validCount;
      cur.excluded += row.excludedCount;
      cur.missing += c.missing;
      cur.nulls += c.nulls;
      if (c.observed !== undefined) cur.observed = (cur.observed ?? 0) + c.observed;
      agg.set(c.field, cur);
    }
  }
  return fields.map((field) => {
    const a = agg.get(field);
    if (!a || (a.valid === 0 && a.excluded === 0)) {
      // WHY eigener Text bei observedRows=0: die Messung wurde geprüft
      // und fand keine Zeilen — das ist nicht "unbekannt", sondern
      // "keine auswertbaren Zeilen" (Fixplan §1/§2, einmal je Abschnitt
      // zusätzlich in FieldPresence).
      return a?.observed === 0
        ? { field, state: 'unknown', text: 'keine auswertbaren Zeilen', observedRows: 0 }
        : { field, state: 'unknown', text: 'unbekannt', observedRows: a?.observed };
    }
    if (a.excluded === 0) {
      return { field, state: 'present', text: `vorhanden (${a.valid} Zeilen)`, observedRows: a.observed };
    }
    return {
      field, state: 'missing',
      text: `fehlt (${a.excluded} von ${a.valid + a.excluded}; missing=${a.missing}, null=${a.nulls})`,
      observedRows: a.observed,
    };
  });
}
