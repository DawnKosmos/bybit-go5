// Regression tests for Befunde B3/B4 handoff (2026-12-30 browser run):
// no view ever set sel.snapshotId, so Analyse/Chart/Kuration stayed
// dead. pickSnapshot is the pure handoff rule behind SnapshotPicker.
import test from 'node:test';
import assert from 'node:assert/strict';
import { pickSnapshot } from '../src/components/snapshotHandoff.ts';

const snap = (id, createdAt, start, end) => ({
  snapshotId: id, createdAt, start, end, barObjectCount: 1, bytes: 10,
});
const items = [
  snap('snap_new', '2026-01-03T00:00:00Z', '2026-01-02T00:00:00Z', '2026-01-03T00:00:00Z'),
  snap('snap_old', '2026-01-01T00:00:00Z', '2026-01-01T00:00:00Z', '2026-01-02T00:00:00Z'),
];

test('B3/B4: empty snapshotId hands off the newest stand of the series', () => {
  assert.equal(pickSnapshot({ seriesId: 's1', snapshotId: '' }, items), 'snap_new');
});

test('B3/B4: explicit snapshotId is never overwritten', () => {
  assert.equal(pickSnapshot({ seriesId: 's1', snapshotId: 'snap_old' }, items), undefined);
});

test('B3/B4: no series or no stands means no handoff (views stay visibly locked)', () => {
  assert.equal(pickSnapshot({ seriesId: '', snapshotId: '' }, items), undefined);
  assert.equal(pickSnapshot({ seriesId: 's1', snapshotId: '' }, []), undefined);
});
