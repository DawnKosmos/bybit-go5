// Verträge für Produktwissen an der Karte (plan §5): Zuordnung über die
// eindeutige Produktidentität, verifizierte Quellen, benannte Lücken.
import test from 'node:test';
import assert from 'node:assert/strict';
import { KLINE_SOURCE, productKnowledge, turnoverHelp } from '../src/components/infocard/productKnowledge.ts';

const inst = (over = {}) => ({
  instrumentId: 'instr_spot_BTCUSDT', symbol: 'BTCUSDT', status: 'Trading', version: 1,
  marketType: 'crypto-spot', baseAsset: 'BTC', quoteAsset: 'USDT', ...over,
});

test('verified asset identity yields description and issuer source', () => {
  const btc = productKnowledge(inst());
  assert.equal(btc.clearName, 'Bitcoin');
  assert.equal(btc.sources[0].url, 'https://bitcoin.org/');
  assert.equal(btc.editorialGap, undefined);
  const usdc = productKnowledge(inst({ instrumentId: 'instr_spot_USDCUSDT', symbol: 'USDCUSDT', baseAsset: 'USDC' }));
  assert.equal(usdc.clearName, 'USD Coin');
  assert.equal(usdc.sources[0].url, 'https://www.circle.com/usdc');
});

test('unverified issuer shows only secured facts and names the editorial gap', () => {
  const sol = productKnowledge(inst({ instrumentId: 'instr_spot_SOLUSDT', symbol: 'SOLUSDT', baseAsset: 'SOL' }));
  assert.equal(sol.clearName, 'Solana');
  assert.equal(sol.sources.length, 0);
  assert.match(sol.editorialGap, /redaktionelle Lücke/);
});

test('unknown market type is not assigned a crypto project', () => {
  const other = productKnowledge(inst({ instrumentId: 'instr_x', symbol: 'XAUUSD', marketType: undefined, baseAsset: undefined }));
  assert.equal(other.sources.length, 0);
  assert.match(other.editorialGap, /Marktart ist im Verzeichnis nicht angegeben/);
});

test('turnover help respects documented linear/inverse units and open spot unit', () => {
  const txt = turnoverHelp('bybit', 'crypto-spot', 'BTC', 'USDT');
  assert.match(txt, /linearen Verträgen in der Kurswährung/);
  assert.match(txt, /inversen Verträgen in der Basiswährung/);
  assert.match(txt, /Spotkerzen gibt die V5-Dokumentation keine eigene Turnover-Einheit an/);
  const other = turnoverHelp('binance', 'crypto-spot', 'BNB', 'USDT');
  assert.match(other, /nicht verifiziert/);
  assert.match(other, /gilt nur für Bybit-Instrumente/);
  assert.equal(KLINE_SOURCE.url, 'https://bybit-exchange.github.io/docs/v5/market/kline');
});
