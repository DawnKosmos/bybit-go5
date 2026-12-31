import { QueryClient, useQuery } from '@tanstack/react-query';
import * as Dialog from '@radix-ui/react-dialog';
import { useEffect, useState } from 'react';
import { call, defaultSelection, shouldRetryQuery, type DashboardConfig, type Selection } from './api';
import { providerIds, resolveSelection, type CapabilityRow } from './capabilitySelection';
import { AnalysisView, CurationView } from './views/Analysis';
import { ChartView } from './views/Chart';
import { CoverageView, JobsView } from './views/Coverage';
import { MaintenanceView, SourcesView } from './views/Sources';
import { AdminView, StockView } from './views/Stock';
import type { ViewProps } from './views/types';

const views = [
  { id: 'sources', label: 'Quellen und Märkte' },
  { id: 'coverage', label: 'Abdeckung und Abruf' },
  { id: 'jobs', label: 'Jobs' },
  { id: 'stock', label: 'Bestand und Qualität' },
  { id: 'analysis', label: 'Analyse und Metadaten' },
  { id: 'chart', label: 'Chart' },
  { id: 'curation', label: 'Kuration und Dataset' },
  { id: 'admin', label: 'Verwaltung' },
  { id: 'maintenance', label: 'Wartung' },
] as const;

type ViewID = (typeof views)[number]['id'];

function Shell({ cfg }: { cfg: DashboardConfig }) {
  const [view, setView] = useState<ViewID>('sources');
  const [sel, setSel] = useState<Selection>({ ...defaultSelection, ...cfg.initialSelection });
  const [jobsOpen, setJobsOpen] = useState(false);
  // WHY dynamisches Inventar (Provider-Plan P2): der Header-Provider
  // kommt aus capabilities_list, nicht aus einem <option value="bybit">.
  const caps = useQuery<{ items: CapabilityRow[] }>({
    queryKey: ['header-capabilities', cfg.actorId],
    queryFn: ({ signal }) => call(cfg, 'capabilities_list', {}, signal),
  });
  const capRows = caps.data?.items ?? [];
  const effectiveSel = capRows.length > 0 ? resolveSelection(sel, capRows) : sel;
  useEffect(() => {
    if (capRows.length > 0 && (effectiveSel.providerId !== sel.providerId || effectiveSel.capabilityId !== sel.capabilityId)) {
      setSel(effectiveSel);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [capRows, effectiveSel.providerId, effectiveSel.capabilityId]);
  const providers = providerIds(capRows);
  const [inspectorOpen, setInspectorOpen] = useState(false);
  const patch = (p: Partial<Selection>) => {
    // Parent change invalidates incompatible child selections (05).
    if ('capabilityId' in p) {
      setSel((s) => ({ ...s, ...p, seriesId: '', snapshotId: '' }));
      return;
    }
    setSel((s) => {
      const next = { ...s, ...p };
      // WHY only a changed series clears snapshotId: switching instruments
      // must not keep the old stand, while the InfoCard updating snapshotId
      // for the same series (Stand-Auflösung) stays intact.
      if ('seriesId' in p && p.seriesId !== s.seriesId) next.snapshotId = '';
      return next;
    });
  };
  const props: ViewProps = { cfg, sel: effectiveSel, patch };
  // WHY poll only while the jobs bar is visible AND active jobs exist;
  // never poll chart/coverage views (05).
  const active = useQuery<{ items: { state: string }[] }>({
    queryKey: ['active-jobs', cfg.actorId],
    refetchInterval: (q) => jobsOpen && (q.state.data?.items ?? []).some((j) =>
      ['queued', 'running', 'retry_wait', 'pausing', 'cancelling'].includes(j.state)) ? 2000 : false,
    queryFn: async () => {
      return call(cfg, 'jobs_list', {});
    },
  });
  useEffect(() => {
    document.documentElement.dataset.theme = cfg.theme ?? 'dark';
  }, [cfg.theme]);
  const render = (): React.ReactNode => {
    switch (view) {
      case 'sources': return <SourcesView {...props} />;
      case 'coverage': return <CoverageView {...props} />;
      case 'jobs': return <JobsView {...props} />;
      case 'stock': return <StockView {...props} onNavigate={(v) => setView(v as ViewID)} />;
      case 'analysis': return <AnalysisView {...props} />;
      case 'chart': return <ChartView {...props} />;
      case 'curation': return <CurationView {...props} />;
      case 'admin': return <AdminView {...props} />;
      case 'maintenance': return <MaintenanceView {...props} />;
    }
  };
  const inspector = (
    <div>
      <div className="md-label">Inspektor · Auswahl und Belege</div>
      <div style={{ display: 'grid', gap: 6, marginTop: 8 }}>
        <div><span className="md-label">Akteur</span> <span className="md-value">{cfg.actorId}</span></div>
        <div><span className="md-label">Quelle</span> <span className="md-value">{sel.providerId} · {sel.capabilityId}</span></div>
        <div><span className="md-label">Instrument</span> <span className="md-value">{sel.seriesId || 'nicht gewählt'}</span></div>
        <div><span className="md-label">Datenstand</span> <span className="md-value">{sel.snapshotId || 'lokal'}</span></div>
        <div><span className="md-label">Zeitachse / Raster</span> <span className="md-value">{sel.timeAxis} · {sel.raster}</span></div>
        <div><span className="md-label">Frische</span> <span className="md-warn">live NOT_RUN</span></div>
      </div>
    </div>
  );
  return (
    <div className="md-shell">
      <nav className="md-nav" aria-label="Ansichten">
        <div className="md-label" style={{ marginBottom: 8 }}>Marketdata</div>
        {views.map((v) => (
          <button key={v.id} className="md-btn" style={{ display: 'block', width: '100%', textAlign: 'left', marginBottom: 4 }}
            aria-current={view === v.id ? 'page' : undefined} onClick={() => setView(v.id)}>{v.label}</button>
        ))}
      </nav>
      {/* WHY provider-only header (download-infokarte-plan §4/§7.5): the
          UTC range picker moved into the InfoCard (single truth
          sel.rangeStart/End); the header carries nothing but the provider. */}
      <header className="md-top">
        <div className="md-top-row">
          <select aria-label="provider" value={effectiveSel.providerId}
            onChange={(e) => patch({ providerId: e.target.value, capabilityId: '', seriesId: '', snapshotId: '' })}>
            {providers.length === 0 && <option value={effectiveSel.providerId}>{effectiveSel.providerId || '—'}</option>}
            {providers.map((p) => <option key={p} value={p}>{p}</option>)}
          </select>
        </div>
      </header>
      <main className="md-main">{render()}</main>
      <aside className="md-inspector md-desktop-inspector" aria-label="Inspektor">{inspector}</aside>
      <footer className="md-jobs">
        <div style={{ display: 'flex', gap: 8, alignItems: 'center', marginBottom: jobsOpen ? 8 : 0 }}>
          {/* WHY Inspector trigger lives in the footer: it must stay
              reachable outside the provider-only header (plan §8). */}
          <button className="md-btn" onClick={() => setInspectorOpen(true)}>Inspektor öffnen</button>
          <Dialog.Root open={inspectorOpen} onOpenChange={setInspectorOpen}>
            <Dialog.Portal><Dialog.Overlay style={{ background: '#0008' }} />
              <Dialog.Content aria-describedby={undefined} style={{ position: 'fixed', inset: '10%', background: 'var(--surface)', padding: 16, border: '1px solid var(--line)' }}>
                <Dialog.Title className="md-label">Inspektor</Dialog.Title>
                {inspector}
                <Dialog.Close className="md-btn">Schließen</Dialog.Close>
              </Dialog.Content>
            </Dialog.Portal>
          </Dialog.Root>
          <button className="md-btn" aria-expanded={jobsOpen} onClick={() => setJobsOpen((v) => !v)}>
            Jobleiste {jobsOpen ? '▾' : '▸'} · {(active.data?.items ?? []).length} Einträge
          </button>
        </div>
        {jobsOpen && <JobsView {...props} />}
      </footer>
    </div>
  );
}

export { Shell };
export function makeQueryClient() {
  // WHY shouldRetryQuery instead of retry:false: transient provider or
  // network failures (declared retryable by the server) must recover
  // once instead of leaving empty lists; deterministic 4xx never retry.
  return new QueryClient({ defaultOptions: { queries: { retry: shouldRetryQuery, refetchOnWindowFocus: false } } });
}
