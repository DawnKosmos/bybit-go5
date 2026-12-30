// Regression test for Befund B2 (2026-12-30 browser run): storage_get
// answers {logicalBytes, objects, reserveBytes} WITHOUT items; the
// stock view used to read `.items.length` off that answer and crashed
// to a white screen. These helpers are the exact read path now.
import test from 'node:test';
import assert from 'node:assert/strict';
import { catalogItems, storageTotals } from '../src/views/storage.ts';

test('B2: storage_totals shape has no items and never throws on undefined', () => {
  const storageAnswer = { logicalBytes: 12345, objects: 7, reserveBytes: 999 };
  assert.deepEqual(storageTotals(storageAnswer), {
    logicalBytes: 12345, objects: 7, reserveBytes: 999,
  });
  assert.deepEqual(storageTotals(undefined), { logicalBytes: 0, objects: 0, reserveBytes: 0 });
  assert.deepEqual(storageTotals(null), { logicalBytes: 0, objects: 0, reserveBytes: 0 });
});

test('B2: catalogItems tolerates the storage answer (no items) without throwing', () => {
  // This exact shape (storage_get result fed where items were read)
  // threw "Cannot read properties of undefined (reading 'length')".
  assert.deepEqual(catalogItems({ logicalBytes: 1, objects: 2, reserveBytes: 3 }), []);
  assert.deepEqual(catalogItems(undefined), []);
  assert.deepEqual(catalogItems(null), []);
  assert.deepEqual(catalogItems({}), []);
});

test('B2: catalogItems returns backend ObjectInfo rows (hash/bytes/kind)', () => {
  const rows = catalogItems({ items: [{ hash: 'abc', bytes: 42, kind: 'dataset' }] });
  assert.equal(rows.length, 1);
  assert.equal(rows[0].kind, 'dataset');
  assert.equal(rows[0].bytes, 42);
});
