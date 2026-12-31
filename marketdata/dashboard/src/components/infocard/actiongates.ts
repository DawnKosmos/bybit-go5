// HISTORISCH (2026-12-30, infokarte-profilbestand §3): diese Datei und
// DEFAULT_FIELDS werden von der Infokarte nicht mehr verwendet; Feldangebot,
// Auswahl und Lade-Gates kommen aus ./profile.ts (Adapter + Profilregeln).
// WHY erhalten statt gelöscht: andere Prüfungen (tests/gates.test.mjs)
// beziehen sich auf ./gates.ts; kein stiller Rückbau der anderen Ansichten.
// Reine Ableitungen der InfoCard-Aktionen (Signaturen + Gates),
// aus InfoActions.tsx ausgelagert (Modularisieren statt kürzen):
// diese Funktionen sind zustandslos und deterministisch testbar,
// die Komponente hält nur State und verdrahtet sie.
import {
  coverageNumbers, exportGateReason as gateExport, fetchGateReason as gateFetch,
  listingMissing, previewGateReason as gatePreview,
  type CoverageNumbers,
} from './gates';
import {
  fieldLogicalName,
  type CoverageItem, type FieldInfo, type RangeParam, type ResolvedStand,
} from './model';
import type { FetchPlanResp, PreviewResp } from './types';

// WHY Konstanten hier: Vorauswahl-/Budget-Standards sind Teil der
// Aktions-Ableitung (Signatur trägt die Auswahl), keine Komponenten-
// Zustandsdetails.
export const DEFAULT_FIELDS = ['openTime', 'seriesId', 'open', 'high', 'low', 'close', 'volume'];
// WHY 100 requests / 512 MiB: same bounded default budget the Coverage
// view shows; the plan displays actual forecasts, never silent caps.
export const BUDGET = { maxRequests: 100, maxBytes: 536870912 };

export interface ActionSigs {
  available: string[];
  orderedSelected: string[];
  baseSig: string;
  standSig: string;
}

// deriveActionSigs: verfügbare Felder (openTime/seriesId immer zuerst),
// ausgewählte Felder in Katalogreihenfolge, Basis-/Stand-Signatur.
// WHY Signaturen hier: Plan-, Vorschau- und Export-Gültigkeit hängen
// exakt an diesen Strings (Reset bei Änderung, §4).
export function deriveActionSigs(o: {
  seriesId: string;
  capabilityId: string;
  range: RangeParam;
  snapChoice: string;
  profile: string;
  selected: string[];
  catalog: FieldInfo[];
  resolved: ResolvedStand;
}): ActionSigs {
  const available = ['openTime', 'seriesId'];
  for (const f of o.catalog) {
    const name = fieldLogicalName(f.fieldId);
    if (name && !available.includes(name)) available.push(name);
  }
  const orderedSelected = available.filter((n) => o.selected.includes(n));
  const baseSig = [o.seriesId, o.capabilityId, o.range.start, o.range.end, o.snapChoice, o.profile, orderedSelected.join(',')].join('|');
  const standSig = `${baseSig}|${o.resolved.mode}|${o.resolved.ids.join(',')}`;
  return { available, orderedSelected, baseSig, standSig };
}

export interface ActionGates {
  nums: CoverageNumbers;
  unconfirmed: boolean;
  covSig: string;
  fetchGateReason?: string;
  previewGateReason?: string;
  activePlan: FetchPlanResp | null;
  hasWork: boolean;
  activePreview: PreviewResp | null;
  previewStale: boolean;
  exportGateReason?: string;
}

// deriveActionGates: alle Freigaben aus denselben Belegen (coverage,
// catalog, resolved) — Anzeige (StockBar) und Gates lesen dieselben
// Gründe (Fixplan §3). chartRangeValid/rangeValid kommen vom Aufrufer.
export function deriveActionGates(o: {
  effectiveMapping?: string;
  rangeValid: boolean;
  coverage?: CoverageItem;
  catalogCount: number;
  selectedCount: number;
  resolved: ResolvedStand;
  plan: { baseSig: string; plan: FetchPlanResp } | null;
  baseSig: string;
  previewState: { standSig: string; p: PreviewResp } | null;
  standSig: string;
}): ActionGates {
  const nums = coverageNumbers(o.coverage);
  // WHY nur bei fehlendem Listing freigeben (Fixplan §3): ein expliziter
  // begrenzter Abruf darf nur bei bestätigter Spot-Zuordnung (kein
  // mappingReason) und fehlendem Listing starten — Lesefehler und
  // nicht registrierte Serien zeigen ihre Korrektur im Gate.
  const unconfirmed = listingMissing(o.coverage);
  const fetchGateReason = gateFetch({
    mappingReason: o.effectiveMapping, rangeValid: o.rangeValid,
    coverage: o.coverage, nums, allowUnconfirmed: unconfirmed,
  });
  const previewGateReason = gatePreview({
    mappingReason: o.effectiveMapping, rangeValid: o.rangeValid,
    catalogCount: o.catalogCount, selectedCount: o.selectedCount, resolved: o.resolved,
  });
  // WHY covSig: ändert sich der Bestand zwischen Planung und Start,
  // wird der Plan nicht mit inzwischen gespeicherten Minuten gestartet,
  // sondern verworfen — neu planen statt doppelt laden (Fixplan §3).
  const covSig = [o.coverage?.observedSlots ?? -1, o.coverage?.expectedSlots ?? -1,
    o.coverage?.duplicates ?? -1, o.coverage?.listingState ?? ''].join('/');
  const activePlan = o.plan && o.plan.baseSig === o.baseSig ? o.plan.plan : null;
  const hasWork = (activePlan?.series ?? []).some((s) => (s.fetch ?? []).length > 0);
  const activePreview = o.previewState && o.previewState.standSig === o.standSig ? o.previewState.p : null;
  const previewStale = o.previewState !== null && o.previewState.standSig !== o.standSig;
  const exportGateReason = gateExport({
    mappingReason: o.effectiveMapping, rangeValid: o.rangeValid,
    preview: activePreview ?? undefined, previewStale, nums,
  });
  return {
    nums, unconfirmed, covSig, fetchGateReason, previewGateReason,
    activePlan, hasWork, activePreview, previewStale, exportGateReason,
  };
}
