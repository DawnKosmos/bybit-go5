// Pure action gates for the InfoCard (plan §4/§4.1). WHY separate from
// React: every lock reason (mapping, unknown denominator, incomplete
// catalog, quality fail, incomplete old stand) stays deterministic and
// unit-tested instead of buried in component state.
import type { CoverageItem, RangeParam, ResolvedStand } from './model';

export interface CoverageNumbers {
  known: boolean; expected: number; observed: number;
  duplicates: number; gapsCount: number; missing: number;
}

export function rangeIsValid(range: RangeParam): boolean {
  const s = Date.parse(range.start);
  const e = Date.parse(range.end);
  return Number.isFinite(s) && Number.isFinite(e) && e > s;
}

export function coverageNumbers(cov?: CoverageItem): CoverageNumbers {
  const known = cov?.denominatorOk === true;
  const expected = known ? cov?.expectedSlots ?? 0 : 0;
  // WHY observed/duplicates auch ohne Nenner (Fixplan §3): der
  // bestätigte Umfang ist belegt, nur die Erwartung ist offen —
  // Anzeige und „bereits gespeichert" brauchen diese Zahlen immer.
  const observed = cov?.observedSlots ?? 0;
  const duplicates = cov?.duplicates ?? 0;
  const gapsCount = known ? cov?.gaps?.length ?? 0 : 0;
  const missing = Math.max(0, expected - observed);
  return { known, expected, observed, duplicates, gapsCount, missing };
}

// listingMissing: registriert, aber kein bestätigter Handelsstart.
// WHY Legacy-Fallback über den Reason: ältere coverage_get-Antworten
// ohne listingState trugen genau diesen Satz (a7_handlers §3-Vorgänger).
export function listingMissing(cov?: CoverageItem): boolean {
  if (!cov) return false;
  if (cov.listingState) return cov.listingState === 'missing_listing';
  return (cov.reason ?? '').includes('Listing-Datum fehlt');
}

// Pending or failed coverage cannot start a fetch. The instrument card
// can explicitly plan a bounded provider query for unconfirmed minutes
// ONLY at a confirmed spot assignment with a missing listing (Fixplan
// §3) — read errors and unregistered series show their correction and
// never start a provider call.
export function fetchGateReason(o: {
  mappingReason?: string; rangeValid: boolean; coverage?: CoverageItem; nums: CoverageNumbers; allowUnconfirmed?: boolean;
}): string | undefined {
  return o.mappingReason
    ?? (!o.rangeValid ? 'Zeitraum ungültig: Ende muss nach Start liegen.' : undefined)
    ?? (!o.coverage ? 'Bestand wird noch geladen.' : undefined)
    ?? (o.coverage?.listingState === 'read_error'
      ? 'Listing-Nachweis nicht lesbar — Abruf gesperrt, bis der Nachweis lesbar ist.'
      : undefined)
    ?? (o.coverage?.listingState === 'not_registered'
      ? 'Serie nicht registriert — erst Discovery/Registrierung prüfen, kein Abruf.'
      : undefined)
    ?? (o.coverage && !o.nums.known && !o.allowUnconfirmed ? `Bestand unbekannt: ${o.coverage.reason ?? 'kein Nenner'}` : undefined)
    ?? (o.nums.known && o.nums.missing === 0
      ? (o.nums.duplicates > 0
        ? 'Keine fehlenden Slots; doppelte Slots vorhanden.'
        : 'Keine Lücken im Zeitraum — Nachladen nicht nötig.')
      : undefined);
}

export function previewGateReason(o: {
  mappingReason?: string; rangeValid: boolean; catalogCount: number;
  selectedCount: number; resolved: ResolvedStand;
}): string | undefined {
  return o.mappingReason
    ?? (!o.rangeValid ? 'Zeitraum ungültig: Ende muss nach Start liegen.' : undefined)
    ?? (o.catalogCount === 0 ? 'Felddefinitionen werden geladen oder sind nicht verfügbar.' : undefined)
    ?? (o.selectedCount === 0 ? 'Mindestens ein Feld wählen.' : undefined)
    ?? (o.resolved.ids.length === 0 ? (o.resolved.note ?? 'Kein Datenstand im Zeitraum — erst Daten laden.') : undefined);
}

// WHY preview.rows === expectedSlots: the catalog may be green from all
// stored bars while an explicitly chosen older snapshot is incomplete;
// the pinned preview rows prove the selected stand covers every slot
// exactly once (plan §4.1, acceptance "älterer Stand bleibt gesperrt").
export function exportGateReason(o: {
  mappingReason?: string; rangeValid: boolean;
  preview?: { qualityDecision: string; rows: number };
  previewStale: boolean; nums: CoverageNumbers;
}): string | undefined {
  const { nums, preview } = o;
  if (o.mappingReason) return o.mappingReason;
  if (!o.rangeValid) return 'Zeitraum ungültig: Ende muss nach Start liegen.';
  if (!preview) {
    return o.previewStale
      ? 'Datenstand geändert — Vorschau neu ausführen.'
      : 'Vorschau fehlt — erst Vorschau ausführen.';
  }
  if (preview.qualityDecision !== 'pass') return `Qualität ${preview.qualityDecision} — Export gesperrt.`;
  const catalogReason = catalogExportGateReason(nums);
  if (catalogReason) return catalogReason;
  if (preview.rows !== nums.expected) {
    return `Vorschauzeilen ${preview.rows} ≠ erwartete Slots ${nums.expected} — unvollständiger Stand, Export gesperrt.`;
  }
  return undefined;
}

export function catalogExportGateReason(nums: CoverageNumbers): string | undefined {
  if (!nums.known) return 'Katalogbestand unbekannt — Export gesperrt.';
  if (nums.observed !== nums.expected || nums.missing > 0 || nums.gapsCount > 0 || nums.duplicates > 0) {
    return `Katalog nicht vollständig gedeckt (${nums.observed}/${nums.expected} Slots, ${nums.gapsCount} Lücke(n), ${nums.duplicates} doppelt) — Export gesperrt.`;
  }
  if (nums.expected <= 0) return 'Keine erwarteten Slots im Zeitraum — Export gesperrt.';
  return undefined;
}
