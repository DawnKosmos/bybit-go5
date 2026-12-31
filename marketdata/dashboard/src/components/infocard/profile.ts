// Reine Modell- und Gate-Ableitungen für Profilbestand und zwei Ladeaktionen
// (docs/round-two/infokarte-profilbestand-und-laden.md §§1–4). WHY getrennt
// von React: Target-Bindung, Feldangebot, Belegung und Freigaben müssen
// deterministisch gegen denselben Zielstand testbar sein (TDD, WHY-in-Code).
import type { FieldInfo, RangeParam } from './model';

// WHY ml-parquet ist eine datensatzspezifische A6-ML-Projektion, kein
// allgemeines Infokarten-Downloadprofil; A6-Export/Curate bleiben unberührt.
export const PROFILES = [
  { id: 'parquet', label: 'parquet' },
  { id: 'new-csv', label: 'new-csv (CSV)' },
] as const;

export interface ProfileTarget {
  providerId: string;
  capabilityId: string;
  seriesId: string;
  interval: string;
  profile: string;
  profileParams?: string;
  fieldSchema: string[];
}

export interface ProfileFieldStock {
  field: string;
  state: 'present' | 'missing_values' | 'missing_column' | 'empty' | 'unavailable';
  presentValues: number;
  nullValues: number;
  missingValues: number;
  observedRows: number;
  unit?: string;
  reason?: string;
  columnObserved: boolean;
}

export interface ProfileFieldRule {
  field: string;
  storable: boolean;
  reason?: string;
  unit?: string;
}

export interface ProfilePublication {
  pubId: string;
  targetKey: string;
  artifactHash: string;
  rows: number;
  createdAt: string;
  range: RangeParam;
}

export interface ProfileStockResult {
  target: ProfileTarget;
  status: 'ready' | 'empty' | 'unavailable';
  reason?: string;
  rows: number;
  duplicates: number;
  occupied: RangeParam[] | null;
  expectedSlots: number;
  observedSlots: number;
  denominatorOk: boolean;
  gaps: RangeParam[] | null;
  coverage?: string;
  listingState?: string;
  signatures: string[] | null;
  fields: ProfileFieldStock[] | null;
  publications: ProfilePublication[] | null;
  fieldRules: ProfileFieldRule[];
}

// WHY volle Bindung in einem Schlüssel: Profilwechsel, Zeit- oder
// Feldänderung müssen Bestandsabfrage und Ladeziel atomar wechseln; eine
// verspätete Antwort einer vorherigen Auswahl passt nicht mehr dazu (§2).
export function profileSelectionKey(o: {
  seriesId: string;
  providerId: string;
  capabilityId: string;
  profile: string;
  profileParams?: string;
  range: RangeParam;
  fieldIds: string[];
}): string {
  const fields = [...o.fieldIds].sort().join(',');
  return [o.seriesId, o.providerId, o.capabilityId, o.profile,
    o.profileParams ?? '', o.range.start, o.range.end, fields].join('|');
}

export interface OfferedFields {
  available: string[];
  storable: string[];
  blocked: { field: string; reason: string }[];
  rules: Record<string, ProfileFieldRule>;
  units: Record<string, string>;
  help: Record<string, string>;
}

const KEY_FIELDS = ['openTime', 'seriesId'];

const FIELD_HELP: Record<string, string> = {
  openTime: 'UTC-Zeitstempel des Beginns einer Minute. Er gehört zum Datensatzschlüssel und ist immer enthalten.',
  seriesId: 'Eindeutige Kennung der Datenreihe. Sie gehört zum Datensatzschlüssel und ist immer enthalten.',
  open: 'Erster Preis im Zeitfenster, angegeben in der Kurswährung des Paares.',
  high: 'Höchster Preis im Zeitfenster, angegeben in der Kurswährung des Paares.',
  low: 'Niedrigster Preis im Zeitfenster, angegeben in der Kurswährung des Paares.',
  close: 'Letzter Preis im Zeitfenster, angegeben in der Kurswährung des Paares.',
  volume: 'Gehandelte Menge des Basiswerts im Zeitfenster (Basis-Einheit). Ein Wert von 0 ist ein gültiger Messwert.',
  turnover: 'Gegenwert der im Zeitfenster gehandelten Menge. Die Einheit hängt vom Anbieter und von der Marktart ab (siehe Feldhilfe).',
};

// WHY Adapterkatalog + Profilregeln getrennt: das Produkt bestimmt, was
// angeboten wird; das Profil bestimmt, was davon speicherbar ist. Ein
// nicht speicherbares Feld wird sichtbar gesperrt statt still ausgelassen (§3).
export function offeredProfileFields(catalog: FieldInfo[], fieldRules: ProfileFieldRule[]): OfferedFields {
  const rules: Record<string, ProfileFieldRule> = {};
  for (const r of fieldRules) rules[r.field] = r;
  const units: Record<string, string> = {};
  const available: string[] = [...KEY_FIELDS];
  const storable: string[] = [...KEY_FIELDS];
  const blocked: { field: string; reason: string }[] = [];
  for (const f of catalog) {
    const parts = f.fieldId.split('/');
    const name = parts[parts.length - 1] || f.fieldId;
    if (!name || available.includes(name)) continue;
    available.push(name);
    if (f.unit) units[name] = f.unit;
    const rule = rules[name];
    if (rule && rule.storable) {
      storable.push(name);
      if (rule.unit) units[name] = rule.unit;
    } else {
      blocked.push({ field: name, reason: rule?.reason ?? `Feld ${name} ist im gewählten Profil nicht definiert` });
    }
  }
  return { available, storable, blocked, rules, units, help: FIELD_HELP };
}

// WHY null = noch keine bewusste Auswahl: beim ersten Öffnen werden alle
// angebotenen und speicherbaren Felder (einschließlich Turnover) gewählt;
// eine spätere bewusste Abwahl bleibt über Bestandsabfragen hinweg erhalten (§3).
export function effectiveSelectedFields(
  override: string[] | null,
  offered: OfferedFields,
): string[] {
  const allowed = new Set(offered.storable);
  if (override === null) return offered.available.filter((n) => allowed.has(n));
  const kept = override.filter((n) => allowed.has(n));
  return [...new Set([...KEY_FIELDS, ...kept])];
}

export function fieldOccupancyText(st: ProfileFieldStock | undefined): string {
  if (!st) return 'Belegung nicht gemessen';
  const ratio = `${st.presentValues}/${st.observedRows}`;
  switch (st.state) {
    case 'present': return `${ratio} belegt`;
    case 'missing_values': return `${ratio} belegt · ${st.missingValues + st.nullValues} fehlend`;
    case 'missing_column': return 'Feldspalte fehlt im gespeicherten Ziel';
    case 'empty': return 'Kein Bestand im gewählten Profil';
    case 'unavailable': return `Messung nicht lesbar${st.reason ? ': ' + st.reason : ''}`;
  }
}

export function hasMissingWork(stock: ProfileStockResult, selected: string[]): boolean {
  if (stock.status === 'unavailable') return false;
  if ((stock.gaps ?? []).length > 0 || (stock.denominatorOk && stock.expectedSlots > stock.observedSlots)) return true;
  const fields = new Set(selected);
  return (stock.fields ?? []).some((f) => fields.has(f.field)
    && (f.state === 'missing_values' || f.state === 'missing_column' || f.state === 'unavailable'));
}

// WHY deaktivierte React-Queries bleiben isPending=true, ohne zu laden:
// nur (pending && fetching) ist ein echter Prüfzustand (§2).
export function stockIsLoading(o: {
  fieldsPending: boolean;
  fieldsFetching: boolean;
  stockPending: boolean;
  stockFetching: boolean;
}): boolean {
  return (o.fieldsPending && o.fieldsFetching) || (o.stockPending && o.stockFetching);
}

export interface ProfileLoadGates {
  missingReason?: string;
  fullReason?: string;
}

export function profileLoadGates(o: {
  bindingReason?: string;
  staleReason?: string;
  rangeValid: boolean;
  stock?: ProfileStockResult;
  selected: string[];
}): ProfileLoadGates {
  const base = o.bindingReason ?? o.staleReason;
  if (base) return { missingReason: base, fullReason: base };
  if (!o.rangeValid) {
    const reason = 'Zeitraum ungültig (Ende muss nach Start liegen).';
    return { missingReason: reason, fullReason: reason };
  }
  const stock = o.stock;
  if (!stock) {
    const reason = 'Bestand wird geprüft …';
    return { missingReason: reason, fullReason: reason };
  }
  if (stock.status === 'unavailable') {
    const reason = `Ziel nicht lesbar: ${stock.reason ?? 'Quelle nicht verfügbar'}`;
    return { missingReason: reason, fullReason: reason };
  }
  // WHY unbestimmbare Sollmenge darf keinen stillen Differenzabruf
  // auslösen; der ausdrückliche Vollabruf bleibt möglich (§2/§4).
  const reason = (stock.reason ?? 'kein bestätigter Handelsbeginn').replace(/\.$/, '');
  const missingReason = !stock.denominatorOk
    ? `Sollmenge unbekannt: ${reason}. Differenz nicht bestimmbar.`
    : !hasMissingWork(stock, o.selected)
      ? 'Keine fehlenden Datensätze oder Feldwerte im gewählten Ziel.'
      : undefined;
  return { missingReason, fullReason: undefined };
}

export interface ProfileStockDisplay {
  headline: string;
  detail: string;
  kind: 'ok' | 'gap' | 'unknown';
  segments: { kind: 'ok' | 'gap' | 'unknown'; flex: number }[];
  gapsText: string;
}

// WHY drei sichtbare Zustände: bestätigte Lücken (rot), belegte Slots
// (grün), unbekannte Sollmenge (schraffiert). Ein Lesefehler ist keiner
// davon, sondern wird als Fehlerzeile ausgegeben (§2).
export function profileStockDisplay(stock: ProfileStockResult): ProfileStockDisplay {
  const gaps = [...(stock.gaps ?? [])].sort((a, b) => Date.parse(a.start) - Date.parse(b.start));
  const gapsText = gaps.map((g) => `${g.start.slice(0, 16).replace('T', ' ')}–${g.end.slice(11, 16)} UTC`).join(', ');
  if (!stock.denominatorOk) {
    return {
      headline: `${stock.rows} vorhandene Datensätze · Sollmenge nicht bestimmt`,
      detail: stock.reason ?? 'Kein bestätigter Handelsbeginn.',
      kind: 'unknown', segments: [{ kind: 'unknown', flex: 1 }], gapsText: '',
    };
  }
  if (stock.expectedSlots === 0 && stock.rows === 0) {
    return {
      headline: 'Kein Bestand im gewählten Profil',
      detail: 'Zeitraum liegt vor dem bestätigten Handelsbeginn; keine erwarteten Slots.',
      kind: 'unknown', segments: [{ kind: 'unknown', flex: 1 }], gapsText: '',
    };
  }
  const missing = Math.max(0, stock.expectedSlots - stock.observedSlots);
  const segs: { kind: 'ok' | 'gap' | 'unknown'; flex: number }[] = [];
  if (stock.observedSlots > 0) segs.push({ kind: 'ok', flex: stock.observedSlots });
  if (missing > 0) segs.push({ kind: 'gap', flex: missing });
  return {
    headline: `${stock.observedSlots} von ${stock.expectedSlots} erwarteten Datensätzen vorhanden`,
    detail: missing > 0 ? `${missing} bestätigte Lücke(n)` : 'Zeitraum vollständig belegt',
    kind: missing > 0 ? 'gap' : 'ok', segments: segs, gapsText,
  };
}
