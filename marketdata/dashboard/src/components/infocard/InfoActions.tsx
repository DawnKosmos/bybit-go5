import { useEffect, useRef, useState } from 'react';
import { call, type DashboardConfig } from '../../api';
import { errLabel } from './file';
import { downloadVerified, pollJob, storeExport as storeExportRemote } from './exportflow';
import {
  catalogExportGateReason, coverageNumbers, exportGateReason as gateExport, rangeIsValid,
} from './gates';
import { BUDGET, DEFAULT_FIELDS, deriveActionGates, deriveActionSigs } from './actiongates';
import { type CoverageItem, type FieldInfo, type RangeParam, type ResolvedStand } from './model';
import { ExportSection, FetchSection } from './ActionSections';
import type { FetchPlanResp, JobResp, PreviewResp } from './types';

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
  // WHY Promise (Fixplan §3): nach Jobende wartet der Ablauf die
  // neu gelesenen Werte ab, statt „fertig" zu melden, bevor der
  // Bestand tatsächlich nachgelesen ist.
  refreshQueries: () => Promise<void>;
}

{}// Phase 3 (plan §4/§4.1), modular in fixed order (Sebastian 2026-12-29):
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
  const [plan, setPlan] = useState<{ baseSig: string; covSig: string; plan: FetchPlanResp } | null>(null);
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

  // WHY deriveActionSigs (actiongates.ts): Signatur-/Feldableitung ist
  // zustandslos — eigene Verantwortung, eigene Datei (§1-Modularisierung).
  const { available, orderedSelected, baseSig, standSig } = deriveActionSigs({
    seriesId, capabilityId, range, snapChoice, profile, selected, catalog, resolved,
  });

  const genRef = useRef(0);
  const baseSigRef = useRef(baseSig);
  const standSigRef = useRef(standSig);
  const aliveRef = useRef(true);
  // WHY coverageRef: der Fetch-Ablauf liest den Bestand nach dem
  // Nachlesen über die Ref (aktuelle Props), nicht über die stale
  // Closure des Render-Zeitpunkts (Fixplan §3: neue Werte abwarten).
  const coverageRef = useRef(coverage);
  coverageRef.current = coverage;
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
  // WHY deriveActionGates (actiongates.ts): alle Freigaben aus denselben
  // Belegen wie die Anzeige (Fixplan §3) — zustandslose Ableitung statt
  // verstreuter Gate-Aufrufe in der Komponente.
  const {
    nums, unconfirmed, covSig, fetchGateReason, previewGateReason,
    activePlan, hasWork, activePreview, previewStale, exportGateReason,
  } = deriveActionGates({
    effectiveMapping, rangeValid, coverage, catalogCount: catalog.length,
    selectedCount: orderedSelected.length, resolved, plan, baseSig, previewState, standSig,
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
      setPlan({ baseSig: myBase, covSig, plan: p });
    } catch (e) {
      if (current(gen, myBase)) setFetchErr(errLabel(e));
    } finally {
      if (current(gen, myBase)) setFetchRunning(false);
    }
  };

  const startFetch = async () => {
    if (!activePlan || !activePlan.feasible || !hasWork || locked) return;
    // WHY Neuplanen-Guard (Fixplan §3): Bestand seit der Planung
    // geändert → Plan verwerfen statt inzwischen gespeicherte Minuten
    // erneut abzurufen.
    if (plan && plan.covSig !== covSig) {
      setPlan(null);
      setFetchErr('Bestand hat sich seit der Planung geändert — bitte neu planen.');
      return;
    }
    const observedBefore = coverageNumbers(coverageRef.current).observed;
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
      // WHY pollJob aus exportflow: dieselbe Terminal-Schleife wie beim
      // Export, genau einmal benannt statt dupliziert (§7 DRY).
      job = await pollJob(cfg, job, () => current(gen, myBase), (j) => {
        setFetchJob({ jobId: j.jobId, state: j.state, error: j.error });
      });
      if (!current(gen, myBase)) return;
      // §4.1: after success, abort or error re-read stock and stands;
      // already stored sections count on and are never fetched again.
      // WHY await + Warten (Fixplan §3): erst die nachgelesenen Werte
      // abwarten, dann melden — ein erfolgreiches Job-Ende ohne neue
      // Minuten ist ein leeres Provider-Ergebnis, kein Erfolg.
      await refreshQueries();
      if (!current(gen, myBase)) return;
      if (job.state === 'succeeded') {
        let observedNow = coverageNumbers(coverageRef.current).observed;
        for (let i = 0; i < 10 && observedNow === observedBefore; i += 1) {
          await new Promise((r) => setTimeout(r, 500));
          if (!current(gen, myBase)) return;
          observedNow = coverageNumbers(coverageRef.current).observed;
        }
        if (observedNow === observedBefore) {
          setFetchErr(`Keine Daten im angefragten Zeitraum geliefert — Bestand unverändert (${observedBefore} Minuten).`);
        } else {
          setFetchMsg(`Ladejob ${job.jobId} fertig — Bestand und Stände neu gelesen.`);
        }
      } else {
        setFetchErr(`Ladejob ${job.jobId} endete mit Status ${job.state}${job.error ? ': ' + job.error : ''} — Bestand neu gelesen.`);
      }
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

  // WHY Wrapper statt Direktimport-Aufruf: storeExportRemote liefert
  // {sha256,size}; die Komponente hängt ihre standSig an, damit ein
  // gespeichertes Artefakt nur zum exakt gewählten Stand gilt.
  const storeExport = async (preview: PreviewResp, stillCurrent: () => boolean) => {
    const item = await storeExportRemote(cfg, preview, stillCurrent);
    return item ? { ...item, standSig } : undefined;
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
      // WHY downloadVerified (exportflow): Identität/Größe/SHA-256 werden
      // dort vor saveBlob geprüft — dieselbe Kette wie bisher, nur als
      // eigenes Modul mit eigener Verantwortung.
      const verified = await downloadVerified(cfg, hash, item.size, profile);
      if (!stillCurrent()) return;
      setDownloaded({ fileName: verified.fileName, sha256: hash, size: verified.size });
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

      <FetchSection
        fetchGateReason={fetchGateReason} locked={locked} unconfirmed={unconfirmed}
        runPlan={runPlan} activePlan={activePlan} hasWork={hasWork} startFetch={startFetch}
        fetchJob={fetchJob} fetchMsg={fetchMsg} fetchErr={fetchErr}
      />
      <ExportSection
        profile={profile} setProfile={setProfile} locked={locked}
        available={available} selected={selected} toggleField={toggleField}
        previewGateReason={previewGateReason} runPreview={runPreview}
        activePreview={activePreview} previewErr={previewErr}
        exportGateReason={exportGateReason} previewStale={previewStale} runStore={runStore}
        exportErr={exportErr} storedNow={storedNow}
        downloadGateReason={downloadGateReason} runDownloadArtifact={runDownloadArtifact}
        downloadErr={downloadErr} downloaded={downloaded}
      />
    </div>
  );
}
