import { sectionState, summarizeSections, type SectionState } from './model';
import { errLabel } from './file';

// WHY buildSectionRows hier statt in InfoCard: die Ableitung der vier
// Abschnittszustände aus den Abfrage-Objekten ist Anzeige-Logik der
// Status-Komponente; in InfoCard ausgelagert hält sie die Karte unter
// 300 Zeilen (coding-best-practice §1) ohne die Query-Verdrahtung zu
// duplizieren.
export interface SectionQueryLike {
  isPending: boolean;
  isError: boolean;
  error: unknown;
  data: unknown;
  refetch: () => unknown;
}

export function buildSectionRows(o: {
  snapshots: SectionQueryLike;
  snapshotsEmpty: boolean;
  cov: SectionQueryLike;
  coverageEmpty: boolean;
  fields: SectionQueryLike;
  fieldsEmpty: boolean;
  qualityPending: boolean;
  qualityError: unknown;
  qualityHasData: boolean;
  qualityEmpty: boolean;
  qualityRefetch: () => void;
}): SectionRow[] {
  const retry = (q: SectionQueryLike) => () => { void q.refetch(); };
  return [
    {
      name: 'Stände', state: sectionState({
        isPending: o.snapshots.isPending, isError: o.snapshots.isError,
        hasData: o.snapshots.data !== undefined, isEmpty: o.snapshotsEmpty,
      }), error: o.snapshots.error ? errLabel(o.snapshots.error) : undefined,
      onRetry: retry(o.snapshots),
    },
    {
      name: 'Bestand', state: sectionState({
        isPending: o.cov.isPending, isError: o.cov.isError,
        hasData: o.cov.data !== undefined, isEmpty: o.coverageEmpty,
      }), error: o.cov.error ? errLabel(o.cov.error) : undefined,
      onRetry: retry(o.cov),
    },
    {
      name: 'Felder', state: sectionState({
        isPending: o.fields.isPending, isError: o.fields.isError,
        hasData: o.fields.data !== undefined, isEmpty: o.fieldsEmpty,
      }), error: o.fields.error ? errLabel(o.fields.error) : undefined,
      onRetry: retry(o.fields),
    },
    {
      name: 'Belegung', state: sectionState({
        isPending: o.qualityPending, isError: !!o.qualityError,
        hasData: o.qualityHasData, isEmpty: o.qualityEmpty,
      }), error: o.qualityError ? errLabel(o.qualityError) : undefined,
      onRetry: o.qualityRefetch,
    },
  ];
}

export interface SectionRow {
  name: string;
  state: SectionState;
  error?: string;
  onRetry?: () => void;
}

// WHY eigene Komponente: die vier Abschnittszustände (Fixplan §1) werden
// je Abfrage mit sichtbarer Ursache + lokalem Wiederholen gezeigt; ein
// fehlgeschlagener Refresh markiert alte Werte als veraltet, statt sie
// still als aktuell weiterzureichen.
export function SectionStatus({ sections }: { sections: SectionRow[] }) {
  const byName: Record<string, SectionState> = {};
  for (const s of sections) byName[s.name] = s.state;
  const { checked, missing } = summarizeSections(byName);
  const anyReady = checked.length > 0;
  return (
    <div style={{ display: 'grid', gap: 3 }}>
      {sections.map((s) => {
        if (s.state === 'loading') {
          return <div key={s.name} className="md-label" role="status">{s.name}: Wird geladen …</div>;
        }
        if (s.state === 'error') {
          return (
            <div key={s.name} className="md-err" role="alert">
              {s.name}: {s.error ?? 'Abfrage fehlgeschlagen'}
              {s.onRetry && (
                <button type="button" className="md-btn" style={{ marginLeft: 8 }} onClick={s.onRetry}>
                  {s.name} erneut versuchen
                </button>
              )}
            </div>
          );
        }
        if (s.state === 'stale') {
          return (
            <div key={s.name} className="md-warn" role="alert">
              {s.name}: Veraltete Werte — Aktualisierung fehlgeschlagen{s.error ? `: ${s.error}` : ''}.
              Aktionen bleiben gesperrt, bis die Abfrage bestätigt ist.
              {s.onRetry && (
                <button type="button" className="md-btn" style={{ marginLeft: 8 }} onClick={s.onRetry}>
                  {s.name} erneut versuchen
                </button>
              )}
            </div>
          );
        }
        return null;
      })}
      {anyReady && missing.length > 0 && (
        <div className="md-warn" role="status">
          Teilweise geprüft · geprüft: {checked.join(', ')} · fehlt: {missing.join(', ')}.
          Keine vollständige Belegung behaupten.
        </div>
      )}
    </div>
  );
}
