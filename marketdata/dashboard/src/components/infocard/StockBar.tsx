import { coverageDisplay, type CoverageItem } from './model';
import { SkeletonLine } from './Skeleton';

// Bestand bar per plan §4/§4.1: green = confirmed present slots, red =
// confirmed gaps, hatched neutral = unknown denominator (never red or
// green). Counts and gap list come verbatim from coverage_get via
// coverageDisplay so UI numbers match the API.
// WHY loading branch: keeps the section height stable and visible while
// coverage_get is in flight, instead of flashing "unknown" (hatched).
export function StockBar({ item, loading, error }: { item?: CoverageItem; loading?: boolean; error?: string }) {
  // WHY error before the hatched unknown bar: a failed coverage_get must
  // read as a visible failure, never as a neutral placeholder bar that
  // looks like "no data" (2026-12-29 dashboard feedback).
  if (error) {
    return (
      <div style={{ display: 'grid', gap: 4 }}>
        <div className="md-label">Bestand im Zeitraum</div>
        <div className="md-err" role="alert">Bestand nicht lesbar: {error}</div>
      </div>
    );
  }
  if (loading) {
    return (
      <div style={{ display: 'grid', gap: 4 }} aria-busy="true">
        <div className="md-label">Bestand im Zeitraum</div>
        <SkeletonLine height={18} />
        <SkeletonLine width="60%" />
      </div>
    );
  }
  const d = coverageDisplay(item);
  return (
    <div style={{ display: 'grid', gap: 4 }}>
      <div className="md-label">Bestand im Zeitraum</div>
      <div
        role="img"
        aria-label={`Bestand: ${d.summary}`}
        title={d.summary}
        style={{
          display: 'flex', height: 18, border: '1px solid var(--line)',
          overflow: 'hidden', background: 'var(--surface)',
        }}
      >
        {d.segments.map((s, i) => (
          <div
            key={i}
            className={s.kind === 'unknown' ? 'md-hatch' : undefined}
            style={{
              flexGrow: s.flex, flexBasis: 0, minWidth: 0,
              background: s.kind === 'ok' ? 'var(--positive)'
                : s.kind === 'gap' ? 'var(--red)' : undefined,
            }}
          />
        ))}
      </div>
      <div className={`tabular ${d.known ? '' : 'md-warn'}`} style={{ fontSize: 12 }}>
        {d.summary}
        {d.known && (item?.duplicates ?? 0) > 0 && (
          <span className="md-err"> · {item?.duplicates} doppelte Slot(s) erkannt</span>
        )}
      </div>
      {d.gapsText && (
        <div className="md-label tabular" style={{ textTransform: 'none', wordBreak: 'break-word' }}>
          Lücken: {d.gapsText}
        </div>
      )}
    </div>
  );
}
