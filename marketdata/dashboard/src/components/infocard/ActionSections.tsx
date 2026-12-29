// Präsentations-Abschnitte der InfoCard-Aktionen (Laden / Export),
// wortgleich aus InfoActions.tsx ausgelagert (coding-best-practice §1:
// modularisieren statt kürzen — JSX und Texte bleiben unverändert,
// nur die Verantwortung wandert in eigene Komponenten).
// WHY getrennt: InfoActions hält Zustand und Abläufe; diese Datei
// zeichnet nur. Gates und Handler kommen als Props herein.
import { PlanPanel, PreviewPanel } from './Panels';
import type { FetchPlanResp, JobResp, PreviewResp } from './types';

export interface FetchSectionProps {
  fetchGateReason?: string;
  locked: boolean;
  unconfirmed: boolean;
  runPlan: () => void;
  activePlan: FetchPlanResp | null;
  hasWork: boolean;
  startFetch: () => void;
  fetchJob: { jobId: string; state: string; error?: string } | null;
  fetchMsg: string;
  fetchErr: string;
}

export function FetchSection(p: FetchSectionProps) {
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={Boolean(p.fetchGateReason) || p.locked} onClick={p.runPlan}>{p.unconfirmed ? 'Provider-Abruf planen' : 'Fehlende Daten laden'}</button>
        {p.fetchGateReason && <span className="md-label" style={{ textTransform: 'none' }}>{p.fetchGateReason}</span>}
      </div>
      {p.activePlan && <PlanPanel plan={p.activePlan} hasWork={p.hasWork} locked={p.locked} onStart={p.startFetch} />}
      {p.fetchJob && (
        <div className={p.fetchJob.state === 'succeeded' ? '' : 'md-warn'} role="status">
          Ladejob {p.fetchJob.jobId}: {p.fetchJob.state}{p.fetchJob.error ? ` · ${p.fetchJob.error}` : ''}
        </div>
      )}
      {p.fetchMsg && <div role="status">{p.fetchMsg}</div>}
      {p.fetchErr && <div className="md-err" role="alert">{p.fetchErr}</div>}
    </div>
  );
}

export interface ExportSectionProps {
  profile: string;
  setProfile: (v: string) => void;
  locked: boolean;
  available: string[];
  selected: string[];
  toggleField: (name: string) => void;
  previewGateReason?: string;
  runPreview: () => void;
  activePreview: PreviewResp | null;
  previewErr: string;
  exportGateReason?: string;
  previewStale: boolean;
  runStore: () => void;
  exportErr: string;
  storedNow: { sha256: string; size: number; standSig: string } | null;
  downloadGateReason?: string;
  runDownloadArtifact: () => void;
  downloadErr: string;
  downloaded: { fileName: string; sha256: string; size: number } | null;
}

export function ExportSection(p: ExportSectionProps) {
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <label>
          <span className="md-label">Profil </span>
          <select aria-label="export-profile" value={p.profile} disabled={p.locked} onChange={(e) => p.setProfile(e.target.value)}>
            <option value="parquet">parquet (Standard)</option>
            <option value="new-csv">new-csv (CSV)</option>
            <option value="ml-parquet">ml-parquet (ML-Datensätze)</option>
          </select>
        </label>
      </div>
      <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
        <span className="md-label">Felder</span>
        {p.available.map((name) => (
          <label key={name}>
            <input type="checkbox" checked={p.selected.includes(name)} disabled={p.locked} onChange={() => p.toggleField(name)} /> {name}
          </label>
        ))}
      </div>
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={Boolean(p.previewGateReason) || p.locked} onClick={p.runPreview}>Vorschau</button>
        {p.previewGateReason && <span className="md-label" style={{ textTransform: 'none' }}>{p.previewGateReason}</span>}
      </div>
      {p.activePreview && <PreviewPanel p={p.activePreview} />}
      {p.previewErr && <div className="md-err" role="alert">Vorschau: {p.previewErr}</div>}
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={Boolean(p.exportGateReason) || p.locked} onClick={p.runStore}>Im Katalog speichern</button>
        {p.exportGateReason && (p.activePreview || p.previewStale) && (
          <span className="md-label" style={{ textTransform: 'none' }}>{p.exportGateReason}</span>
        )}
      </div>
      {p.exportErr && <div className="md-err" role="alert">Speichern: {p.exportErr}</div>}
      {p.storedNow && (
        <div role="status" style={{ wordBreak: 'break-all' }}>
          Im Katalog gespeichert: Profil {p.profile} · {p.storedNow.size} Bytes · SHA-256 {p.storedNow.sha256}
        </div>
      )}
      <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
        <button className="md-btn" disabled={Boolean(p.downloadGateReason) || p.locked} onClick={p.runDownloadArtifact}>Herunterladen</button>
        {p.downloadGateReason && (
          <span className="md-label" style={{ textTransform: 'none' }}>{p.downloadGateReason}</span>
        )}
      </div>
      {p.downloadErr && <div className="md-err" role="alert">Herunterladen: {p.downloadErr}</div>}
      {p.downloaded && (
        <div role="status" style={{ wordBreak: 'break-all' }}>
          Heruntergeladen: {p.downloaded.fileName} · {p.downloaded.size} Bytes · SHA-256 {p.downloaded.sha256}
        </div>
      )}
    </div>
  );
}

// JobResp wird von FetchSectionProps nicht direkt genutzt; Re-Export
// hält die Typ-Nachbarschaft für Aufrufer stabil.
export type { JobResp };
