// Deterministic contract tests for the InfoCard action gates (plan
// §4/§4.1): only confirmed gaps enable loading, and export requires
// quality pass + full catalog + full pinned preview (older stands blocked).
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  coverageNumbers, exportGateReason, fetchGateReason, listingMissing,
  previewGateReason, rangeIsValid,
} from '../src/components/infocard/gates.ts';

const cov = (over = {}) => ({
  seriesId: 's', window: { start: '2026-01-01T00:00:00Z', end: '2026-01-01T01:00:00Z' },
  gaps: [], evidenceIds: [], local: true, remoteStatus: 'NOT_RUN',
  expectedSlots: 60, observedSlots: 60, duplicates: 0, denominatorOk: true, ...over,
});

test('rangeIsValid requires end after start', () => {
  assert.equal(rangeIsValid({ start: '2026-01-01T00:00:00Z', end: '2026-01-01T01:00:00Z' }), true);
  assert.equal(rangeIsValid({ start: '2026-01-01T01:00:00Z', end: '2026-01-01T00:00:00Z' }), false);
  assert.equal(rangeIsValid({ start: 'x', end: '2026-01-01T00:00:00Z' }), false);
});

test('fetch gate: unknown denominator locks, confirmed gap enables', () => {
  const unknown = cov({ denominatorOk: false, reason: 'unknown listing epoch: denominator unclear' });
  assert.match(fetchGateReason({
    rangeValid: true, coverage: unknown, nums: coverageNumbers(unknown),
  }) ?? '', /Bestand unbekannt/);
  const gap = cov({ observedSlots: 50, gaps: [{ start: '2026-01-01T00:20:00Z', end: '2026-01-01T00:30:00Z' }] });
  assert.equal(fetchGateReason({ rangeValid: true, coverage: gap, nums: coverageNumbers(gap) }), undefined);
  const full = cov();
  assert.match(fetchGateReason({
    rangeValid: true, coverage: full, nums: coverageNumbers(full),
  }) ?? '', /Keine Lücken/);
  assert.equal(fetchGateReason({
    mappingReason: 'keine Zuordnung', rangeValid: true, coverage: gap, nums: coverageNumbers(gap),
  }), 'keine Zuordnung');
});

// Fixplan §3: getrennte Listing-Evidenz — Anzeige und Freigabe lesen
// denselben Beleg; Abruf nur bei fehlendem Listing (spot), nie bei
// Lesefehler oder fehlender Registrierung.
test('fetch gate: listing evidence states separate corrections', () => {
  const missing = cov({ denominatorOk: false, listingState: 'missing_listing', observedSlots: 2, reason: 'Listing-Datum fehlt.' });
  assert.equal(listingMissing(missing), true);
  // Bestätigter Umfang ohne Nenner bleibt sichtbar (Fixplan §3).
  assert.equal(coverageNumbers(missing).observed, 2);
  assert.equal(fetchGateReason({
    rangeValid: true, coverage: missing, nums: coverageNumbers(missing), allowUnconfirmed: true,
  }), undefined);
  const readErr = cov({ denominatorOk: false, listingState: 'read_error', observedSlots: 2 });
  assert.equal(listingMissing(readErr), false);
  assert.match(fetchGateReason({
    rangeValid: true, coverage: readErr, nums: coverageNumbers(readErr), allowUnconfirmed: true,
  }) ?? '', /nicht lesbar/);
  const unreg = cov({ denominatorOk: false, listingState: 'not_registered', observedSlots: 2 });
  assert.match(fetchGateReason({
    rangeValid: true, coverage: unreg, nums: coverageNumbers(unreg), allowUnconfirmed: true,
  }) ?? '', /nicht registriert/);
  // Legacy-Antwort ohne listingState: der alte Reason-Satz zählt als missing.
  const legacy = cov({ denominatorOk: false, observedSlots: 0, reason: 'Listing-Datum fehlt. Gespeicherte Minuten sind bestätigt' });
  assert.equal(listingMissing(legacy), true);
});

test('preview gate requires snapshot ids and fields', () => {
  const resolved = { mode: 'latest', ids: ['snap_a'], items: [], primary: undefined };
  assert.equal(previewGateReason({
    rangeValid: true, catalogCount: 7, selectedCount: 2, resolved,
  }), undefined);
  assert.match(previewGateReason({
    rangeValid: true, catalogCount: 7, selectedCount: 2,
    resolved: { mode: 'single', ids: [], items: [], note: 'Stand liegt nicht im gewählten Zeitraum' },
  }) ?? '', /nicht im gewählten Zeitraum/);
});

test('export gate passes only with quality pass, full catalog and full preview', () => {
  const nums = coverageNumbers(cov());
  const preview = { qualityDecision: 'pass', rows: 60 };
  assert.equal(exportGateReason({ rangeValid: true, preview, previewStale: false, nums }), undefined);
  assert.match(exportGateReason({
    rangeValid: true, preview: { ...preview, qualityDecision: 'fail:coverage' }, previewStale: false, nums,
  }) ?? '', /Qualität fail/);
  const gapNums = coverageNumbers(cov({ observedSlots: 50, gaps: [{ start: 'a', end: 'b' }] }));
  assert.match(exportGateReason({
    rangeValid: true, preview, previewStale: false, nums: gapNums,
  }) ?? '', /nicht vollständig gedeckt/);
  // Green catalog + older incomplete stand: fewer preview rows than slots.
  assert.match(exportGateReason({
    rangeValid: true, preview: { qualityDecision: 'pass', rows: 30 }, previewStale: false, nums,
  }) ?? '', /unvollständiger Stand/);
  assert.match(exportGateReason({
    rangeValid: true, preview: undefined, previewStale: true, nums,
  }) ?? '', /Datenstand geändert/);
});
