// Typed API client over the 37-operation registry (03/05).
// WHY query keys carry actor/snapshot/selection/timeAxis/raster/recipe:
// late responses after a parent change are discarded, never shown (05).

export interface Envelope<T = unknown> {
  requestId: string;
  contractVersion: string;
  timestamp: string;
  generation: number;
  result?: T;
  error?: {
    code: string;
    message: string;
    field?: string;
    retryable: boolean;
    isError: boolean;
  };
}

export class ApiError extends Error {
  constructor(public code: string, message: string, public field?: string) {
    super(message);
    this.name = 'ApiError';
  }
}

export interface DashboardConfig {
  apiBase: string;
  actorId: string;
  theme?: 'dark' | 'light';
  session?: string;
  csrfToken?: string;
  // WHY mount config: embedders supply an initial selection (e.g. deep link
  // to an existing snapshot) without adding a fachliche API operation (05).
  initialSelection?: Partial<Selection>;
}

export interface Selection {
  providerId: string;
  capabilityId: string;
  seriesId: string;
  snapshotId: string;
  rangeStart: string;
  rangeEnd: string;
  timeAxis: 'event' | 'publication' | 'receipt';
  raster: string;
  recipeVersion: number;
}

export const defaultSelection: Selection = {
  providerId: 'bybit',
  capabilityId: 'bybit.spot.bars.pt1m',
  seriesId: '',
  snapshotId: '',
  rangeStart: '2026-01-01T00:00:00Z',
  rangeEnd: '2026-01-01T01:00:00Z',
  timeAxis: 'event',
  raster: 'PT1M',
  recipeVersion: 1,
};

export interface RangeParam { start: string; end: string }

export function selectionParts(s: Selection) {
  return {
    range: { start: s.rangeStart, end: s.rangeEnd } satisfies RangeParam,
    timeAxis: s.timeAxis,
    raster: s.raster,
  };
}

export async function call<T>(
  cfg: DashboardConfig,
  operation: string,
  params: Record<string, unknown>,
  signal?: AbortSignal,
): Promise<T> {
  const response = await fetch(`${cfg.apiBase.replace(/\/$/, '')}/api/v1/${operation}`, {
    method: 'POST',
    headers: {
      'Content-Type': 'application/json',
      ...(cfg.csrfToken ? { 'X-CSRF-Token': cfg.csrfToken } : {}),
      ...(cfg.session ? { Authorization: `Bearer ${cfg.session}` } : {}),
    },
    body: JSON.stringify(params),
    signal,
    credentials: 'same-origin',
    cache: 'no-store',
  });
  const body = (await response.json()) as Envelope<T>;
  if (body.error || !response.ok) {
    throw new ApiError(body.error?.code ?? 'TRANSPORT', body.error?.message ?? `HTTP ${response.status}`, body.error?.field);
  }
  return body.result as T;
}

export function queryKey(cfg: DashboardConfig, s: Selection, op: string, extra: unknown[] = []): readonly unknown[] {
  // WHY: any selection change yields a new key so TanStack Query never
  // reuses stale results from a different parent/axis/raster/recipe.
  return [cfg.actorId, s.snapshotId, s.seriesId, s.capabilityId, s.rangeStart, s.rangeEnd,
    s.timeAxis, s.raster, s.recipeVersion, op, ...extra] as const;
}
