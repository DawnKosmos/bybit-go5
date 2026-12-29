import { useEffect, useMemo, useRef, useState } from 'react';
import { call, type DashboardConfig } from '../../api';
import { base64ToBytes, errLabel, saveBlob, sha256Hex } from './file';
import {
  catalogExportGateReason, coverageNumbers, exportGateReason as gateExport, fetchGateReason as gateFetch,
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
  // WHY staleReason (Fixplan §1): fehlgeschlagener Refresh zeigt alte
  // Werte als veraltet — alle Aktionen bleiben gesperrt, bis eine
  // Abfrage die Werte erneut bestätigt.
  staleReason?: string;
  range: RangeParam;
  snapChoice: string;
  resolved: ResolvedStand;
  coverage?: CoverageItem;
  catalog: FieldInfo[];
  refreshQueries: () => void;
}

const DEFAULT_FIELDS = ['openTime', 'seriesId', 'open', 'high', 'low', 'close', 'volume'];
const TERMINAL = new Set(['succeeded', 'partial', 'failed', 'cancelled', 'paused']);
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
  const { cfg, seriesId, capabilityId, mappingReason, staleReason, range, snapChoice, resolved, coverage, catalog, refreshQueries } = props;
  const effectiveMapping = mappingReason ?? staleReason;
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
  const unconfirmed = Boolean(coverage && !nums.known);
  const fetchGateReason = gateFetch({ mappingReason: effectiveMapping, rangeValid, coverage, nums, allowUnconfirmed: true });
  const previewGateReason = gatePreview({
    mappingReason: effectiveMapping, rangeValid, catalogCount: catalog.length, selectedCount: orderedSelected.length, resolved,
  });

  const activePlan = plan && plan.baseSig === baseSig ? plan.plan : null;
  const hasWork = (activePlan?.series ?? []).some((s) => (s.fetch ?? []).length > 0);
  const activePreview = previewState && previewState.standSig === standSig ? previewState.p : null;
  const previewStale = previewState !== null && previewState.standSig !== standSig;
  const exportGateReason = gateExport({
    mappingReason: effectiveMapping, rangeValid, preview: activePreview ?? undefined, previewStale, nums,
  });

  const runPlan = async () => {
    if (fetchGateReason || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    setFetchErr(''); setFetchMsg(''); setFetchJob(null); setPlan(null);
    setFetchRunning(true);
    try {
      const p = await call<FetchPlanResp>(cfg, 'fetch_plan', {
        seriesIds: [seriesId], range, discoveryVersion: 'local', budget: BUDGET,
        ...(unconfirmed
          ? { mode: 'backfill', reason: 'Expliziter Abruf für einen Zeitraum mit unbekanntem Listing-Datum' }
          : { mode: 'history' }),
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

  const preparePreview = () => call<PreviewResp>(cfg, 'export_preview', {
    snapshotIds: resolved.ids, profile, range, fieldIds: orderedSelected, recipe: {},
  });

  const runPreview = async () => {
    if (previewGateReason || locked) return;
    const gen = genRef.current;
    const myBase = baseSig;
    const myStand = standSig;
    setPreviewErr(''); setExportErr(''); setStored(null); setDownloadErr(''); setDownloaded(null); setPreviewState(null);
    setPreviewRunning(true);
    try {
      const p = await preparePreview();
      if (current(gen, myBase, myStand)) setPreviewState({ standSig: myStand, p });
    } catch (e) {
      if (current(gen, myBase, myStand)) setPreviewErr(errLabel(e));
    } finally {
      if (current(gen, myBase)) setPreviewRunning(false);
    }
  };

  const storeExport = async (preview: PreviewResp, stillCurrent: () => boolean) => {
    let job = await call<JobResp>(cfg, 'export_start', {
      planId: preview.planId, planHash: preview.planHash,
      idempotencyKey: `ui_${preview.planId}`,
    });
    while (stillCurrent() && !TERMINAL.has(job.state)) {
      await new Promise((resolve) => setTimeout(resolve, 1500));
      if (!stillCurrent()) return;
      job = await call<JobResp>(cfg, 'job_get', { jobId: job.jobId });
    }
    if (!stillCurrent()) return;
    if (job.state !== 'succeeded') {
      throw new Error(`Exportjob ${job.jobId}: ${job.state}${job.error ? ' · ' + job.error : ''}`);
    }
    const hash = job.payload?.artifactHash ?? '';
    if (!/^[0-9a-f]{64}$/.test(hash)) throw new Error('Der Exportjob hat keine gültige Datei-ID geliefert.');
    const art = await call<ArtifactResp>(cfg, 'artifact_get', { artifactId: hash });
    if (!stillCurrent()) return;
    if (art.hash !== hash || art.artifactId !== hash || !(art.bytes > 0)) {
      throw new Error('Das Export-Artefakt konnte im Katalog nicht bestätigt werden.');
    }
    return { sha256: hash, size: art.bytes, standSig };
  };

  const runStore = async () => {
    if (!activePreview || exportGateReason || locked) return;
    const gen = genRef.current;
    const stillCurrent = () => current(gen, baseSig, standSig);
    setExportErr(''); setStored(null); setDownloadErr(''); setDownloaded(null);
    setExportRunning(true);
    try {
      const item = await storeExport(activePreview, stillCurrent);
      if (item && stillCurrent()) setStored(item);
    } catch (e) {
      if (stillCurrent()) setExportErr(errLabel(e));
    } finally {
      if (current(gen, baseSig)) setExportRunning(false);
    }
  };

  const storedNow = stored && stored.standSig === standSig ? stored : null;
  const downloadGateReason = storedNow ? undefined
    : previewGateReason ?? catalogExportGateReason(nums) ?? (activePreview ? exportGateReason : undefined);

  const runDownloadArtifact = async () => {
    if (downloadGateReason || locked) return;
    const gen = genRef.current;
    const stillCurrent = () => current(gen, baseSig, standSig);
    setDownloadErr(''); setDownloaded(null);
    setDownloadRunning(true);
    try {
      let item = storedNow;
      if (!item) {
        const preview = activePreview ?? await preparePreview();
        if (!stillCurrent()) return;
        setPreviewState({ standSig, p: preview });
        const reason = gateExport({ mappingReason, rangeValid, preview, previewStale: false, nums });
        if (reason) throw new Error(reason);
        item = await storeExport(preview, stillCurrent) ?? null;
        if (!item || !stillCurrent()) return;
        setStored(item);
      }
      const hash = item.sha256;
      const dl = await call<DownloadResp>(cfg, 'artifact_download', { artifactId: hash });
      if (!stillCurrent()) return;
      if (dl.artifactId !== hash || dl.sha256 !== hash) {
        throw new Error('Die Download-Datei gehört zu einem anderen Katalog-Artefakt.');
      }
      const bytes = base64ToBytes(dl.contentBase64);
      if (bytes.length !== dl.size || dl.size !== item.size) {
        throw new Error(`Dateigröße weicht vom Katalog ab (${bytes.length} / ${dl.size} / ${item.size} Bytes).`);
      }
      const actual = await sha256Hex(bytes);
      if (!stillCurrent()) return;
      if (actual !== hash) throw new Error('Die Prüfsumme der Download-Datei weicht vom Katalog ab.');
      saveBlob(bytes, dl.fileName, profile);
      setDownloaded({ fileName: dl.fileName, sha256: hash, size: bytes.length });
    } catch (e) {
      if (stillCurrent()) setDownloadErr(errLabel(e));
    } finally {
      if (current(gen, baseSig)) setDownloadRunning(false);
    }
  };

  const toggleField = (name: string) => {
    setSelected((cur) => (cur.includes(name) ? cur.filter((x) => x !== name) : [...cur, name]));
  };

  return (
    <div style={{ display: 'grid', gap: 10 }}>
      <div className="md-label">Laden, Speichern, Herunterladen</div>
      <div className="md-label" style={{ textTransform: 'none' }}>
        Fehlende Marktdaten zuerst in den Katalog laden. „Herunterladen“ bereitet die Datei aus dem gewählten Datenstand vor und speichert sie im Browser.
      </div>
      {mappingReason && <div className="md-warn" role="alert">{mappingReason}</div>}

      <div style={{ display: 'grid', gap: 4 }}>
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
          <button className="md-btn" disabled={Boolean(fetchGateReason) || locked} onClick={runPlan}>{unconfirmed ? 'Provider-Abruf planen' : 'Fehlende Daten laden'}</button>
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
          <button className="md-btn" disabled={Boolean(downloadGateReason) || locked} onClick={runDownloadArtifact}>Herunterladen</button>
          {downloadGateReason && (
            <span className="md-label" style={{ textTransform: 'none' }}>{downloadGateReason}</span>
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
