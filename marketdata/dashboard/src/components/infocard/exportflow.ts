// Export-/Download-Ablauf der Infokarte (Fixplan §3-Modularisierung):
// Job-Polling, Katalog-Speicherung und verifizierter Download als
// eigene Verantwortung, ausgelagert aus InfoActions.tsx
// (coding-best-practice §1: modularisieren statt kürzen — die
// Abläufe bleiben vollständig erhalten, nur die Zuständigkeit wandert).
// WHY ein gemeinsames pollJob: Fetch- und Exportjob teilen dieselbe
// Terminal-Poll-Schleife; genau einmal benannt statt zweimal kopiert.
import { call, type DashboardConfig } from '../../api';
import { base64ToBytes, saveBlob, sha256Hex } from './file';
import type { ArtifactResp, DownloadResp, FetchPlanResp, JobResp, PreviewResp } from './types';

export const TERMINAL = new Set(['succeeded', 'partial', 'failed', 'cancelled', 'paused']);

// pollJob wartet auf den Terminalzustand eines Jobs. WHY Poll statt
// Push: der Backend-Vertrag kennt nur job_get-Zustände; Abbruch über
// stillCurrent (Komponentenwechsel/Standwechsel) ist je Aufrufgeber
// verschieden und bleibt dessen Sache.
export async function pollJob(
  cfg: DashboardConfig,
  job: JobResp,
  stillCurrent: () => boolean,
  onState?: (job: JobResp) => void,
): Promise<JobResp> {
  let cur = job;
  while (stillCurrent() && !TERMINAL.has(cur.state)) {
    await new Promise((resolve) => setTimeout(resolve, 1500));
    if (!stillCurrent()) return cur;
    cur = await call<JobResp>(cfg, 'job_get', { jobId: cur.jobId });
    onState?.(cur);
  }
  return cur;
}

// storeExport startet den Exportjob, wartet auf Ende und bestätigt das
// Artefakt im Katalog (Hash-Gleichheit + Bytes > 0), bevor es als
// gespeichert gilt. WHY Bestätigung vor Download-Freigabe: nur ein im
// Katalog belegtes Artefakt darf heruntergeladen werden (§4/§4.1).
export async function storeExport(
  cfg: DashboardConfig,
  preview: PreviewResp,
  stillCurrent: () => boolean,
): Promise<{ sha256: string; size: number } | undefined> {
  const started = await call<JobResp>(cfg, 'export_start', {
    planId: preview.planId, planHash: preview.planHash,
    idempotencyKey: `ui_${preview.planId}`,
  });
  const job = await pollJob(cfg, started, stillCurrent);
  if (!stillCurrent()) return undefined;
  if (job.state !== 'succeeded') {
    throw new Error(`Exportjob ${job.jobId}: ${job.state}${job.error ? ' · ' + job.error : ''}`);
  }
  const hash = job.payload?.artifactHash ?? '';
  if (!/^[0-9a-f]{64}$/.test(hash)) throw new Error('Der Exportjob hat keine gültige Datei-ID geliefert.');
  const art = await call<ArtifactResp>(cfg, 'artifact_get', { artifactId: hash });
  if (!stillCurrent()) return undefined;
  if (art.hash !== hash || art.artifactId !== hash || !(art.bytes > 0)) {
    throw new Error('Das Export-Artefakt konnte im Katalog nicht bestätigt werden.');
  }
  return { sha256: hash, size: art.bytes };
}

// downloadVerified lädt das Katalog-Artefakt und prüft vor dem Speichern
// Identität, Größe und SHA-256 der Bytes. WHY Prüfung vor saveBlob:
// eine abweichende Datei wird nie still im Browser gespeichert.
export async function downloadVerified(
  cfg: DashboardConfig,
  hash: string,
  size: number,
  profile: string,
): Promise<{ fileName: string; size: number }> {
  const dl = await call<DownloadResp>(cfg, 'artifact_download', { artifactId: hash });
  if (dl.artifactId !== hash || dl.sha256 !== hash) {
    throw new Error('Die Download-Datei gehört zu einem anderen Katalog-Artefakt.');
  }
  const bytes = base64ToBytes(dl.contentBase64);
  if (bytes.length !== dl.size || dl.size !== size) {
    throw new Error(`Dateigröße weicht vom Katalog ab (${bytes.length} / ${dl.size} / ${size} Bytes).`);
  }
  const actual = await sha256Hex(bytes);
  if (actual !== hash) throw new Error('Die Prüfsumme der Download-Datei weicht vom Katalog ab.');
  saveBlob(bytes, dl.fileName, profile);
  return { fileName: dl.fileName, size: bytes.length };
}

// Re-export für Aufrufer, die den Plan-Typ nur zur Signatur brauchen.
export type { FetchPlanResp };
