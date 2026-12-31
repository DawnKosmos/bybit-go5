import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { makeQueryClient, Shell } from './App';
import { defaultSelection, type DashboardConfig, type Selection } from './api';
import './theme.css';

// Mount contract (05): target container + config for API base, session,
// theme and initial selection; returns a cleanup function that removes
// every listener, timer, query cache and chart instance.
export function mount(target: HTMLElement, cfg: DashboardConfig): () => void {
  const client = makeQueryClient();
  const root = createRoot(target);
  root.render(<StrictMode><QueryClientProvider client={client}>
    <Shell cfg={cfg} />
  </QueryClientProvider></StrictMode>);
  return () => {
    root.unmount();
    client.clear();
    target.replaceChildren();
  };
}

// WHY strict allowlist: deep links select existing local snapshots/series
// only; free provider/API text is never accepted from the URL (05).
const SAFE = /^[A-Za-z0-9_.:-]{1,128}$/;
function deepSelection(): Partial<Selection> {
  const q = new URLSearchParams(window.location.search);
  const out: Partial<Selection> = {};
  for (const k of ['snapshotId', 'seriesId'] as const) {
    const v = q.get(k);
    if (v && SAFE.test(v)) out[k] = v;
  }
  return out;
}

const auto = document.getElementById('root');
if (auto) {
  const cfg: DashboardConfig = {
    // WHY ?? not ||: an empty attribute explicitly means the server root
    // (/api/v1), never the relative Vite base (./api/v1 under /ui/).
    apiBase: document.documentElement.dataset.apiBase ?? import.meta.env.BASE_URL.replace(/\/$/, ''),
    actorId: 'actor_ui',
    theme: (document.documentElement.dataset.theme as 'dark' | 'light') ?? 'dark',
    csrfToken: document.querySelector('meta[name="md-csrf"]')?.getAttribute('content') ?? undefined,
    initialSelection: { ...defaultSelection, ...deepSelection() },
  };
  const cleanup = mount(auto, cfg);
  // WHY exposed mount handle: E8c verifies ten mount/unmount cycles against
  // the same contract embedders use, including timer/listener/chart cleanup.
  (window as unknown as { __mdMount?: unknown }).__mdMount = {
    mount, cfg, target: auto, cleanup,
  };
}
