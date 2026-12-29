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
  // WHY retryable travels with the error: the server already declares
  // transient failures (e.g. PROVIDER_DOWN on a TLS EOF) retryable in
  // the envelope; the query layer retries exactly those, never 4xx.
  // WHY explicit fields instead of parameter properties: Node's type
  // stripping (dashboard/tests) cannot parse parameter properties.
  code: string;
  field?: string;
  retryable: boolean;
  constructor(code: string, message: string, field?: string, retryable = false) {
    super(message);
    this.name = 'ApiError';
    this.code = code;
    this.field = field;
    this.retryable = retryable;
  }
}

const MAX_QUERY_RETRIES = 2;

// WHY bounded and selective: the global client used retry:false, so one
// transient EOF from api.bybit.com emptied every list for the whole
// session. Retry only server-declared retryable errors and fetch-level
// TypeErrors (server unreachable), at most MAX_QUERY_RETRIES times.
export function shouldRetryQuery(failureCount: number, error: unknown): boolean {
  if (failureCount >= MAX_QUERY_RETRIES) return false;
  if (error instanceof ApiError) return error.retryable;
  return error instanceof TypeError;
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

// WHY keine Provider-/Capability-Literale (Provider-Plan P2/§4.3):
// die Auswahl wird beim Einstieg aus capabilities_list abgeleitet
// (capabilitySelection.resolveSelection). Ein leerer Start ist
// zulässig, bis das Inventar geladen ist.
export const defaultSelection: Selection = {
  providerId: '',
  capabilityId: '',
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
    // WHY flat fallback: transport-level guards answer with a flat
    // {code,message,retryable} body instead of the envelope error node;
    // without this read, LIMIT/transport errors lost code and retry flag.
    const flat = body as unknown as { code?: string; message?: string; retryable?: boolean };
    throw new ApiError(
      body.error?.code ?? flat.code ?? 'TRANSPORT',
      body.error?.message ?? flat.message ?? `HTTP ${response.status}`,
      body.error?.field,
      body.error?.retryable ?? flat.retryable ?? response.status >= 500,
    );
  }
  return body.result as T;
}

