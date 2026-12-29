import { ContextHelp } from '../ContextHelp';
import { fieldLogicalName, type FieldInfo, type PresenceEntry } from './model';
import { SkeletonLine } from './Skeleton';

// Felddefinition und tatsächliche Belegung getrennt anzeigen (plan
// §4.1): definition comes from fields_list (provider catalog), presence
// from quality_get per resolved snapshot. No proof renders as
// "unbekannt" instead of inventing a reason.
export function FieldPresence({
  fields, presence, hasData, loading, error,
}: {
  fields: FieldInfo[];
  presence: PresenceEntry[];
  hasData: boolean;
  loading: boolean;
  error?: string;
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
              <span className={tone}>Belegung: {p?.text ?? (!loading && !error && !hasData ? 'Noch keine gespeicherten Kerzen im Zeitraum' : 'Nicht geprüft')}</span>
            </div>
          );
        })}
        {fields.length === 0 && !loading && !error && (
          <div className="md-warn">Keine Felddefinitionen erhalten — Belegung unbekannt.</div>
        )}
      </div>
    </div>
  );
}
