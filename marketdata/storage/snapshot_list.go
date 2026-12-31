package storage

import (
	"sort"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
)

// ListSnapshots returns snapshot metadata for one series, newest first.
// WHY metadata only (manifests + manifest_entries + bar_objects):
// the infocard needs Stand-Auflösung and window pinning without reading
// Parquet (download-infokarte-plan §5 step 2). A snapshot is the union
// of its manifests (same identity rule as SnapshotBars); duplicate
// hashes across manifests count once so bytes are not double-counted.
func (s *Store) ListSnapshots(seriesID string) ([]app.SnapshotInfo, error) {
	// Distinct (snapshot, hash) pairs for the series: one hash may be
	// referenced by several manifests of the same snapshot.
	statsRows, err := s.DB.Query(`
		SELECT sh.snapshot_id, MIN(bo.start_ms), MAX(bo.end_ms),
		       COUNT(*), COALESCE(SUM(o.nbytes), 0)
		FROM (
			SELECT DISTINCT m.snapshot_id AS snapshot_id, me.hash AS hash
			FROM manifests m
			JOIN manifest_entries me ON me.manifest_id = m.manifest_id
			JOIN bar_objects bo2 ON bo2.hash = me.hash
			WHERE bo2.series_id = ?
		) sh
		JOIN bar_objects bo ON bo.hash = sh.hash
		LEFT JOIN objects o ON o.hash = sh.hash
		GROUP BY sh.snapshot_id`, seriesID)
	if err != nil {
		return nil, err
	}
	type row struct {
		info    app.SnapshotInfo
		minMs   int64
		maxMs   int64
		created time.Time
	}
	byID := map[string]*row{}
	var order []string
	for statsRows.Next() {
		var id string
		var minMs, maxMs, bytes int64
		var count int
		if err := statsRows.Scan(&id, &minMs, &maxMs, &count, &bytes); err != nil {
			statsRows.Close()
			return nil, err
		}
		if _, seen := byID[id]; !seen {
			order = append(order, id)
		}
		byID[id] = &row{
			info: app.SnapshotInfo{
				SnapshotID:     id,
				Start:          time.UnixMilli(minMs).UTC().Format(time.RFC3339),
				End:            time.UnixMilli(maxMs).UTC().Format(time.RFC3339),
				BarObjectCount: count,
				Bytes:          bytes,
			},
			minMs: minMs, maxMs: maxMs,
		}
	}
	if err := statsRows.Err(); err != nil {
		statsRows.Close()
		return nil, err
	}
	statsRows.Close()

	// created_at is RFC3339Nano text; parse before comparing because
	// lexicographic order breaks on trimmed fractional zeros.
	createdRows, err := s.DB.Query(`
		SELECT DISTINCT m.snapshot_id, m.created_at
		FROM manifests m
		JOIN manifest_entries me ON me.manifest_id = m.manifest_id
		JOIN bar_objects bo ON bo.hash = me.hash
		WHERE bo.series_id = ?`, seriesID)
	if err != nil {
		return nil, err
	}
	for createdRows.Next() {
		var id, raw string
		if err := createdRows.Scan(&id, &raw); err != nil {
			createdRows.Close()
			return nil, err
		}
		r := byID[id]
		if r == nil {
			continue
		}
		t, perr := time.Parse(time.RFC3339Nano, raw)
		if perr != nil {
			createdRows.Close()
			return nil, perr
		}
		if t.After(r.created) {
			r.created = t
		}
	}
	if err := createdRows.Err(); err != nil {
		createdRows.Close()
		return nil, err
	}
	createdRows.Close()

	out := make([]app.SnapshotInfo, 0, len(order))
	for _, id := range order {
		r := byID[id]
		r.info.CreatedAt = r.created.UTC().Format(time.RFC3339)
		out = append(out, r.info)
	}
	// Newest first by parsed timestamp (not the second-truncated string);
	// snapshot_id desc breaks ties deterministically.
	sort.Slice(out, func(i, j int) bool {
		ti, tj := byID[out[i].SnapshotID].created, byID[out[j].SnapshotID].created
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return out[i].SnapshotID > out[j].SnapshotID
	})
	return out, nil
}
