import { ContextHelp } from '../ContextHelp';
import { profileStockDisplay, type ProfileStockResult } from './profile';
import { SkeletonLine } from './Skeleton';

// Bestandsbalken für den gewählten Profilstand (plan §2): grün = belegte
// Slots, rot = bestätigte Lücken, schraffiert = unbekannte Sollmenge.
// WHY der aktive Profilname steht am Balken: derselbe Balken bezieht sich
// ausschließlich auf das gewählte Ziel, nie auf Rohdaten oder andere Profile.
const HELP = 'Der Balken zeigt den gespeicherten Bestand des gewählten Profils im gewählten Zeitraum. Grün sind belegte Datensätze, rot bestätigte Lücken. Bei Schraffur ist die Sollmenge nicht belegt und wird nicht geraten.';

export function StockBar({
  stock, profile, loading, stale, blockReason,
}: {
  stock?: ProfileStockResult;
  profile: string;
  loading?: boolean;
  stale?: boolean;
  blockReason?: string;
}) {
  const label = (
    <span className="md-context-row" style={{ display: 'inline-flex' }}>
      <span className="md-label">Bestand im Profil {profile}</span>
      <ContextHelp topic="Bestand im gewählten Profil">{HELP}</ContextHelp>
    </span>
  );
  if (loading) {
    return (
      <div style={{ display: 'grid', gap: 4 }} aria-busy="true" role="status">
        {label}
        <div className="md-label">Bestand wird geprüft …</div>
        <SkeletonLine height={18} />
        <SkeletonLine width="60%" />
      </div>
    );
  }
  // WHY Lesefehler vor jedem Balken: eine nicht lesbare Quelle ist kein
  // Nullbestand und keine unbekannte Sollmenge (plan §2).
  if (stock?.status === 'unavailable') {
    return (
      <div style={{ display: 'grid', gap: 4 }} role="alert">
        {label}
        <div className="md-err">Bestand nicht lesbar: {stock.reason ?? 'Quelle nicht verfügbar'}</div>
      </div>
    );
  }
  if (!stock) {
    return (
      <div style={{ display: 'grid', gap: 4 }} role="alert">
        {label}
        <div className="md-err">
          {blockReason ? `Bestand nicht geprüft: ${blockReason}` : 'Bestand nicht geprüft — Aktionen bleiben gesperrt.'}
        </div>
      </div>
    );
  }
  const d = profileStockDisplay(stock);
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      {label}
      {stale && <div className="md-warn" role="alert">Angezeigter Bestand ist veraltet — Aktualisierung fehlgeschlagen; Aktionen bleiben gesperrt.</div>}
      <div
        role="img"
        aria-label={`Bestand Profil ${profile}: ${d.headline}`}
        title={d.headline}
        style={{
          display: 'flex', height: 18, border: '1px solid var(--line)',
          overflow: 'hidden', background: 'var(--surface)',
        }}
      >
        {d.segments.map((s, i) => (
          <div
            key={i}
            className={s.kind === 'unknown' ? 'md-hatch' : undefined}
            style={{
              flexGrow: s.flex, flexBasis: 0, minWidth: 0,
              background: s.kind === 'ok' ? 'var(--positive)'
                : s.kind === 'gap' ? 'var(--red)' : undefined,
            }}
          />
        ))}
      </div>
      <div className={`tabular ${d.kind === 'unknown' ? 'md-warn' : ''}`} style={{ fontSize: 12 }}>
        {d.headline} · {d.detail}
        {stock.duplicates > 0 && <span className="md-err"> · {stock.duplicates} überlappende Zeilen zusammengeführt</span>}
      </div>
      {d.gapsText && (
        <div className="md-label tabular" style={{ textTransform: 'none', wordBreak: 'break-word' }}>
          Lücken: {d.gapsText}
        </div>
      )}
    </div>
  );
}
