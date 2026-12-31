// Deterministic tests for accordion single-open state and scroll anchoring
// (infocard accordion plan). Node 26 strips TS types from the imported .ts.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  adjustScrollTop, clampScrollTop, nextOpenId, rowElementId,
} from '../src/components/infocard/accordion.ts';

test('nextOpenId keeps exactly one card open and toggles the same row closed', () => {
  assert.equal(nextOpenId('', 'bybit.spot.bars.pt1m'), 'bybit.spot.bars.pt1m');
  assert.equal(nextOpenId('bybit.spot.bars.pt1m', 'instr_spot_ETHUSDT'), 'instr_spot_ETHUSDT');
  assert.equal(nextOpenId('instr_spot_ETHUSDT', 'instr_spot_ETHUSDT'), '');
});

test('adjustScrollTop preserves exact scrollTop when the row did not move', () => {
  assert.equal(adjustScrollTop(120, 120, 437), 437);
  assert.equal(adjustScrollTop(0, 0, 0), 0);
});

test('adjustScrollTop compensates collapsed card above and clamps at zero', () => {
  // Row moved up by 80px (card above collapsed): scroll up by 80 to keep
  // the row visually fixed.
  assert.equal(adjustScrollTop(120, 40, 437), 357);
  // Row moved up beyond current scroll: clamp to 0 instead of negative.
  assert.equal(adjustScrollTop(140, 40, 30), 0);
  assert.equal(clampScrollTop(-12.4), 0);
});

test('rowElementId is stable for instrument ids', () => {
  assert.equal(rowElementId('instr_spot_BTCUSDT'), 'infocard-row-instr_spot_BTCUSDT');
});
