// Produktwissen direkt an der Instrumentkarte (plan §5). WHY Zuordnung
// ausschließlich über die eindeutige Produktidentität (marketType +
// Basiswert-Ticker aus der registrierten Serie), nie über ähnlich
// geschriebene Symbole; nur verifizierte Emittenten-/Projektquellen.
import type { InstrumentRow } from '../../views/types';

export interface SourceLink { label: string; url: string }
export interface ProductKnowledge {
  clearName: string;
  description: string;
  sources: SourceLink[];
  editorialGap?: string;
}

// WHY genau diese Quellen wurden gegen die Emittenten-/Projektseiten
// geprüft; kein Eintrag für SOL, weil die Emittentenabfrage 429 lieferte.
const VERIFIED_CRYPTO: Readonly<Record<string, { description: string; sources: SourceLink[] }>> = {
  BTC: {
    description: 'Bitcoin ist ein dezentrales Zahlungsnetzwerk; die Einheit BTC wird direkt zwischen Teilnehmern übertragen.',
    sources: [{ label: 'bitcoin.org', url: 'https://bitcoin.org/' }],
  },
  ETH: {
    description: 'Ether (ETH) ist die native Währung von Ethereum, einer Plattform für Smart Contracts und dezentrale Anwendungen.',
    sources: [{ label: 'ethereum.org', url: 'https://ethereum.org/what-is-ether/' }],
  },
  ADA: {
    description: 'Cardano (ADA) ist eine Proof-of-Stake-Blockchain-Plattform für digitale Assets und Anwendungen.',
    sources: [{ label: 'cardano.org', url: 'https://cardano.org/' }],
  },
  USDT: {
    description: 'Tether (USDT) ist ein vom Emittenten Tether ausgegebener, an den US-Dollar gekoppelter Stablecoin.',
    sources: [{ label: 'tether.to', url: 'https://tether.to/en/' }],
  },
  USDC: {
    description: 'USD Coin (USDC) ist ein von Circle ausgegebener, an den US-Dollar gekoppelter Stablecoin.',
    sources: [{ label: 'circle.com', url: 'https://www.circle.com/usdc' }],
  },
};

const ASSET_NAMES: Readonly<Record<string, string>> = {
  BTC: 'Bitcoin', ETH: 'Ether', ADA: 'Cardano', SOL: 'Solana', USDT: 'Tether', USDC: 'USD Coin',
};

// WHY identitätsgebunden: nur crypto-spot mit eindeutigem Basiswert aus
// der Serie erhält eine verifizierte Projektbeschreibung; alles andere
// zeigt gesicherte Listendaten plus benannte redaktionelle Lücke.
export function productKnowledge(inst: InstrumentRow, providerId?: string): ProductKnowledge {
  const base = inst.baseAsset ?? '';
  const clearName = ASSET_NAMES[base] ?? inst.symbol;
  const verified = inst.marketType === 'crypto-spot' && Object.hasOwn(VERIFIED_CRYPTO, base)
    ? VERIFIED_CRYPTO[base]
    : undefined;
  if (verified) {
    return { clearName, description: verified.description, sources: verified.sources };
  }
  if (inst.marketType === 'crypto-spot' && base) {
    return {
      clearName,
      description: `${ASSET_NAMES[base] ?? base} (${base}) wird in dieser Instrumentenliste gegen ${inst.quoteAsset ?? 'die Kurswährung'} gehandelt.`,
      sources: [],
      editorialGap: `Für ${base} liegt keine verifizierte Projekt- oder Emittentenquelle vor (redaktionelle Lücke). Es werden nur gesicherte Angaben aus dem Instrumentenverzeichnis gezeigt.`,
    };
  }
  return {
    clearName: inst.symbol,
    description: inst.marketType === 'forex-spot'
      ? `${inst.baseAsset ?? 'Basiswährung'} wird gegen ${inst.quoteAsset ?? 'die Kurswährung'} gehandelt.`
      : `${inst.symbol} ist ein über ${providerId || 'den gewählten Anbieter'} gelistetes Instrument.`,
    sources: [],
    editorialGap: inst.marketType
      ? `Für diese Marktart (${inst.marketType}) liegt keine verifizierte Produktbeschreibung vor (redaktionelle Lücke).`
      : 'Für dieses Produkt liegt keine verifizierte Beschreibung vor (redaktionelle Lücke). Die Marktart ist im Verzeichnis nicht angegeben.',
  };
}

// WHY Bybit V5 dokumentiert die Turnover-Einheit für lineare Verträge in
// der Kurswährung und für inverse Verträge in der Basiswährung, nennt aber
// für Spot-Kerzen keine eigene Einheit — daher keine erfundene Einheit.
export function turnoverHelp(providerId?: string, marketType?: string, baseAsset?: string, quoteAsset?: string): string {
  const bybitNote = providerId === 'bybit'
    ? 'Umsatz laut Bybit V5 Get Kline: bei linearen Verträgen in der Kurswährung, bei inversen Verträgen in der Basiswährung. '
      + (marketType === 'crypto-spot'
        ? 'Für Bybit-Spotkerzen gibt die V5-Dokumentation keine eigene Turnover-Einheit an; sie bleibt hier bewusst offen.'
        : 'Die Einheit richtet sich nach der jeweiligen Marktart des Anbieters.')
    : 'Die Turnover-Einheit wird vom gewählten Anbieter bestimmt und ist hier nicht verifiziert; die Bybit-V5-Dokumentation gilt nur für Bybit-Instrumente.';
  return bybitNote + (baseAsset && quoteAsset ? ` Gehandelt wird ${baseAsset} gegen ${quoteAsset}.` : '');
}

export const KLINE_SOURCE: SourceLink = {
  label: 'Bybit V5 Get Kline',
  url: 'https://bybit-exchange.github.io/docs/v5/market/kline',
};
