import { coverageDisplay, type CoverageItem } from './model';

// Bestand bar per plan §4/§4.1: green = confirmed present slots, red =
// confirmed gaps, hatched neutral = unknown denominator (never red or
// green). Counts and gap list come verbatim from coverage_get via
// coverageDisplay so UI numbers match the API.
export function StockBar({ item }: { item?: CoverageItem }) {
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
