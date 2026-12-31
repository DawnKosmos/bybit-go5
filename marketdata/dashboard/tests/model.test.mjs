// Deterministic contract tests for the InfoCard rules (plan §4.1):
// newest-wins snapshot resolution, unknown-is-not-red coverage and
// field presence where 0 excluded counts as present. Why .mjs: Node 26
// strips types from the imported .ts module directly, no extra deps.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  outsideWindowBounds, resolveSnapshots,
  sectionState, summarizeSections,
} from '../src/components/infocard/model.ts';
// WHY Direktimporte: coverageDisplay/aggregatePresence leben in eigenen
// Modulen coverage.ts/presence.ts (Modularisieren statt kürzen);
// Node-ESM löst extensionlose Re-Exports nicht auf.
import { coverageDisplay } from '../src/components/infocard/coverage.ts';
import { aggregatePresence } from '../src/components/infocard/presence.ts';

const snap = (id, createdAt, start, end) => ({
  snapshotId: id, createdAt, start, end, barObjectCount: 1, bytes: 10,
});

test('resolveSnapshots latest pins disjoint chunks, newest wins overlap', () => {
  const list = [
    snap('new', '2026-01-02T00:00:00Z', '2026-01-01T01:00:00Z', '2026-01-01T03:00:00Z'),
    snap('old-overlap', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-01T02:00:00Z'),
    snap('disjoint', '2026-01-01T12:00:00Z', '2026-01-01T03:00:00Z', '2026-01-01T05:00:00Z'),
    snap('outside', '2026-01-03T00:00:00Z', '2026-01-05T00:00:00Z', '2026-01-06T00:00:00Z'),
  ];
  const r = resolveSnapshots(list, '2026-01-01T00:00:00Z', '2026-01-01T05:00:00Z', 'latest');
  assert.deepEqual(r.ids, ['new', 'disjoint']);
  assert.equal(r.primary?.snapshotId, 'new');
  assert.equal(r.note, undefined);
});

test('resolveSnapshots explicit older stand never supplemented by newer', () => {
  const list = [
    snap('new', '2026-01-02T00:00:00Z', '2026-01-01T03:00:00Z', '2026-01-01T05:00:00Z'),
    snap('old', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-01T02:00:00Z'),
  ];
  const r = resolveSnapshots(list, '2026-01-01T00:00:00Z', '2026-01-01T05:00:00Z', 'old');
  assert.equal(r.mode, 'single');
  assert.deepEqual(r.ids, ['old']);
  assert.equal(r.primary?.snapshotId, 'old');
});

test('resolveSnapshots explicit old stand outside window blocks with note', () => {
  const list = [snap('old', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-01T01:00:00Z')];
  const r = resolveSnapshots(list, '2026-01-02T00:00:00Z', '2026-01-02T01:00:00Z', 'old');
  assert.deepEqual(r.ids, []);
  assert.match(r.note ?? '', /nicht im gewählten Zeitraum/);
});

test('coverageDisplay unknown denominator is hatched, never red or green', () => {
  const d = coverageDisplay({
    seriesId: 's', window: { start: '2026-01-01T00:00:00Z', end: '2026-01-01T01:00:00Z' },
    gaps: [], evidenceIds: [], local: true, remoteStatus: 'NOT_RUN',
    denominatorOk: false, reason: 'unknown listing epoch: denominator unclear',
  });
  assert.equal(d.known, false);
  assert.deepEqual(d.segments, [{ kind: 'unknown', flex: 1 }]);
  assert.match(d.summary, /Bestand unbekannt/);
});

// Fixplan §3: auch ohne Nenner zeigt die Anzeige den bestätigten
// Umfang inklusive doppelte Slots — nur die Erwartung bleibt offen.
test('coverageDisplay unknown denominator keeps observed and duplicates visible', () => {
  const d = coverageDisplay({
    seriesId: 's', window: { start: '2026-01-01T00:00:00Z', end: '2026-01-01T01:00:00Z' },
    gaps: [], evidenceIds: [], local: true, remoteStatus: 'NOT_RUN',
    denominatorOk: false, listingState: 'missing_listing',
    observedSlots: 17, duplicates: 2, reason: 'Listing-Datum fehlt.',
  });
  assert.match(d.summary, /17 gespeicherte Minuten · 2 doppelt · Bestand unbekannt/);
});

test('coverageDisplay maps counts and gaps verbatim for a grid-aligned window', () => {
  const gapStart = '2026-01-01T00:20:00Z';
  const gapEnd = '2026-01-01T00:30:00Z';
  const d = coverageDisplay({
    seriesId: 's', window: { start: '2026-01-01T00:00:00Z', end: '2026-01-01T01:00:00Z' },
    gaps: [{ start: gapStart, end: gapEnd }], evidenceIds: [], local: true, remoteStatus: 'NOT_RUN',
    expectedSlots: 60, observedSlots: 50, duplicates: 0, denominatorOk: true, coverage: '0.83',
  });
  assert.equal(d.known, true);
  assert.equal(d.present, 50);
  assert.equal(d.missing, 10);
  assert.equal(d.segments.length, 3);
  assert.deepEqual(d.segments.map((s) => s.kind), ['ok', 'gap', 'ok']);
  assert.equal(d.segments[1].flex, 10);
  assert.equal(d.segments.reduce((n, s) => n + s.flex, 0), 60);
});

test('aggregatePresence: zero excluded is present, missing is red, no proof unknown', () => {
  const rows = [
    [{ seriesId: 's', metricId: 'field-missing', validCount: 5, excludedCount: 0, reason: 'missing=0 null=0 field=volume' }],
    [{ seriesId: 's', metricId: 'field-missing', validCount: 5, excludedCount: 2, reason: 'missing=2 null=0 field=turnover' }],
    [{ seriesId: 's', metricId: 'field-missing', validCount: 0, excludedCount: 0, reason: 'no observed rows' }],
  ];
  const out = aggregatePresence(rows, ['volume', 'turnover', 'open']);
  assert.deepEqual(out.map((p) => p.state), ['present', 'missing', 'unknown']);
});

// Fixplan §1: Abschnittszustände deterministisch aus Abfrage-Ergebnissen.
// WHY: Rückbau (z. B. Fehler wie "bereit" behandeln) muss hart fehlschlagen.
test('sectionState: loading ohne Daten, stale bei Fehler mit Daten, error ohne Daten', () => {
  assert.equal(sectionState({ isPending: true, isError: false, hasData: false, isEmpty: false }), 'loading');
  assert.equal(sectionState({ isPending: false, isError: true, hasData: true, isEmpty: false }), 'stale');
  assert.equal(sectionState({ isPending: false, isError: true, hasData: false, isEmpty: false }), 'error');
  assert.equal(sectionState({ isPending: false, isError: false, hasData: true, isEmpty: true }), 'empty');
  assert.equal(sectionState({ isPending: false, isError: false, hasData: true, isEmpty: false }), 'ready');
});

test('summarizeSections: Teilweise geprüft listet geprüfte und fehlende Abschnitte', () => {
  const s = summarizeSections({ Stände: 'ready', Bestand: 'error', Felder: 'empty', Belegung: 'loading' });
  assert.deepEqual(s.checked, ['Stände', 'Felder']);
  assert.deepEqual(s.missing, ['Bestand', 'Belegung']);
  const all = summarizeSections({ Stände: 'ready', Bestand: 'ready' });
  assert.deepEqual(all.missing, []);
});

// Fixplan §2: strukturierte Feldwerte schlagen den Reason-Text; alte
// Antworten ohne Struktur fallen nur bei eindeutig lesbarem Reason zurück.
test('aggregatePresence: structured counts win over reason, zero rows stay distinct', () => {
  const rows = [
    // Reason lügt (missing=9), strukturiert sagt 0/0 mit fieldId → vorhanden.
    [{ seriesId: 's', metricId: 'field-missing', validCount: 3, excludedCount: 0, fieldId: 'volume', missingCount: 0, nullCount: 0, observedRows: 3, reason: 'missing=9 null=9 field=volume' }],
    // 0-Zeilen-Zeile mit stabiler Feldkennung → "keine auswertbaren Zeilen".
    [{ seriesId: 's', metricId: 'field-missing', validCount: 0, excludedCount: 0, fieldId: 'open', missingCount: 0, nullCount: 0, observedRows: 0, reason: 'missing=0 null=0 field=open no observed rows' }],
    // Alte Antwort ohne Struktur, Reason eindeutig → Fallback greift.
    [{ seriesId: 's', metricId: 'field-missing', validCount: 4, excludedCount: 1, reason: 'missing=1 null=0 field=close' }],
  ];
  const out = aggregatePresence(rows, ['volume', 'open', 'close', 'high']);
  assert.deepEqual(out.map((p) => p.state), ['present', 'unknown', 'missing', 'unknown']);
  assert.match(out[1].text, /keine auswertbaren Zeilen/);
  assert.equal(out[1].observedRows, 0);
  assert.match(out[2].text, /missing=1, null=0/);
  assert.equal(out[3].text, 'unbekannt');
});

test('aggregatePresence: each (stand, field) contributes exactly once', () => {
  const row = { seriesId: 's', metricId: 'field-missing', validCount: 5, excludedCount: 1, fieldId: 'volume', missingCount: 1, nullCount: 0, observedRows: 6, reason: 'missing=1 null=0 field=volume' };
  // Dublette im selben Stand wird ignoriert; zweiter Stand zählt einmal dazu.
  const out = aggregatePresence([[row, row], [row]], ['volume']);
  assert.match(out[0].text, /fehlt \(2 von 12; missing=2, null=0\)/);
});

test('outsideWindowBounds: Grenzen nur, wenn alle Stände außerhalb liegen', () => {
  const list = [
    snap('a', '2026-01-01T00:00:00Z', '2026-01-05T00:00:00Z', '2026-01-05T01:00:00Z'),
    snap('b', '2026-01-02T00:00:00Z', '2026-01-03T00:00:00Z', '2026-01-03T02:00:00Z'),
  ];
  const b = outsideWindowBounds(list, '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z');
  assert.equal(b.start, '2026-01-03T00:00:00.000Z');
  assert.equal(b.end, '2026-01-05T01:00:00.000Z');
  // Ein schneidender Stand → keine Außen-Grenzen (Fenster trifft Bestand).
  assert.equal(outsideWindowBounds(list, '2026-01-03T00:00:00Z', '2026-01-04T00:00:00Z'), undefined);
  assert.equal(outsideWindowBounds([], '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z'), undefined);
});
