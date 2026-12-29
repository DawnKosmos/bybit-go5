import { useEffect, useMemo, useRef, useState } from 'react';
import { call, type DashboardConfig } from '../../api';
import { base64ToBytes, errLabel, saveBlob, sha256Hex } from './file';
import {
  coverageNumbers, exportGateReason as gateExport, fetchGateReason as gateFetch,
  previewGateReason as gatePreview, rangeIsValid,
} from './gates';
import { fieldLogicalName, type CoverageItem, type FieldInfo, type RangeParam, type ResolvedStand } from './model';
import { PlanPanel, PreviewPanel } from './Panels';
import type { ArtifactResp, DownloadResp, FetchPlanResp, JobResp, PreviewResp } from './types';

export interface InfoActionsProps {
  cfg: DashboardConfig;
  seriesId: string;
  capabilityId: string;
  mappingReason?: string;
  range: RangeParam;
  snapChoice: string;
  resolved: ResolvedStand;
  coverage?: CoverageItem;
  catalog: FieldInfo[];
  refreshQueries: () => void;
}

const DEFAULT_FIELDS = ['openTime', 'seriesId', 'open', 'high', 'low', 'close', 'volume'];
const TERMINAL = new Set(['succeeded', 'partial', 'failed', 'cancelled']);
// WHY 100 requests / 512 MiB: same bounded default budget the Coverage
// view shows; the plan displays actual forecasts, never silent caps.
const BUDGET = { maxRequests: 100, maxBytes: 536870912 };

// Phase 3 (plan §4/§4.1), modular in fixed order (Sebastian 2026-12-29):
// 1) "Fehlende Daten laden" aggregates Provider data FIRST into the
// Parquet catalog (CAS bars) — the stock bar above shows what already
// exists; 2) export stores an artifact in the catalog (default profile
// parquet; new-csv/ml-parquet stay selectable); 3) "Herunterladen" is
// the optional last step for the already-stored artifact only.
export function InfoActions(props: InfoActionsProps) {
  const { cfg, seriesId, capabilityId, mappingReason, range, snapChoice, resolved, coverage, catalog, refreshQueries } = props;
  // WHY parquet default: bars live in the Parquet catalog as primary
  // storage (Snappy-columnar, exact decimals); CSV stays selectable as
  // a basic exchange format and ml-parquet is the ML-dataset profile.
  const [profile, setProfile] = useState('parquet');
  const [selected, setSelected] = useState<string[]>(DEFAULT_FIELDS);
  const [plan, setPlan] = useState<{ baseSig: string; plan: FetchPlanResp } | null>(null);
  const [fetchJob, setFetchJob] = useState<{ jobId: string; state: string; error?: string } | null>(null);
  const [fetchMsg, setFetchMsg] = useState('');
  const [fetchErr, setFetchErr] = useState('');
  const [fetchRunning, setFetchRunning] = useState(false);
  const [previewState, setPreviewState] = useState<{ standSig: string; p: PreviewResp } | null>(null);
  const [previewErr, setPreviewErr] = useState('');
  const [previewRunning, setPreviewRunning] = useState(false);
  const [exportErr, setExportErr] = useState('');
  const [exportRunning, setExportRunning] = useState(false);
  const [stored, setStored] = useState<{ sha256: string; size: number; standSig: string } | null>(null);
  const [downloadErr, setDownloadErr] = useState('');
  const [downloadRunning, setDownloadRunning] = useState(false);
  const [downloaded, setDownloaded] = useState<{ fileName: string; sha256: string; size: number } | null>(null);

  const available = useMemo(() => {
    const out = ['openTime', 'seriesId'];
    for (const f of catalog) {
      const name = fieldLogicalName(f.fieldId);
      if (name && !out.includes(name)) out.push(name);
    }
    return out;
  }, [catalog]);
  const orderedSelected = available.filter((n) => selected.includes(n));
  const baseSig = [seriesId, capabilityId, range.start, range.end, snapChoice, profile, orderedSelected.join(',')].join('|');
  const standSig = `${baseSig}|${resolved.mode}|${resolved.ids.join(',')}`;

  const genRef = useRef(0);
  const baseSigRef = useRef(baseSig);
  const standSigRef = useRef(standSig);
  const aliveRef = useRef(true);
  baseSigRef.current = baseSig;
  standSigRef.current = standSig;
  useEffect(() => {
    aliveRef.current = true;
    return () => { aliveRef.current = false; genRef.current += 1; };
  }, []);
  // WHY reset on baseSig only: a user selection change discards plan and
  // preview immediately (plan §4); a data refresh (new chunk ids) keeps
  // the visible job result but invalidates the preview via standSig.
  useEffect(() => {
    genRef.current += 1;
    setPlan(null); setFetchJob(null); setFetchMsg(''); setFetchErr('');
    setPreviewState(null); setPreviewErr(''); setExportErr(''); setStored(null); setDownloadErr(''); setDownloaded(null);
    setFetchRunning(false); setPreviewRunning(false); setExportRunning(false); setDownloadRunning(false);
  }, [baseSig]);

  const locked = fetchRunning || previewRunning || exportRunning || downloadRunning;
  const current = (gen: number, myBase: string, myStand?: string) =>
    aliveRef.current && genRef.current === gen && baseSigRef.current === myBase
    && (myStand === undefined || standSigRef.current === myStand);

  const rangeValid = rangeIsValid(range);
  const nums = coverageNumbers(coverage);
  const fetchGateReason = gateFetch({ mappingReason, rangeValid, coverage, nums });
  const previewGateReason = gatePreview({
    mappingReason, rangeValid, catalogCount: catalog.length, selectedCount: orderedSelected.length, resolved,
  });

  const activePlan = plan && plan.baseSig === baseSig ? plan.plan : null;
  const hasWork = (activePlan?.series ?? []).some((s) => (s.fetch ?? []).length > 0);
  const activePreview = previewState && previewState.standSig === standSig ? previewState.p : null;
  const previewStale = previewState !== null && previewState.standSig !== standSig;
  const exportGateReason = gateExport({
    mappingReason, rangeValid, preview: activePreview ?? undefined, previewStale, nums,
  });

  const runPlan = async () => {
    if (fetchGateReason || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    setFetchErr(''); setFetchMsg(''); setFetchJob(null); setPlan(null);
    setFetchRunning(true);
    try {
      const p = await call<FetchPlanResp>(cfg, 'fetch_plan', {
        seriesIds: [seriesId], range, discoveryVersion: 'local', mode: 'history', budget: BUDGET,
      });
      if (!current(gen, myBase)) return;
      setPlan({ baseSig: myBase, plan: p });
    } catch (e) {
      if (current(gen, myBase)) setFetchErr(errLabel(e));
    } finally {
      if (current(gen, myBase)) setFetchRunning(false);
    }
  };

  const startFetch = async () => {
    if (!activePlan || !activePlan.feasible || !hasWork || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    setFetchErr(''); setFetchMsg(''); setStored(null); setDownloaded(null); setPreviewState(null);
    setFetchRunning(true);
    try {
      let job = await call<JobResp>(cfg, 'fetch_start', {
        planId: activePlan.planId, planHash: activePlan.planHash,
        idempotencyKey: `ui_${activePlan.planId}`,
      });
      if (!current(gen, myBase)) return;
      setPlan(null);
      setFetchJob({ jobId: job.jobId, state: job.state, error: job.error });
      while (!TERMINAL.has(job.state)) {
        await new Promise((r) => setTimeout(r, 1500));
        if (!current(gen, myBase)) return;
        job = await call<JobResp>(cfg, 'job_get', { jobId: job.jobId });
        if (!current(gen, myBase)) return;
        setFetchJob({ jobId: job.jobId, state: job.state, error: job.error });
      }
      // §4.1: after success, abort or error re-read stock and stands;
      // already stored sections count on and are never fetched again.
      refreshQueries();
      if (job.state === 'succeeded') setFetchMsg(`Ladejob ${job.jobId} fertig — Bestand und Stände neu gelesen.`);
      else setFetchErr(`Ladejob ${job.jobId} endete mit Status ${job.state}${job.error ? ': ' + job.error : ''} — Bestand neu gelesen.`);
    } catch (e) {
      if (current(gen, myBase)) { setFetchErr(errLabel(e)); refreshQueries(); }
    } finally {
      if (current(gen, myBase)) setFetchRunning(false);
    }
  };

  const runPreview = async () => {
    if (previewGateReason || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    const myStand = standSig;
    setPreviewErr(''); setExportErr(''); setStored(null); setDownloadErr(''); setDownloaded(null); setPreviewState(null);
    setPreviewRunning(true);
    try {
      const p = await call<PreviewResp>(cfg, 'export_preview', {
        snapshotIds: resolved.ids, profile, range, fieldIds: orderedSelected, recipe: {},
      });
      if (!current(gen, myBase, myStand)) return;
      setPreviewState({ standSig: myStand, p });
    } catch (e) {
      if (current(gen, myBase, myStand)) setPreviewErr(errLabel(e));
    } finally {
      if (current(gen, myBase, myStand)) setPreviewRunning(false);
    }
  };

  // Step 2: store the export as a catalog artifact (Parquet by default).
  // WHY artifact_get proof instead of downloading bytes: existence and
  // size in the CAS catalog are the receipt; browser transfer is step 3.
  const runStore = async () => {
    if (!activePreview || exportGateReason || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    const myStand = standSig;
    setExportErr(''); setStored(null); setDownloadErr(''); setDownloaded(null);
    setExportRunning(true);
    try {
      const job = await call<JobResp>(cfg, 'export_start', {
        planId: activePreview.planId, planHash: activePreview.planHash,
        idempotencyKey: `ui_${activePreview.planId}`,
      });
      if (!current(gen, myBase, myStand)) return;
      if (job.state !== 'succeeded') {
        throw new Error(`Exportjob ${job.jobId} endete mit Status ${job.state}${job.error ? ': ' + job.error : ''}`);
      }
      const hash = job.payload?.artifactHash ?? '';
      if (!/^[0-9a-f]{64}$/.test(hash)) throw new Error(`Exportjob ${job.jobId} lieferte keinen gültigen artifactHash.`);
      const art = await call<ArtifactResp>(cfg, 'artifact_get', { artifactId: hash });
      if (!current(gen, myBase, myStand)) return;
      if (art.hash !== hash || art.artifactId !== hash || !(art.bytes > 0)) {
        throw new Error('Katalog-Abweichung nach dem Speichern — Artefakt nicht als gespeichert markiert.');
      }
      setStored({ sha256: hash, size: art.bytes, standSig: myStand });
    } catch (e) {
      if (current(gen, myBase, myStand)) setExportErr(errLabel(e));
    } finally {
      if (current(gen, myBase, myStand)) setExportRunning(false);
    }
  };

  // Step 3 (optional): download the already-stored artifact to the
  // browser, with the same size + SHA-256 verification as before.
  const storedNow = stored && stored.standSig === standSig ? stored : null;
  const runDownloadArtifact = async () => {
    if (!storedNow || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    const myStand = standSig;
    const hash = storedNow.sha256;
    setDownloadErr(''); setDownloaded(null);
    setDownloadRunning(true);
    try {
      const dl = await call<DownloadResp>(cfg, 'artifact_download', { artifactId: hash });
      if (!current(gen, myBase, myStand)) return;
      if (dl.artifactId !== hash || dl.sha256 !== hash) {
        throw new Error('Hash-Abweichung zwischen Katalog-Artefakt und Download — Datei nicht gespeichert.');
      }
      const bytes = base64ToBytes(dl.contentBase64);
      if (bytes.length !== dl.size) throw new Error(`Größen-Abweichung (${bytes.length} ≠ ${dl.size}) — Datei nicht gespeichert.`);
      const actual = await sha256Hex(bytes);
      if (!current(gen, myBase, myStand)) return;
      if (actual !== hash) throw new Error(`SHA-256 der Datei weicht vom Katalog-Artefakt ab (${actual} ≠ ${hash}) — Datei nicht gespeichert.`);
      saveBlob(bytes, dl.fileName, profile);
      setDownloaded({ fileName: dl.fileName, sha256: hash, size: bytes.length });
    } catch (e) {
      if (current(gen, myBase, myStand)) setDownloadErr(errLabel(e));
    } finally {
      if (current(gen, myBase, myStand)) setDownloadRunning(false);
    }
  };

  const toggleField = (name: string) => {
    setSelected((cur) => (cur.includes(name) ? cur.filter((x) => x !== name) : [...cur, name]));
  };

  return (
    <div style={{ display: 'grid', gap: 10 }}>
      <div className="md-label">Laden, Speichern, Herunterladen</div>
      <div className="md-label" style={{ textTransform: 'none' }}>
        Reihenfolge: Fehlendes zuerst als Parquet in den Katalog laden (Bestand oben), dann als Parquet-Artefakt speichern — Herunterladen ist optional danach.
      </div>
      {mappingReason && <div className="md-warn" role="alert">{mappingReason}</div>}

      <div style={{ display: 'grid', gap: 4 }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="md-btn" disabled={Boolean(fetchGateReason) || locked} onClick={runPlan}>Fehlende Daten laden</button>
          {fetchGateReason && <span className="md-label" style={{ textTransform: 'none' }}>{fetchGateReason}</span>}
        </div>
        {activePlan && <PlanPanel plan={activePlan} hasWork={hasWork} locked={locked} onStart={startFetch} />}
        {fetchJob && (
          <div className={fetchJob.state === 'succeeded' ? '' : 'md-warn'} role="status">
            Ladejob {fetchJob.jobId}: {fetchJob.state}{fetchJob.error ? ` · ${fetchJob.error}` : ''}
          </div>
        )}
        {fetchMsg && <div role="status">{fetchMsg}</div>}
        {fetchErr && <div className="md-err" role="alert">{fetchErr}</div>}
      </div>

      <div style={{ display: 'grid', gap: 4 }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <label>
            <span className="md-label">Profil </span>
            <select aria-label="export-profile" value={profile} disabled={locked} onChange={(e) => setProfile(e.target.value)}>
              <option value="parquet">parquet (Standard)</option>
              <option value="new-csv">new-csv (CSV)</option>
              <option value="ml-parquet">ml-parquet (ML-Datensätze)</option>
            </select>
          </label>
        </div>
        <div style={{ display: 'flex', gap: 10, flexWrap: 'wrap', alignItems: 'center' }}>
          <span className="md-label">Felder</span>
          {available.map((name) => (
            <label key={name}>
              <input type="checkbox" checked={selected.includes(name)} disabled={locked} onChange={() => toggleField(name)} /> {name}
            </label>
          ))}
        </div>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="md-btn" disabled={Boolean(previewGateReason) || locked} onClick={runPreview}>Vorschau</button>
          {previewGateReason && <span className="md-label" style={{ textTransform: 'none' }}>{previewGateReason}</span>}
        </div>
        {activePreview && <PreviewPanel p={activePreview} />}
        {previewErr && <div className="md-err" role="alert">Vorschau: {previewErr}</div>}
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="md-btn" disabled={Boolean(exportGateReason) || locked} onClick={runStore}>Im Katalog speichern</button>
          {exportGateReason && (activePreview || previewStale) && (
            <span className="md-label" style={{ textTransform: 'none' }}>{exportGateReason}</span>
          )}
        </div>
        {exportErr && <div className="md-err" role="alert">Speichern: {exportErr}</div>}
        {storedNow && (
          <div role="status" style={{ wordBreak: 'break-all' }}>
            Im Katalog gespeichert: Profil {profile} · {storedNow.size} Bytes · SHA-256 {storedNow.sha256}
          </div>
        )}
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="md-btn" disabled={!storedNow || locked} onClick={runDownloadArtifact}>Herunterladen</button>
          {!storedNow && (
            <span className="md-label" style={{ textTransform: 'none' }}>Optional — erst speichern, dann herunterladen.</span>
          )}
        </div>
        {downloadErr && <div className="md-err" role="alert">Herunterladen: {downloadErr}</div>}
        {downloaded && (
          <div role="status" style={{ wordBreak: 'break-all' }}>
            Heruntergeladen: {downloaded.fileName} · {downloaded.size} Bytes · SHA-256 {downloaded.sha256}
          </div>
        )}
      </div>
    </div>
  );
}
