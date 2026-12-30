import { useQuery, type UseQueryResult } from '@tanstack/react-query';
import { useVirtualizer } from '@tanstack/react-virtual';
import { useEffect, useRef, useState, type ReactNode } from 'react';
import { ApiError, call, type DashboardConfig, type Selection } from '../api';
import { listQueryKey, queryKey } from '../queryKeys';

// WHY abort on key change: 05 requires discarding late responses after
// parent/selection changes; AbortSignal cancels the in-flight fetch.
// WHY opts.stable: list ops (instruments/capabilities) opt out of the
// selection key so selection patches never refetch the live provider list;
// all other ops keep the full selection key (stale-response rule).
export function useOp<T>(
  cfg: DashboardConfig,
  sel: Selection,
  op: string,
  params: Record<string, unknown>,
  enabled = true,
  opts?: { stable?: boolean; staleTime?: number },
): UseQueryResult<T, Error> {
  const key = opts?.stable
    ? listQueryKey(cfg, op, params)
    : queryKey(cfg, sel, op, [params]);
  return useQuery<T, Error>({
    queryKey: key,
    enabled,
    staleTime: opts?.staleTime ?? 2000,
    queryFn: ({ signal }) => call<T>(cfg, op, params, signal),
  });
}

export function StateBox({ query, empty }: { query: { isPending: boolean; error: Error | null }; empty?: boolean }) {
  if (query.isPending) return <div className="md-label" role="status">Laden …</div>;
  if (query.error) {
    const e = query.error;
    const code = e instanceof ApiError ? e.code : 'NETZ';
    const kind = code === 'FORBIDDEN' ? 'Fehlendes Recht' : code === 'UNAVAILABLE' ? 'Fähigkeit nicht verfügbar' : 'Fehler';
    return <div className="md-err" role="alert">{kind} ({code}): {e.message}</div>;
  }
  if (empty) return <div className="md-label">Leer · keine Belege im gewählten Fenster</div>;
  return null;
}

export interface Column<T> { key: string; header: string; render: (row: T) => ReactNode; width?: number }

// Virtualized table (TanStack Table API shape + Virtual) for 10.000+
// catalogue entries without rendering the whole DOM (05).
export function DataTable<T>({ rows, columns, height = 360 }: { rows: T[]; columns: Column<T>[]; height?: number }) {
  const parent = useRef<HTMLDivElement>(null);
  const virtual = useVirtualizer({
    count: rows.length,
    getScrollElement: () => parent.current,
    estimateSize: () => 32,
    overscan: 8,
  });
  // WHY header outside the relative row container: previously the sticky
  // header sat inside it and the first virtual row (top: 0) rendered
  // underneath it — invisible in single-row tables like the job bar
  // (Sebastian screenshot, 2026-12-29). As a sibling it sticks on scroll
  // while rows flow below it and slide under it naturally.
  return (
    <div ref={parent} style={{ height, maxWidth: '100%', overflow: 'auto' }} className="tabular">
      <div className="md-table" style={{ position: 'sticky', top: 0, zIndex: 1, background: 'var(--surface)' }}>
        <div style={{ display: 'flex' }}>
          {columns.map((c) => (
            <div key={c.key} className="md-label" style={{ width: c.width ?? 160, flexShrink: 0, padding: '6px 8px' }}>{c.header}</div>
          ))}
        </div>
      </div>
      <div style={{ position: 'relative', height: virtual.getTotalSize() }}>
        {virtual.getVirtualItems().map((vi) => {
          const row = rows[vi.index];
          if (!row) return null;
          return (
            <div key={vi.key} style={{ position: 'absolute', top: vi.start, left: 0, width: '100%', display: 'flex',
              borderBottom: '1px solid var(--line)', height: vi.size, alignItems: 'center' }}>
              {/* WHY nowrap on cells below: long unbroken values (job ids,
                  checkpoint timestamps) otherwise wrap to a second line
                  that the fixed 32px row height clips half-way
                  (Sebastian screenshot, 2026-12-29); ellipsis applies on x. */}
              {columns.map((c) => (
                <div key={c.key} style={{ width: c.width ?? 160, flexShrink: 0, padding: '0 8px', overflow: 'hidden', textOverflow: 'ellipsis', whiteSpace: 'nowrap' }}>
                  {c.render(row)}
                </div>
              ))}
            </div>
          );
        })}
      </div>
    </div>
  );
}

function utcParts(iso: string): { date: string; time: string; h: number; m: number; s: number } {
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) {
    return { date: '2026-01-01', time: '00:00:00', h: 0, m: 0, s: 0 };
  }
  return {
    date: d.toISOString().slice(0, 10),
    time: d.toISOString().slice(11, 19),
    h: d.getUTCHours(), m: d.getUTCMinutes(), s: d.getUTCSeconds(),
  };
}

function clamp(n: number, max: number) { return Math.max(0, Math.min(max, Math.floor(n) || 0)); }

// UTC calendar only (05/F4): no free date text, no local DST conversion;
// picker only proposes values, never fetches.
// WHY no hour/minute/second steppers (Sebastian, 2026-12-29): the +/−
// buttons made numbers accidentally switchable; only the calendar date
// (year/month/day) is changed by the user, the time of day stays fixed
// at the initial value carried in start/end. WHY rows stacked: Start and
// Ende are separate rows so the picker reads the same at any window
// width instead of collapsing onto one line when maximized.
export function UtcRangePicker({ start, end, onChange }: {
  start: string; end: string; onChange: (start: string, end: string) => void;
}) {
  const [s, setS] = useState(utcParts(start));
  const [e, setE] = useState(utcParts(end));
  useEffect(() => { setS(utcParts(start)); setE(utcParts(end)); }, [start, end]);
  const build = (p: typeof s) => `${p.date}T${String(clamp(p.h, 23)).padStart(2, '0')}:${String(clamp(p.m, 59)).padStart(2, '0')}:${String(clamp(p.s, 59)).padStart(2, '0')}Z`;
  const emit = (nextS: typeof s, nextE: typeof e) => { onChange(build(nextS), build(nextE)); };
  return (
    <div className="tabular" style={{ display: 'grid', gap: 6 }}>
      {(['s', 'e'] as const).map((w) => {
        const p = w === 's' ? s : e;
        return (
          <div key={w} style={{ display: 'flex', gap: 4, alignItems: 'center' }}>
            <span className="md-label">{w === 's' ? 'UTC-Fenster · Start' : 'Ende exkl.'}</span>
            <input type="date" value={p.date} aria-label={`${w}-datum`} onChange={(ev) => {
              const next = { ...p, date: ev.target.value };
              if (w === 's') { setS(next); emit(next, e); } else { setE(next); emit(s, next); }
            }} />
          </div>
        );
      })}
    </div>
  );
}
