package storage

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// SnapshotBars reads the bars of the logical snapshot snapshotID,
// filtered by series and half-open range. WHY union over manifests:
// snapshot_id is the logical snapshot identity; each publication adds
// one immutable manifest (a page or series object), so a multi-series
// or multi-page snapshot is the union of its manifests in publication
// order (compare_get reads two series from ONE snapshot, 03). Every
// manifest stays immutable; a revised dataset gets a NEW snapshot_id
// (02: alter Snapshot bleibt) — union never rewrites history.

func (s *Store) latestManifest(snapshotID string) (manifestID string, entries []string, err error) {
	idRows, err := s.DB.Query(`SELECT manifest_id FROM manifests WHERE snapshot_id=? ORDER BY created_at, manifest_id`, snapshotID)
	if err != nil {
		return "", nil, err
	}
	var ids []string
	for idRows.Next() {
		var id string
		if err := idRows.Scan(&id); err != nil {
			idRows.Close()
			return "", nil, err
		}
		ids = append(ids, id)
	}
	if err := idRows.Err(); err != nil {
		idRows.Close()
		return "", nil, err
	}
	idRows.Close()
	if len(ids) == 0 {
		return "", nil, fmt.Errorf("snapshot not found: %s", snapshotID)
	}
	seen := map[string]bool{}
	for _, mid := range ids {
		rows, err := s.DB.Query(`SELECT hash FROM manifest_entries WHERE manifest_id=? ORDER BY position`, mid)
		if err != nil {
			return "", nil, err
		}
		for rows.Next() {
			var h string
			if err := rows.Scan(&h); err != nil {
				rows.Close()
				return "", nil, err
			}
			if !seen[h] {
				seen[h] = true
				entries = append(entries, h)
			}
		}
		if err := rows.Err(); err != nil {
			rows.Close()
			return "", nil, err
		}
		rows.Close()
	}
	return ids[len(ids)-1], entries, nil
}

func (s *Store) SnapshotExists(snapshotID string) bool {
	var n int
	_ = s.DB.QueryRow(`SELECT COUNT(*) FROM manifests WHERE snapshot_id=?`, snapshotID).Scan(&n)
	return n > 0
}

// SnapshotSeries lists the series that have bar objects in the snapshot.
func (s *Store) SnapshotSeries(snapshotID string) ([]string, error) {
	_, entries, err := s.latestManifest(snapshotID)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var out []string
	for _, h := range entries {
		var owner string
		if qerr := s.DB.QueryRow(`SELECT series_id FROM bar_objects WHERE hash=?`, h).Scan(&owner); qerr == nil && !seen[owner] {
			seen[owner] = true
			out = append(out, owner)
		}
	}
	sort.Strings(out)
	return out, nil
}

// SnapshotManifestEntries returns the immutable entry hashes (parents for
// fingerprints/lineage).
func (s *Store) SnapshotManifestEntries(snapshotID string) ([]string, error) {
	_, entries, err := s.latestManifest(snapshotID)
	return entries, err
}

func (s *Store) SnapshotBars(snapshotID, seriesID string, r domain.Range) ([]domain.Bar, error) {
	_, entries, err := s.latestManifest(snapshotID)
	if err != nil {
		return nil, err
	}
	var out []domain.Bar
	for _, h := range entries {
		// E7 fail-closed: every manifest entry must exist and match its
		// SHA-256; missing/corrupted objects block coverage instead of
		// being silently skipped as "other series" (02 step 4).
		data, err := s.readVerified(h)
		if err != nil {
			return nil, err
		}
		// WHY partition pruning (02): read only manifest objects whose
		// registered time span intersects the requested range; reading
		// every Parquet object of a 1M-bar series would blow the
		// interactive chart budget (05).
		var owner string
		var startMs, endMs int64
		qerr := s.DB.QueryRow(`SELECT series_id,start_ms,end_ms FROM bar_objects WHERE hash=?`, h).
			Scan(&owner, &startMs, &endMs)
		if qerr != nil || owner != seriesID {
			continue // raw entry or other series: not part of this read
		}
		if endMs <= r.Start.UnixMilli() || startMs >= r.End.UnixMilli() {
			continue // disjoint partition
		}
		bars, err := ReadBarsParquet(bytes.NewReader(data), int64(len(data)))
		if err != nil {
			return nil, err
		}
		for _, b := range bars {
			if !b.OpenTime.Before(r.Start) && b.OpenTime.Before(r.End) {
				out = append(out, b)
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].OpenTime.Before(out[j].OpenTime) })
	return out, nil
}

// RawFields derives the observed field catalog from the snapshot's raw
// payloads (02 F8): JSON-pointer paths with ~0/~1 escaping, array index
// segments collapsed to the schema position 0 with an explicit index
// marker, observed type variants per path. Reindexing old raw objects
// is a pure offline re-read — no provider contact.
func (s *Store) RawFields(snapshotID string) ([]app.FieldInfo, error) {
	_, entries, err := s.latestManifest(snapshotID)
	if err != nil {
		return nil, err
	}
	types := map[string]map[string]bool{}
	for _, h := range entries {
		data, err := s.readVerified(h)
		if err != nil {
			return nil, err
		}
		var owner string
		if qerr := s.DB.QueryRow(`SELECT series_id FROM bar_objects WHERE hash=?`, h).Scan(&owner); qerr == nil {
			continue // parquet entry, not raw payload
		}
		var v any
		if err := json.Unmarshal(data, &v); err != nil {
			continue // undecodable raw stays quarantined upstream; not a field source
		}
		walkFields(v, "", types, 0)
	}
	paths := make([]string, 0, len(types))
	for p := range types {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	out := make([]app.FieldInfo, 0, len(paths))
	for _, p := range paths {
		ts := make([]string, 0, len(types[p]))
		for t := range types[p] {
			ts = append(ts, t)
		}
		sort.Strings(ts)
		out = append(out, app.FieldInfo{
			FieldID: "observed/bars/v1" + p,
			Path:    p,
			Types:   ts,
			Status:  "observed",
		})
	}
	return out, nil
}

// readVerified enforces the CAS integrity contract (02/E7): missing or
// corrupted manifest objects block reads rather than understating coverage.
func (s *Store) readVerified(hash string) ([]byte, error) {
	data, err := os.ReadFile(s.CASPath(hash))
	if err != nil {
		return nil, fmt.Errorf("manifest object %s missing: %w", hash, err)
	}
	if got := HashBytes(data); got != hash {
		return nil, fmt.Errorf("manifest object %s hash mismatch (got %s)", hash, got)
	}
	return data, nil
}

func escapeSeg(s string) string {
	s = strings.ReplaceAll(s, "~", "~0")
	s = strings.ReplaceAll(s, "/", "~1")
	return s
}

func walkFields(v any, path string, types map[string]map[string]bool, depth int) {
	if depth > 8 {
		return
	}
	kind := jsonKind(v)
	if path != "" {
		if types[path] == nil {
			types[path] = map[string]bool{}
		}
		types[path][kind] = true
	}
	switch t := v.(type) {
	case map[string]any:
		for k, sub := range t {
			walkFields(sub, path+"/"+escapeSeg(k), types, depth+1)
		}
	case []any:
		for _, sub := range t {
			// Array positions are schema segments: index 0 representative,
			// typed by the [*] marker so object key "0" != index 0 (02 F8).
			walkFields(sub, path+"/[*]", types, depth+1)
		}
	}
}

func jsonKind(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case bool:
		return "boolean"
	case float64:
		return "number"
	case string:
		return "string"
	case []any:
		return "array"
	case map[string]any:
		return "object"
	}
	return "unknown"
}

var _ = time.Now
