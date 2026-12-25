import { StrictMode } from 'react';
import { createRoot } from 'react-dom/client';
import { QueryClientProvider } from '@tanstack/react-query';
import { makeQueryClient, Shell } from './App';
import type { DashboardConfig } from './api';
import './theme.css';

// Mount contract (05): target container + config for API base, session
// and theme; returns a cleanup function that removes every listener,
// timer, query cache and chart instance.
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

const auto = document.getElementById('root');
if (auto) {
  const cfg: DashboardConfig = {
    apiBase: import.meta.env.BASE_URL.replace(/\/$/, ''),
    actorId: 'actor_ui',
    theme: (document.documentElement.dataset.theme as 'dark' | 'light') ?? 'dark',
  };
  mount(auto, cfg);
}
