// Die zwei Ladeaktionen der Infokarte (plan §4): „Fehlende Daten laden"
// und „Vollständig laden" gehen über exakt denselben Ablauf
// (profile_load); nur die Strategie unterscheidet sich. WHY Generation-
// und Ziel-Bindung: bei Profil-/Zeit-/Feldwechsel werden verspätete
// Job-Antworten verworfen und der Bestand erst nach bestätigter
// Speicherung aus dem Ziel nachgelesen.
import { useEffect, useRef, useState } from 'react';
import { call, type DashboardConfig } from '../../api';
import { LoadSection } from './ActionSections';
import { TERMINAL } from './exportflow';
import { errLabel } from './file';
import { profileLoadGates, type ProfileStockResult } from './profile';
import type { RangeParam } from './model';
import type { JobResp } from './types';

export interface InfoActionsProps {
  cfg: DashboardConfig;
  seriesId: string;
  providerId: string;
  capabilityId: string;
  profile: string;
  profileParams?: string;
  range: RangeParam;
  selected: string[];
  loadBaseKey: string;
  stock?: ProfileStockResult;
  stockLoading: boolean;
  bindingReason?: string;
  staleReason?: string;
  // WHY Promise gibt den neu gelesenen Zielstand zurück: die Meldung
  // „fertig" erscheint erst nach bestätigtem Nachlesen (plan §4.4).
  refreshStock: () => Promise<ProfileStockResult | undefined>;
}

export function InfoActions(props: InfoActionsProps) {
  const {
    cfg, seriesId, providerId, capabilityId, profile, profileParams,
    range, selected, loadBaseKey, stock, stockLoading, bindingReason, staleReason, refreshStock,
  } = props;
  const [running, setRunning] = useState<'missing' | 'full'>();
  const [job, setJob] = useState<{ jobId: string; strategy: string; state: string; error?: string } | null>(null);
  const [message, setMessage] = useState('');
  const [error, setError] = useState('');

  const genRef = useRef(0);
  const keyRef = useRef(loadBaseKey);
  keyRef.current = loadBaseKey;
  useEffect(() => {
    aliveRef.current = true;
    return () => { aliveRef.current = false; genRef.current += 1; };
  }, []);
  const aliveRef = useRef(true);
  // WHY Reset bei jeder Zieländerung: Fortschritt, Meldung und Fehler
  // gehören exakt an den gestarteten Zielstand (plan §4.4).
  useEffect(() => {
    genRef.current += 1;
    setRunning(undefined); setJob(null); setMessage(''); setError('');
  }, [loadBaseKey]);
  const current = (gen: number, myKey: string) =>
    aliveRef.current && genRef.current === gen && keyRef.current === myKey;

  const gates = profileLoadGates({
    bindingReason, staleReason, rangeValid: Date.parse(range.end) > Date.parse(range.start),
    stock: stockLoading ? undefined : stock, selected,
  });

  const run = async (strategy: 'missing' | 'full') => {
    const reason = strategy === 'missing' ? gates.missingReason : gates.fullReason;
    if (reason || running) return;
    const gen = genRef.current;
    const myKey = loadBaseKey;
    setRunning(strategy); setJob(null); setMessage(''); setError('');
    try {
      // WHY frischer idempotencyKey je Klick: ein erneuter Ladeauftrag
      // erzeugt einen neuen Job, kein Replay eines terminalen Jobs (§4.4).
      let j = await call<JobResp>(cfg, 'profile_load', {
        seriesId, providerId, capabilityId, profile,
        ...(profileParams ? { profileParams } : {}),
        range, fieldIds: selected, strategy,
        idempotencyKey: `ui_${crypto.randomUUID()}`,
        budget: { maxRequests: 100, maxBytes: 536870912 },
      });
      if (!current(gen, myKey)) return;
      setJob({ jobId: j.jobId, strategy, state: j.state, error: j.error });
      while (current(gen, myKey) && !TERMINAL.has(j.state)) {
        await new Promise((resolve) => setTimeout(resolve, 1500));
        if (!current(gen, myKey)) return;
        j = await call<JobResp>(cfg, 'job_get', { jobId: j.jobId });
        setJob({ jobId: j.jobId, strategy, state: j.state, error: j.error });
      }
      if (!current(gen, myKey)) return;
      const fresh = await refreshStock();
      if (!current(gen, myKey)) return;
      if (j.state === 'succeeded' || j.state === 'partial') {
        const note = j.state === 'partial' ? 'Provider-Antwort unvollständig; offene Lücken bleiben sichtbar.' : 'Bestand und Feldbelegung neu gelesen.';
        setMessage(`Ladejob ${j.jobId}: ${j.state} · ${note}${fresh ? ` (${fresh.rows} Datensätze im Ziel)` : ''}`);
      } else {
        setError(`Ladejob ${j.jobId} endete mit Status ${j.state}${j.error ? ': ' + j.error : ''} — alter Bestand bleibt erhalten.`);
      }
    } catch (e) {
      if (current(gen, myKey)) {
        setError(errLabel(e));
        void refreshStock();
      }
    } finally {
      if (current(gen, myKey)) setRunning(undefined);
    }
  };

  return (
    <div style={{ display: 'grid', gap: 10 }}>
      <div className="md-label">Ladeaktionen für Profil {profile}</div>
      <LoadSection
        gates={gates}
        running={running}
        job={job}
        message={message}
        error={error}
        runMissing={() => { void run('missing'); }}
        runFull={() => { void run('full'); }}
      />
    </div>
  );
}
