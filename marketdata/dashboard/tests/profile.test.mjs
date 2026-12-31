// Deterministische Verträge für Profilbindung, Feldangebot, Belegung und
// die zwei Ladeaktionen (infokarte-profilbestand §§1–4).
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  effectiveSelectedFields, fieldOccupancyText, hasMissingWork, offeredProfileFields,
  PROFILES, profileLoadGates, profileSelectionKey, profileStockDisplay, stockIsLoading,
} from '../src/components/infocard/profile.ts';

const catalog = [
  { fieldId: 'bybit/bars/v1/list/0/openTime', path: '/result/list/0/0', types: ['string'], unit: 'ms', status: 'selected' },
  { fieldId: 'bybit/bars/v1/list/1/open', path: '/result/list/1/1', types: ['string'], unit: 'quote', status: 'selected' },
  { fieldId: 'bybit/bars/v1/list/5/volume', path: '/result/list/5/5', types: ['string'], unit: 'base', status: 'selected' },
  { fieldId: 'bybit/bars/v1/list/6/turnover', path: '/result/list/6/6', types: ['string'], unit: 'quote', status: 'selected' },
  { fieldId: 'bybit/bars/v1/list/7/fundingRate', path: '/result/list/7/7', types: ['string'], unit: 'ratio', status: 'selected' },
];
const rules = ['openTime', 'seriesId', 'open', 'high', 'low', 'close', 'volume', 'turnover'].map((field) => ({
  field, storable: true, unit: field === 'volume' ? 'base' : 'quote',
}));
const base = {
  seriesId: 'instr_spot_BTCUSDT', providerId: 'bybit', capabilityId: 'bybit.spot.bars.pt1m',
  profile: 'new-csv', range: { start: '2026-01-01T00:00:00Z', end: '2026-01-01T00:10:00Z' }, fieldIds: [],
};

const stock = (over = {}) => ({
  target: { providerId: 'bybit', capabilityId: 'bybit.spot.bars.pt1m', seriesId: 'instr_spot_BTCUSDT', interval: 'PT1M', profile: 'new-csv', fieldSchema: [] },
  status: 'ready', reason: '', rows: 10, duplicates: 0, occupied: [], expectedSlots: 10, observedSlots: 10,
  denominatorOk: true, gaps: [], coverage: '1', listingState: 'confirmed', signatures: [], fields: [], publications: [], fieldRules: rules,
  ...over,
});

// WHY ml-parquet ist eine datensatzspezifische A6-Projektion, kein
// allgemeines Infokarten-Ziel; die Karte bietet genau zwei Profile an.
test('infocard offers only parquet and new-csv', () => {
  assert.deepEqual(PROFILES.map((p) => p.id), ['parquet', 'new-csv']);
});

test('profileSelectionKey binds every target dimension', () => {
  const k = profileSelectionKey(base);
  assert.notEqual(k, profileSelectionKey({ ...base, profile: 'parquet' }));
  assert.notEqual(k, profileSelectionKey({ ...base, seriesId: 'instr_spot_ETHUSDT' }));
  assert.notEqual(k, profileSelectionKey({ ...base, range: { start: '2026-01-01T00:05:00Z', end: '2026-01-01T00:10:00Z' } }));
  assert.notEqual(k, profileSelectionKey({ ...base, fieldIds: ['open', 'turnover'] }));
  assert.equal(profileSelectionKey({ ...base, fieldIds: ['turnover', 'open'] }),
    profileSelectionKey({ ...base, fieldIds: ['open', 'turnover'] }));
});

test('offered fields follow adapter catalog and profile storage rules', () => {
  const offered = offeredProfileFields(catalog, rules);
  assert.deepEqual(offered.available, ['openTime', 'seriesId', 'open', 'volume', 'turnover', 'fundingRate']);
  assert.equal(offered.storable.includes('turnover'), true);
  assert.equal(offered.blocked.length, 1);
  assert.equal(offered.blocked[0].field, 'fundingRate');
  assert.match(offered.blocked[0].reason, /nicht definiert/);
  assert.equal(offered.units.volume, 'base');
});

test('turnover is selected by default and deliberate deselection persists', () => {
  const offered = offeredProfileFields(catalog, rules);
  const def = effectiveSelectedFields(null, offered);
  assert.equal(def.includes('turnover'), true);
  assert.equal(def.includes('fundingRate'), false);
  const deselected = effectiveSelectedFields(def.filter((n) => n !== 'turnover'), offered);
  assert.equal(deselected.includes('turnover'), false);
  assert.equal(deselected.includes('openTime'), true);
  assert.equal(deselected.includes('seriesId'), true);
  // Kein Turnover im Adapterkatalog → nicht in der Liste und nicht gewählt.
  const noTurnover = offeredProfileFields(catalog.filter((f) => !f.fieldId.endsWith('/turnover')), rules);
  assert.equal(noTurnover.available.includes('turnover'), false);
  assert.equal(effectiveSelectedFields(null, noTurnover).includes('turnover'), false);
});

test('field occupancy distinguishes zero, missing values, missing column and read failure', () => {
  assert.equal(fieldOccupancyText({ field: 'turnover', state: 'present', presentValues: 10, nullValues: 0, missingValues: 0, observedRows: 10, columnObserved: true }), '10/10 belegt');
  assert.equal(fieldOccupancyText({ field: 'turnover', state: 'missing_values', presentValues: 8, nullValues: 0, missingValues: 2, observedRows: 10, columnObserved: true }), '8/10 belegt · 2 fehlend');
  assert.match(fieldOccupancyText({ field: 'turnover', state: 'missing_column', presentValues: 0, nullValues: 0, missingValues: 0, observedRows: 10, columnObserved: false }), /Feldspalte fehlt/);
  assert.match(fieldOccupancyText({ field: 'turnover', state: 'unavailable', presentValues: 0, nullValues: 0, missingValues: 0, observedRows: 0, reason: 'CAS beschädigt', columnObserved: false }), /CAS beschädigt/);
});

test('missing load has no work on full selection; unknown denominator never triggers silent fetch', () => {
  const full = stock({ fields: [{ field: 'turnover', state: 'present', presentValues: 10, nullValues: 0, missingValues: 0, observedRows: 10, columnObserved: true }] });
  assert.equal(hasMissingWork(full, ['turnover']), false);
  assert.match(profileLoadGates({ stock: full, selected: ['turnover'], rangeValid: true }).missingReason, /Keine fehlenden/);
  assert.equal(profileLoadGates({ stock: full, selected: ['turnover'], rangeValid: true }).fullReason, undefined);
  const partial = stock({ gaps: [{ start: '2026-01-01T00:05:00Z', end: '2026-01-01T00:07:00Z' }] });
  assert.equal(hasMissingWork(partial, ['turnover']), true);
  const unknown = stock({ denominatorOk: false, reason: 'Kein bestätigter Handelsbeginn.' });
  assert.match(profileLoadGates({ stock: unknown, selected: ['turnover'], rangeValid: true }).missingReason, /Sollmenge unbekannt/);
  const broken = stock({ status: 'unavailable', reason: 'Artefakt nicht lesbar' });
  assert.match(profileLoadGates({ stock: broken, selected: ['turnover'], rangeValid: true }).fullReason, /nicht lesbar/);
});

test('disabled queries never freeze the card in checking state', () => {
  assert.equal(stockIsLoading({ fieldsPending: true, fieldsFetching: false, stockPending: true, stockFetching: false }), false);
  assert.equal(stockIsLoading({ fieldsPending: false, fieldsFetching: false, stockPending: true, stockFetching: true }), true);
  assert.equal(stockIsLoading({ fieldsPending: true, fieldsFetching: true, stockPending: true, stockFetching: false }), true);
});

test('Go nil slices serialize as null and are handled without crashing', () => {
  const nilStock = stock({ gaps: null, occupied: null, signatures: null, publications: null, fields: null, denominatorOk: false });
  assert.doesNotThrow(() => profileStockDisplay(nilStock));
  assert.equal(hasMissingWork(nilStock, ['turnover']), false);
  assert.equal(profileStockDisplay(nilStock).gapsText, '');
});

test('stock display separates confirmed gaps, empty stock and unknown denominator', () => {
  const gaps = profileStockDisplay(stock({ observedSlots: 8, gaps: [{ start: '2026-01-01T00:08:00Z', end: '2026-01-01T00:10:00Z' }] }));
  assert.equal(gaps.kind, 'gap');
  assert.match(gaps.headline, /8 von 10/);
  assert.match(gaps.gapsText, /00:08–00:10/);
  const before = profileStockDisplay(stock({ rows: 0, observedSlots: 0, expectedSlots: 0 }));
  assert.match(before.headline, /Kein Bestand im gewählten Profil/);
  const unknown = profileStockDisplay(stock({ denominatorOk: false, reason: 'Listenstart fehlt' }));
  assert.equal(unknown.kind, 'unknown');
  assert.match(unknown.detail, /Listenstart fehlt/);
});
