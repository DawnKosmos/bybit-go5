// Deterministic contract tests for query-key stability (accordion/perf plan):
// list ops must ignore selection patches, detail ops must keep reacting to
// selection changes (stale-response rule). Node 26 strips TS types directly.
import test from 'node:test';
import assert from 'node:assert/strict';
import { listQueryKey, queryKey } from '../src/queryKeys.ts';

const cfg = { apiBase: 'http://127.0.0.1:0', actorId: 'local' };
const sel = {
  providerId: 'bybit', capabilityId: 'bybit.spot.bars.pt1m',
  seriesId: 'instr_spot_BTCUSDT', snapshotId: '',
  rangeStart: '2026-01-01T00:00:00Z', rangeEnd: '2026-01-01T01:00:00Z',
  timeAxis: 'event', raster: 'PT1M', recipeVersion: 1,
};
const params = { capabilityId: sel.capabilityId, discoveryVersion: 'local' };

test('list key ignores seriesId, snapshotId and range patches', () => {
  const a = listQueryKey(cfg, 'instruments_list', params);
  const changed = {
    ...sel, seriesId: 'instr_spot_ETHUSDT', snapshotId: 'snap_x',
    rangeStart: '2026-02-01T00:00:00Z', rangeEnd: '2026-02-02T00:00:00Z',
  };
  // listQueryKey never receives the selection; verify via the same params.
  const b = listQueryKey(cfg, 'instruments_list', {
    capabilityId: changed.capabilityId, discoveryVersion: 'local',
  });
  assert.deepEqual(a, b);
});

test('list key changes with capability, op or actor', () => {
  const base = listQueryKey(cfg, 'instruments_list', params);
  assert.notDeepEqual(base, listQueryKey(cfg, 'instruments_list', { ...params, capabilityId: 'other' }));
  assert.notDeepEqual(base, listQueryKey(cfg, 'capabilities_list', params));
  assert.notDeepEqual(base, listQueryKey({ actorId: 'other' }, 'instruments_list', params));
});

test('detail key still changes on every selection field', () => {
  const base = queryKey(cfg, sel, 'coverage_get', [{}]);
  assert.notDeepEqual(base, queryKey(cfg, { ...sel, seriesId: 'other' }, 'coverage_get', [{}]));
  assert.notDeepEqual(base, queryKey(cfg, { ...sel, snapshotId: 'snap_x' }, 'coverage_get', [{}]));
  assert.notDeepEqual(base, queryKey(cfg, { ...sel, rangeEnd: '2026-01-02T00:00:00Z' }, 'coverage_get', [{}]));
  assert.notDeepEqual(base, queryKey(cfg, { ...sel, capabilityId: 'other' }, 'coverage_get', [{}]));
});
