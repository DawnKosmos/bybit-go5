import { ContextHelp } from '../ContextHelp';
import { fieldLogicalName, type FieldInfo } from './model';
import type { PresenceEntry } from './presence';
import { SkeletonLine } from './Skeleton';

// Felddefinition und tatsächliche Belegung getrennt anzeigen (plan
// §4.1): definition comes from fields_list (provider catalog), presence
// from quality_get per resolved snapshot. No proof renders as
// "unbekannt" instead of inventing a reason.
export function FieldPresence({
  fields, presence, hasData, loading, error, sourceLabel, noRows,
}: {
  fields: FieldInfo[];
  presence: PresenceEntry[];
  hasData: boolean;
  loading: boolean;
  error?: string;
  // WHY sourceLabel/noRows (Fixplan §1): Feldkatalog-leer nennt die
  // Quelle statt einer generischen Meldung; "Messung ohne Zeilen" steht
  // genau einmal für den Abschnitt, nicht je Feld.
  sourceLabel?: string;
  noRows?: boolean;
}) {
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      <span className="md-context-row" style={{ display: 'inline-flex' }}><span className="md-label">Felddefinition und Belegung</span><ContextHelp topic="Felddefinition und Belegung">Der Feldkatalog beschreibt, was die Quelle liefern kann. Die Belegung zählt Werte im ausgewählten Datenstand. Ein Volumen von 0 ist ein Messwert. Ein fehlender Wert lässt die gehandelte Menge offen.</ContextHelp></span>
      {loading && fields.length === 0 && (
        <div style={{ display: 'grid', gap: 4 }} aria-busy="true">
          {/* WHY three skeleton rows: roughly the catalog size, so the
              accordion opens with visible structure and no blank area. */}
          <SkeletonLine width="45%" />
          <SkeletonLine width="55%" />
          <SkeletonLine width="40%" />
        </div>
      )}
      {loading && <div className="md-label" role="status">Belegung wird geladen …</div>}
      {error && <div className="md-err" role="alert">Feld-Belegung: {error}</div>}
      {/* WHY einmal je Abschnitt: ohne gewählten Stand keine Feldwerte
          erfinden — die Felddefinitionen bleiben lesbar (Fixplan §1). */}
      {!loading && !error && !hasData && fields.length > 0 && (
        <div className="md-warn" role="status">Noch keine Daten gespeichert — Belegung unbekannt.</div>
      )}
      {!loading && !error && noRows && (
        <div className="md-warn" role="status">Keine auswertbaren Zeilen im gewählten Stand.</div>
      )}
      <div style={{ display: 'grid', gap: 2 }}>
        {fields.map((f) => {
          const name = fieldLogicalName(f.fieldId);
          const p = presence.find((x) => x.field === name);
          const tone = p?.state === 'missing' ? 'md-err'
            : p?.state === 'present' ? '' : 'md-warn';
          return (
            <div key={f.fieldId} style={{ display: 'flex', gap: 8, alignItems: 'baseline', flexWrap: 'wrap' }}>
              <span className="md-value tabular" style={{ minWidth: 84 }}>{name}</span>
              <span className="md-label" style={{ textTransform: 'none' }}>
                {f.unit} · {f.status} · {f.path}
              </span>
              {/* WHY fallback 'unbekannt': der Abschnitts-Hinweis oben sagt
                  bereits "Noch keine Daten gespeichert" einmal (Fixplan §1);
                  je Feld steht nur der Zustand, kein wiederholter Satz. */}
              <span className={tone}>Belegung: {p?.text ?? 'unbekannt'}</span>
            </div>
          );
        })}
        {fields.length === 0 && !loading && !error && (
          <div className="md-warn">Quelle meldet keine Felddefinitionen{sourceLabel ? ` (${sourceLabel})` : ''} — Belegung unbekannt.</div>
        )}
      </div>
    </div>
  );
}
