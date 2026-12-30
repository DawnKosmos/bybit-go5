// Präsentation der zwei Ladeaktionen (plan §4): beide nutzen denselben
// Backend-Ablauf, unterscheiden sich nur in der Strategie. WHY eigene
// Datei: InfoActions hält Zustand und Abläufe, diese Komponente zeichnet.
import type { ProfileLoadGates } from './profile';

export interface LoadSectionProps {
  gates: ProfileLoadGates;
  running?: 'missing' | 'full';
  job: { jobId: string; strategy: string; state: string; error?: string } | null;
  message: string;
  error: string;
  runMissing: () => void;
  runFull: () => void;
}

export function LoadSection(p: LoadSectionProps) {
  const locked = Boolean(p.running);
  return (
    <div style={{ display: 'grid', gap: 6 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={locked || Boolean(p.gates.missingReason)} onClick={p.runMissing}>
          Fehlende Daten laden
        </button>
        {p.gates.missingReason && <span className="md-label" style={{ textTransform: 'none' }}>{p.gates.missingReason}</span>}
      </div>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={locked || Boolean(p.gates.fullReason)} onClick={p.runFull}>
          Vollständig laden
        </button>
        {p.gates.fullReason && <span className="md-label" style={{ textTransform: 'none' }}>{p.gates.fullReason}</span>}
      </div>
      {p.job && (
        <div className={p.job.state === 'succeeded' ? '' : 'md-warn'} role="status">
          {p.job.strategy === 'full' ? 'Vollständig laden' : 'Fehlende Daten laden'} · Job {p.job.jobId}: {p.job.state}
          {p.job.error ? ` · ${p.job.error}` : ''}
        </div>
      )}
      {p.running && <div className="md-label" role="status">Ladeauftrag läuft …</div>}
      {p.message && <div role="status">{p.message}</div>}
      {p.error && <div className="md-err" role="alert">{p.error}</div>}
    </div>
  );
}
