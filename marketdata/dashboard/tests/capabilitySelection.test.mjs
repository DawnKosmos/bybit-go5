// Deterministische Verträge für das dynamische Inventar (Provider-Plan
// P2/§4.3, §4.5): Providerliste aus capabilities_list, Deep-Link vor
// Default, Providerwechsel setzt Auswahl zurück, Sperrgründe sichtbar.
import test from 'node:test';
import assert from 'node:assert/strict';
import {
  capabilityDisabledReason, firstExecutableBars, onProviderChange,
  providerIds, resolveSelection,
} from '../src/capabilitySelection.ts';

const rows = [
  {
    capabilityId: 'binance.spot.bars.pt1m', providerId: 'binance', status: 'offline-bedient',
    accessStatus: 'ready', family: 'bars', pipelineEnabled: true,
  },
  {
    capabilityId: 'bybit.spot.bars.pt1m', providerId: 'bybit', status: 'offline-bedient',
    accessStatus: 'ready', family: 'bars', pipelineEnabled: true,
  },
  {
    capabilityId: 'fred.series.observations', providerId: 'fred', status: 'implemented',
    accessStatus: 'access_required', disabledReason: 'env FRED_API_KEY fehlt', family: 'macro',
  },
];

const sel = (p = '', c = '') => ({
  providerId: p, capabilityId: c, seriesId: 's1', snapshotId: 'snap1',
  rangeStart: '', rangeEnd: '', timeAxis: 'event', raster: 'PT1M', recipeVersion: 1,
});

test('providerIds comes from inventory and is sorted', () => {
  assert.deepEqual(providerIds(rows), ['binance', 'bybit', 'fred']);
});

test('firstExecutableBars skips access_required and non-bars', () => {
  assert.equal(firstExecutableBars(rows).capabilityId, 'binance.spot.bars.pt1m');
  assert.match(capabilityDisabledReason(rows[2]), /FRED_API_KEY/);
  assert.match(capabilityDisabledReason({ ...rows[0], pipelineEnabled: false }), /Pipeline/);
});

test('resolveSelection: valid deep link wins, empty selection picks first executable bars', () => {
  assert.equal(resolveSelection(sel('bybit', 'bybit.spot.bars.pt1m'), rows).capabilityId, 'bybit.spot.bars.pt1m');
  const picked = resolveSelection(sel(), rows);
  assert.equal(picked.providerId, 'binance');
  assert.equal(picked.capabilityId, 'binance.spot.bars.pt1m');
  // Ungültiger Deep-Link wird nicht still auf bybit gesetzt, sondern
  // auf die erste ausführbare Capability des Inventars geführt.
  const invalid = resolveSelection(sel('bybit', 'fred.series.observations'), rows);
  assert.equal(invalid.providerId, 'binance');
  assert.equal(invalid.seriesId, '');
  assert.equal(invalid.snapshotId, '');
});

test('onProviderChange resets capability, series and snapshot', () => {
  const next = onProviderChange(sel('bybit', 'bybit.spot.bars.pt1m'), 'fred', rows);
  assert.equal(next.providerId, 'fred');
  assert.equal(next.capabilityId, 'fred.series.observations');
  assert.equal(next.seriesId, '');
  assert.equal(next.snapshotId, '');
});

// WHY volles Inventar (P4-P6 + Binance.US): sichert, dass alle sechs
// Provider aus capabilities_list sichtbar sind, Binance.US eine eigene
// ausführbare Bars-Capability hat und blocked-Einträge nie startfähig sind.
test('full inventory lists all six providers and keeps blocked entries disabled', () => {
  const full = [
    ...rows,
    {
      capabilityId: 'binance.us.spot.bars.pt1m', providerId: 'binance.us',
      status: 'offline-bedient', accessStatus: 'ready', family: 'bars', pipelineEnabled: true,
    },
    {
      capabilityId: 'hydromancer.hyperliquid.bars.pt1s', providerId: 'hydromancer',
      status: 'blocked', accessStatus: 'blocked',
      disabledReason: 'Vertrag nicht primär verifiziert', family: 'bars', pipelineEnabled: false,
    },
    {
      capabilityId: 'dukascopy.fx.ticks', providerId: 'dukascopy',
      status: 'blocked', accessStatus: 'blocked',
      disabledReason: 'Kostenbudget offen', family: 'ticks', pipelineEnabled: false,
    },
  ];
  assert.deepEqual(providerIds(full), ['binance', 'binance.us', 'bybit', 'dukascopy', 'fred', 'hydromancer']);
  assert.equal(onProviderChange(sel(), 'binance.us', full).capabilityId, 'binance.us.spot.bars.pt1m');
  assert.equal(onProviderChange(sel(), 'binance.us', full).seriesId, '');
  assert.match(capabilityDisabledReason(full[4]), /Vertrag/);
  assert.match(capabilityDisabledReason(full[5]), /Kostenbudget/);
});
