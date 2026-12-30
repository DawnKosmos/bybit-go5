import { ContextHelp } from '../ContextHelp';
import {
  fieldOccupancyText,
  type OfferedFields,
  type ProfileStockResult,
} from './profile';
import { KLINE_SOURCE, turnoverHelp } from './productKnowledge';
import { SkeletonLine } from './Skeleton';

// Gemeinsame Feldliste: Auswahl, Belegung, Einheit und kontextbezogene
// Hilfe an einem Ort (plan §3). WHY die Auswahl ist dieselbe wie die
// Ladeauswahl: kein getrennter Export-Zustand, keine stille Auslassung.
export function FieldPresence({
  offered, selected, toggleField, stock, loading, error, locked, providerId, marketType, baseAsset, quoteAsset,
}: {
  offered: OfferedFields;
  selected: string[];
  toggleField: (name: string) => void;
  stock?: ProfileStockResult;
  loading: boolean;
  error?: string;
  locked: boolean;
  providerId?: string;
  marketType?: string;
  baseAsset?: string;
  quoteAsset?: string;
}) {
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      <span className="md-context-row" style={{ display: 'inline-flex' }}>
        <span className="md-label">Feldauswahl und Belegung</span>
        <ContextHelp topic="Feldauswahl und Belegung">Die Liste zeigt nur Felder, die das Produkt anbietet. Die Belegung zählt gültige Werte im Verhältnis zu vorhandenen eindeutigen Datensätzen des gewählten Profils; 0 ist ein gültiger Wert. Ein gesperrtes Feld nennt den Grund der Profilbeschränkung.</ContextHelp>
      </span>
      {loading && <div className="md-label" role="status">Belegung wird geprüft …</div>}
      {loading && offered.available.length === 0 && (
        <div style={{ display: 'grid', gap: 4 }} aria-busy="true">
          <SkeletonLine width="45%" />
          <SkeletonLine width="55%" />
          <SkeletonLine width="40%" />
        </div>
      )}
      {error && <div className="md-err" role="alert">Feld-Belegung: {error}</div>}
      {stock?.status === 'unavailable' && !error && (
        <div className="md-err" role="alert">Feld-Belegung nicht lesbar: {stock.reason ?? 'Quelle nicht verfügbar'}</div>
      )}
      <div style={{ display: 'grid', gap: 3 }}>
        {offered.available.map((name) => {
          const st = stock?.fields?.find((f) => f.field === name);
          const blocked = offered.blocked.find((b) => b.field === name);
          const unit = offered.units[name];
          const tone = blocked ? 'md-warn'
            : st?.state === 'missing_values' || st?.state === 'unavailable' ? 'md-err'
              : st?.state === 'missing_column' || st?.state === 'empty' ? 'md-warn' : '';
          return (
            <div key={name} style={{ display: 'flex', gap: 8, alignItems: 'baseline', flexWrap: 'wrap' }}>
              <label style={{ minWidth: 92 }}>
                <input
                  type="checkbox"
                  checked={selected.includes(name)}
                  disabled={locked || Boolean(blocked) || name === 'openTime' || name === 'seriesId'}
                  onChange={() => toggleField(name)}
                />{' '}
                <span className="md-value tabular">{name}</span>
              </label>
              {unit && <span className="md-label" style={{ textTransform: 'none' }}>Einheit: {unit}</span>}
              {name === 'turnover' && (
                <span className="md-context-row" style={{ display: 'inline-flex' }}>
                  <ContextHelp topic="Umsatz (turnover)">
                    {turnoverHelp(providerId, marketType, baseAsset, quoteAsset)}
                    {providerId === 'bybit' && <> <a href={KLINE_SOURCE.url} target="_blank" rel="noreferrer">{KLINE_SOURCE.label}</a></>}
                  </ContextHelp>
                </span>
              )}
              {name !== 'turnover' && offered.help[name] && (
                <span className="md-context-row" style={{ display: 'inline-flex' }}>
                  <ContextHelp topic={`Feld ${name}`}>{offered.help[name]}</ContextHelp>
                </span>
              )}
              <span className={tone}>
                {blocked ? `Gesperrt: ${blocked.reason}` : loading ? 'Belegung wird geprüft …' : fieldOccupancyText(st)}
              </span>
              {!blocked && st?.reason && (st.state === 'unavailable' || st.state === 'missing_values') && (
                <span className="md-label" style={{ textTransform: 'none' }}>{st.reason}</span>
              )}
            </div>
          );
        })}
        {offered.available.length === 0 && !loading && (
          <div className="md-warn">Der Adapter meldet keine Felddefinitionen — keine Felder angeboten.</div>
        )}
      </div>
    </div>
  );
}
