import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useMemo, useRef, useState } from 'react';
import { call, type DashboardConfig, type Selection } from '../../api';
import type { InstrumentRow } from '../../views/types';
import { UtcRangePicker } from '../Common';
import { ContextHelp } from '../ContextHelp';
import { FieldPresence } from './FieldPresence';
import { InfoActions } from './InfoActions';
import { StockBar } from './StockBar';
import { errLabel } from './file';
import type { FieldInfo, RangeParam } from './model';
import {
  effectiveSelectedFields, offeredProfileFields, profileSelectionKey, PROFILES,
  stockIsLoading, type ProfileStockResult,
} from './profile';
import { KLINE_SOURCE, productKnowledge } from './productKnowledge';

export interface InfoCardProps {
  cfg: DashboardConfig;
  sel: Selection;
  patch: (p: Partial<Selection>) => void;
  instrument: InstrumentRow;
  capabilityId: string;
  onClose: () => void;
}

// Instrument-Infokarte (infokarte-profilbestand §§1–5): Profil und
// Feldauswahl steuern gemeinsam Bestandsbalken und die zwei Ladeaktionen.
// WHY keine snapshots_list/coverage_get/quality_get mehr als Bestandsbeleg:
// nur profile_stock_get misst den dauerhaft gespeicherten Zielstand (§2).
export function InfoCard({ cfg, sel, patch, instrument, capabilityId, onClose }: InfoCardProps) {
  const seriesId = instrument.instrumentId;
  const providerId = sel.providerId;
  const range: RangeParam = { start: sel.rangeStart, end: sel.rangeEnd };
  const [profile, setProfile] = useState('parquet');
  const [selectedOverride, setSelectedOverride] = useState<string[] | null>(null);
  const { baseAsset, quoteAsset, marketType, priceTick, minOrderAmount } = instrument;
  const knowledge = productKnowledge(instrument, providerId);

  // WHY Bindung kommt aus dem gewählten Provider/des Assets und der
  // Capability (instruments_list); keine Bybit-spezifische Hartcodierung.
  // Fehlende/konfliktierende Bindung meldet der Server als
  // profile_stock_get.status=unavailable mit konkreter Ursache (§2).
  const bindingReason = !providerId ? 'Provider nicht gewählt.'
    : !capabilityId ? 'Capability nicht gewählt.' : undefined;
  const rangeValid = Date.parse(range.end) > Date.parse(range.start);

  // WHY statischer Adapterkatalog mit kurzer staleTime: explizite
  // Invalidierung nach dem Laden holt ihn sofort neu, beim Öffnen wartet
  // die Karte nicht unnötig auf denselben Katalog.
  const fields = useQuery({
    queryKey: ['infocard', cfg.actorId, 'fields_list', capabilityId],
    staleTime: 300_000,
    enabled: !bindingReason && Boolean(capabilityId),
    queryFn: ({ signal }) => call<{ items: FieldInfo[] }>(cfg, 'fields_list', {
      capabilityId, discoveryVersion: 'local',
    }, signal),
  });
  const catalog = useMemo(() => fields.data?.items ?? [], [fields.data]);

  const baseParams = useMemo(() => ({
    seriesId, providerId, capabilityId, profile, range,
  }), [seriesId, providerId, capabilityId, profile, range.start, range.end]);
  const baseKey = ['infocard', cfg.actorId, 'profile_stock_get', profileSelectionKey({
    ...baseParams, fieldIds: [],
  })] as const;

  // WHY ohne fieldIds liefert profile_stock_get die Standardfelder und
  // zugleich die Profilregeln — damit bricht die Abhängigkeit zwischen
  // Feldangebot und Zielschlüssel ohne eine zweite invented Quelle.
  const baseStock = useQuery({
    queryKey: baseKey,
    staleTime: 0,
    enabled: fields.isSuccess && !bindingReason && rangeValid,
    queryFn: ({ signal }) => call<ProfileStockResult>(cfg, 'profile_stock_get', baseParams, signal),
  });

  const offered = useMemo(
    () => offeredProfileFields(catalog, baseStock.data?.fieldRules ?? []),
    [catalog, baseStock.data?.fieldRules],
  );
  const selected = useMemo(
    () => effectiveSelectedFields(selectedOverride, offered),
    [selectedOverride, offered],
  );
  const selectedKey = selected.join(',');
  const defaultKey = offered.storable.join(',');
  const custom = selectedKey !== defaultKey;

  const customParams = useMemo(() => ({ ...baseParams, fieldIds: selected }), [baseParams, selected]);
  const customKey = ['infocard', cfg.actorId, 'profile_stock_get', profileSelectionKey({
    ...baseParams, fieldIds: selected,
  })] as const;
  const customStock = useQuery({
    queryKey: customKey,
    staleTime: 0,
    enabled: custom && fields.isSuccess && !bindingReason && rangeValid,
    queryFn: ({ signal }) => call<ProfileStockResult>(cfg, 'profile_stock_get', customParams, signal),
  });

  // WHY exakt eine Antwort pro Auswahl: die eigene Abfrage gilt nur bei
  // bewusst abgewählten Feldern, sonst die Standardabfrage (§3).
  const active = custom ? customStock : baseStock;
  const stock = active.data;
  // WHY stockIsLoading (profile.ts): deaktivierte React-Queries bleiben
  // isPending=true und würden die Karte dauerhaft in „wird geprüft" halten.
  const activeStockQuery = custom ? customStock : baseStock;
  const loading = stockIsLoading({
    fieldsPending: fields.isPending, fieldsFetching: fields.isFetching,
    stockPending: activeStockQuery.isPending, stockFetching: activeStockQuery.isFetching,
  });
  const staleReason = active.isError && active.data !== undefined
    ? 'Zielbestand ist veraltet (Abfrage fehlgeschlagen) — erst erneut prüfen.'
    : undefined;
  const stockError = active.error ? errLabel(active.error) : fields.error ? errLabel(fields.error) : undefined;
  const lockReason = staleReason ?? (fields.error ? `Feldkatalog nicht lesbar: ${errLabel(fields.error)}` : undefined);

  const qc = useQueryClient();
  const activeRef = useRef({ key: custom ? customKey : baseKey, params: custom ? customParams : baseParams });
  activeRef.current = { key: custom ? customKey : baseKey, params: custom ? customParams : baseParams };
  // WHY direktes Nachlesen über denselben Schlüssel: nach profile_load
  // wartet die Karte auf die bestätigte neue Antwort, bevor sie Erfolg
  // meldet (plan §4.4).
  const refreshStock = async (): Promise<ProfileStockResult | undefined> => {
    const { key, params } = activeRef.current;
    try {
      return await qc.fetchQuery<ProfileStockResult>({
        queryKey: key,
        queryFn: ({ signal }) => call(cfg, 'profile_stock_get', params, signal),
      });
    } catch {
      return undefined;
    }
  };

  // WHY bewusste Abwahl bleibt über Bestandsabfragen hinweg erhalten;
  // ein Profilwechsel filtert nur nicht mehr speicherbare Felder heraus.
  useEffect(() => {
    setSelectedOverride((cur) => (cur === null ? null : cur.filter((f) => offered.storable.includes(f))));
  }, [profile]);

  const toggleField = (name: string) => {
    setSelectedOverride((cur) => {
      const base = cur ?? offered.storable;
      return base.includes(name) ? base.filter((f) => f !== name) : [...base, name];
    });
  };

  const loadBaseKey = profileSelectionKey({ ...baseParams, fieldIds: selected });

  return (
    <section
      aria-label={`Infokarte ${instrument.symbol}`}
      className="md-infocard"
      style={{
        display: 'grid', gap: 10, padding: 12, border: '1px solid var(--active)',
        borderRadius: 4, background: 'var(--surface-2)',
      }}
    >
      <div style={{ display: 'flex', gap: 8, alignItems: 'baseline', flexWrap: 'wrap' }}>
        <strong>{instrument.symbol}</strong>
        <span>{knowledge.clearName}</span>
        <span className={instrument.status === 'Trading' ? '' : 'md-warn'}>
          {instrument.status === 'Trading' ? 'Handel aktiv' : instrument.status}
        </span>
        <button className="md-btn" style={{ marginLeft: 'auto' }} onClick={onClose}>Infokarte schließen</button>
      </div>

      <div style={{ display: 'grid', gap: 4, fontSize: 12 }}>
        <div>{knowledge.description}</div>
        {knowledge.editorialGap && <div className="md-warn" role="status">{knowledge.editorialGap}</div>}
        {knowledge.sources.length > 0 && (
          <div className="md-label" style={{ textTransform: 'none' }}>
            Quellen: {knowledge.sources.map((s, i) => (
              <span key={s.url}>
                {i > 0 ? ' · ' : ''}<a href={s.url} target="_blank" rel="noreferrer">{s.label}</a>
              </span>
            ))}
          </div>
        )}
        <div className="md-context-row" style={{ display: 'inline-flex', alignItems: 'baseline' }}>
          <span className="md-label">Listing UTC</span>
          <ContextHelp topic="Listing UTC">Zeitpunkt, ab dem dieses Paar am Handelsplatz gelistet war. Das Instrumentenverzeichnis liefert hier kein Startdatum; die erste lokal gespeicherte Minute belegt nur, dass für diesen Zeitpunkt Daten vorliegen.</ContextHelp>
          <span className="md-value">{instrument.listingEpoch || 'Kein bestätigter Handelsstart (Quelle: Instrumentenverzeichnis)'}</span>
        </div>
        {priceTick && <div>Kleinster Preisschritt · {priceTick} {quoteAsset}</div>}
        {minOrderAmount && <div>Mindestwert einer Order · {minOrderAmount} {quoteAsset}</div>}
        <div className="md-context-row" style={{ display: 'inline-flex', alignItems: 'baseline' }}>
          <span>Umsatz-Einheit</span>
          <ContextHelp topic="Umsatz (turnover)">
            Siehe Feldhilfe zu turnover
            {providerId === 'bybit' && <> · Originalquelle <a href={KLINE_SOURCE.url} target="_blank" rel="noreferrer">{KLINE_SOURCE.label}</a></>}
          </ContextHelp>
        </div>
        <details>
          <summary className="md-label" style={{ cursor: 'pointer' }}>Technische Details</summary>
          <div style={{ display: 'grid', gap: 2, paddingTop: 4 }}>
            <div>Interne ID: <span className="tabular">{seriesId}</span></div>
            <div>Version: <span className="tabular">{instrument.version}</span> · Capability: <span className="tabular">{capabilityId || '—'}</span></div>
            <div>{marketType === 'crypto-spot' ? 'Krypto-Spotmarkt · Bybit' : marketType === 'forex-spot' ? 'Devisen-Kassamarkt' : 'Marktart nicht angegeben'}</div>
          </div>
        </details>
      </div>

      {bindingReason && <div className="md-warn" role="alert">{bindingReason}</div>}

      <UtcRangePicker
        start={sel.rangeStart}
        end={sel.rangeEnd}
        onChange={(rangeStart, rangeEnd) => patch({ rangeStart, rangeEnd })}
      />

      <label style={{ display: 'flex', gap: 8, alignItems: 'center' }}>
        <span className="md-label">Profil</span>
        <select aria-label="Profil" value={profile} onChange={(e) => { setProfile(e.target.value); setSelectedOverride(null); }}>
          {PROFILES.map((p) => <option key={p.id} value={p.id}>{p.label}</option>)}
        </select>
        <ContextHelp topic="Profil">Das gewählte Profil bestimmt sowohl den oben angezeigten Bestand als auch das Speicherziel der beiden Ladeaktionen. Bestände verschiedener Profile sind unabhängig.</ContextHelp>
      </label>

      <StockBar stock={stock} profile={profile} loading={loading} stale={Boolean(staleReason)} blockReason={bindingReason} />

      <FieldPresence
        offered={offered}
        selected={selected}
        toggleField={toggleField}
        stock={stock}
        loading={loading}
        error={stockError ?? bindingReason}
        locked={Boolean(bindingReason)}
        providerId={providerId}
        marketType={marketType}
        baseAsset={baseAsset}
        quoteAsset={quoteAsset}
      />

      <InfoActions
        cfg={cfg}
        seriesId={seriesId}
        providerId={providerId}
        capabilityId={capabilityId}
        profile={profile}
        range={range}
        selected={selected}
        loadBaseKey={loadBaseKey}
        stock={stock}
        stockLoading={loading}
        bindingReason={bindingReason}
        staleReason={lockReason}
        refreshStock={refreshStock}
      />
    </section>
  );
}
