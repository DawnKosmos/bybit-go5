// Snapshot handoff for Analyse/Chart/Kuration (Befund B3/B4, Plan v2 L2).
// WHY this component exists: before 2026-12-30 nothing in the dashboard
// ever set `sel.snapshotId` except a deep link (main.tsx) — the views
// stayed dead ("snapshot not found:", disabled preview buttons) even
// after a successful load. The picker resolves the newest stand for
// the selected series via snapshots_list and writes it into the shared
// selection, which is the single handoff the three views consume.
import { useEffect } from 'react';
import type { DashboardConfig, Selection } from '../api';
import { useOp } from './Common';
import { pickSnapshot } from './snapshotHandoff';
import type { SnapshotInfo } from './infocard/model';

interface SnapshotListData { items?: SnapshotInfo[] }

export function SnapshotPicker({ cfg, sel, patch }: {
  cfg: DashboardConfig;
  sel: Selection;
  patch: (p: Partial<Selection>) => void;
}) {
  const snaps = useOp<SnapshotListData>(cfg, sel, 'snapshots_list', {
    seriesId: sel.seriesId,
  }, Boolean(sel.seriesId));
  const items = snaps.data?.items ?? [];

  // WHY effect (not render): patching the parent selection during
  // render would loop; the effect hands off exactly once per empty
  // selection, guarded by pickSnapshot returning undefined afterwards.
  useEffect(() => {
    const next = pickSnapshot(sel, items);
    if (next) patch({ snapshotId: next });
  }, [sel.seriesId, sel.snapshotId, items, patch]);

  if (!sel.seriesId) {
    return <div className="md-warn" role="status">Kein Instrument gewählt — zuerst in „Quellen und Märkte“ ein Instrument öffnen und Daten laden.</div>;
  }
  if (snaps.isPending) return <div className="md-label" role="status">Stände werden geprüft …</div>;
  if (snaps.error) return <div className="md-err" role="alert">Stände nicht lesbar: {snaps.error.message}</div>;
  if (!items.length) {
    return <div className="md-warn" role="status">Kein Stand vorhanden — zuerst Daten über „Abdeckung und Abruf“ oder die Infokarte laden.</div>;
  }
  return (
    <label style={{ display: 'flex', gap: 8, alignItems: 'center', flexWrap: 'wrap' }}>
      <span className="md-label">Stand (Snapshot)</span>
      <select
        aria-label="snapshot"
        value={sel.snapshotId}
        onChange={(e) => patch({ snapshotId: e.target.value })}
        style={{ maxWidth: '100%', minWidth: 0 }}
      >
        {!sel.snapshotId && <option value="">Bitte Stand wählen …</option>}
        {items.map((s) => (
          <option key={s.snapshotId} value={s.snapshotId}>
            {s.start ?? '?'} → {s.end ?? '?'} · {s.barObjectCount} Objekte · {s.snapshotId}
          </option>
        ))}
      </select>
    </label>
  );
}
