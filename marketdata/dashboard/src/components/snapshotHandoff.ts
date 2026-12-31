// Pure snapshot handoff rule (Befund B3/B4) — extracted from
// SnapshotPicker.tsx so the rule stays unit-testable without JSX.
// WHY standalone (no runtime import of infocard/model): Node's ESM
// test loader cannot resolve extensionless runtime imports, and the
// handoff needs exactly one fact — the newest stand. snapshots_list
// is newest-first (storage.ListSnapshots), and createdAt ISO strings
// sort lexicographically, so the newest stand is the max createdAt.
// An explicit stand always wins; no series/no stands -> no handoff
// (views stay visibly locked instead of "snapshot not found:").
import type { Selection } from '../api';
import type { SnapshotInfo } from './infocard/model';

export function pickSnapshot(
  sel: Pick<Selection, 'seriesId' | 'snapshotId'>,
  items: SnapshotInfo[],
): string | undefined {
  if (!sel.seriesId || sel.snapshotId || !items.length) return undefined;
  let newest = items[0]!;
  for (const s of items) {
    if (s.createdAt > newest.createdAt) newest = s;
  }
  return newest.snapshotId;
}
