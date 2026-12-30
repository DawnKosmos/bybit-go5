package storage

// WHY profile_publications is the durable target→artifact index for the
// instrument card. A format name alone cannot identify a stored dataset:
// each publication binds target_key, span, field schema and verified CAS
// hash. Jobs, raw snapshots, export plans and other profiles never count
// as target stock (plan infokarte-profilbestand §1).

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/DawnKosmos/bybit-go5/marketdata/app"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
	"github.com/DawnKosmos/bybit-go5/marketdata/outputs"
)

const profilePublicationsSchema = `
CREATE TABLE IF NOT EXISTS profile_publications(
	pub_id TEXT PRIMARY KEY,
	target_key TEXT NOT NULL,
	provider_id TEXT NOT NULL,
	capability_id TEXT NOT NULL,
	series_id TEXT NOT NULL,
	interval TEXT NOT NULL,
	profile TEXT NOT NULL,
	profile_params TEXT NOT NULL DEFAULT '',
	field_schema TEXT NOT NULL,
	start_ms INTEGER NOT NULL,
	end_ms INTEGER NOT NULL,
	artifact_hash TEXT NOT NULL REFERENCES objects(hash),
	row_count INTEGER NOT NULL,
	created_at TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS idx_profile_pub_target
	ON profile_publications(target_key, start_ms, end_ms, created_at);
`

func (s *Store) ensureProfilePublications() error {
	_, err := s.DB.Exec(profilePublicationsSchema)
	return err
}

func (s *Store) SaveProfilePublication(p app.ProfilePublication) error {
	if err := s.ensureProfilePublications(); err != nil {
		return err
	}
	if p.PubID == "" || len(p.ArtifactHash) != 64 {
		return fmt.Errorf("publication requires pubId and sha256 artifactHash")
	}
	if err := s.VerifyObject(p.ArtifactHash); err != nil {
		return fmt.Errorf("publication artifact unverifiable: %w", err)
	}
	schema, err := json.Marshal(p.FieldSchema)
	if err != nil {
		return err
	}
	if p.CreatedAt == "" {
		p.CreatedAt = s.now().Format(time.RFC3339Nano)
	}
	_, err = s.DB.Exec(`INSERT INTO profile_publications(
		pub_id,target_key,provider_id,capability_id,series_id,interval,profile,profile_params,
		field_schema,start_ms,end_ms,artifact_hash,row_count,created_at)
		VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)
		ON CONFLICT(pub_id) DO NOTHING`,
		p.PubID, p.TargetKey, p.ProviderID, p.CapabilityID, p.SeriesID, p.Interval,
		p.Profile, p.Params, string(schema), p.Range.Start.UnixMilli(), p.Range.End.UnixMilli(),
		p.ArtifactHash, p.Rows, p.CreatedAt)
	return err
}

func (s *Store) ListProfilePublications(targetKey string) ([]app.ProfilePublication, error) {
	if err := s.ensureProfilePublications(); err != nil {
		return nil, err
	}
	rows, err := s.DB.Query(`SELECT pub_id,target_key,provider_id,capability_id,series_id,interval,
		profile,profile_params,field_schema,start_ms,end_ms,artifact_hash,row_count,created_at
		FROM profile_publications WHERE target_key=? ORDER BY created_at, pub_id`, targetKey)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []app.ProfilePublication
	for rows.Next() {
		var p app.ProfilePublication
		var schema string
		var startMs, endMs int64
		if err := rows.Scan(&p.PubID, &p.TargetKey, &p.ProviderID, &p.CapabilityID, &p.SeriesID,
			&p.Interval, &p.Profile, &p.Params, &schema, &startMs, &endMs,
			&p.ArtifactHash, &p.Rows, &p.CreatedAt); err != nil {
			return nil, err
		}
		if err := json.Unmarshal([]byte(schema), &p.FieldSchema); err != nil {
			return nil, fmt.Errorf("publication %s field schema: %w", p.PubID, err)
		}
		p.Range = domain.Range{Start: time.UnixMilli(startMs).UTC(), End: time.UnixMilli(endMs).UTC()}
		out = append(out, p)
	}
	return out, rows.Err()
}

// ReadProfileRows verifies the CAS object by SHA-256 and decodes it
// according to the profile format. WHY fail-closed: a missing/corrupt or
// unparseable artifact must surface as a concrete read error, never as
// "no stock" (plan §1/§2).
func (s *Store) ReadProfileRows(profile, hash string, order int64) ([]app.ProfileRow, error) {
	data, err := s.readVerified(hash)
	if err != nil {
		return nil, err
	}
	switch profile {
	case app.ProfileNewCSV:
		header, records, err := outputs.ParseNewCSV(data)
		if err != nil {
			return nil, err
		}
		out := make([]app.ProfileRow, 0, len(records))
		for i, rec := range records {
			row := app.ProfileRow{
				Fields: map[string]string{}, Presence: map[string]domain.Presence{},
				Source: hash, Order: order,
			}
			for c, name := range header {
				v := rec[c]
				row.Fields[name] = v
				if strings.TrimSpace(v) == "" {
					row.Presence[name] = domain.Missing
				} else {
					row.Presence[name] = domain.Present
				}
			}
			ts, ok := row.Fields["openTime"]
			if !ok {
				return nil, fmt.Errorf("new-csv row %d has no openTime column", i+2)
			}
			t, perr := domain.ParseUTC(ts)
			if perr != nil {
				return nil, fmt.Errorf("new-csv row %d openTime: %w", i+2, perr)
			}
			row.OpenTime = t
			row.SeriesID = row.Fields["seriesId"]
			// WHY key fields are always present: openTime/seriesId are
			// structural dataset keys, not optional measured values.
			row.Presence["openTime"], row.Presence["seriesId"] = domain.Present, domain.Present
			out = append(out, row)
		}
		return out, nil
	case app.ProfileParquet:
		bars, err := ReadBarsParquetBytes(data)
		if err != nil {
			return nil, err
		}
		out := make([]app.ProfileRow, 0, len(bars))
		for _, b := range bars {
			out = append(out, barToProfileRow(b, hash, order))
		}
		return out, nil
	case app.ProfileMLParquet:
		examples, err := ReadMLParquetBytes(data)
		if err != nil {
			return nil, err
		}
		out := make([]app.ProfileRow, 0, len(examples))
		for _, ex := range examples {
			row := app.ProfileRow{
				SeriesID: ex.SeriesID, OpenTime: ex.DecisionTime,
				Fields: map[string]string{"openTime": domain.FormatUTC(ex.DecisionTime), "seriesId": ex.SeriesID},
				Presence: map[string]domain.Presence{
					"openTime": domain.Present, "seriesId": domain.Present,
				},
				Source: hash, Order: order,
			}
			for name, v := range ex.Features {
				if v == nil {
					row.Presence[name] = domain.Null
					continue
				}
				row.Fields[name], row.Presence[name] = *v, domain.Present
			}
			out = append(out, row)
		}
		return out, nil
	}
	return nil, fmt.Errorf("unsupported profile %q", profile)
}

func barToProfileRow(b domain.Bar, source string, order int64) app.ProfileRow {
	row := app.ProfileRow{
		SeriesID: b.SeriesID, OpenTime: b.OpenTime,
		Fields: map[string]string{
			"openTime": domain.FormatUTC(b.OpenTime), "seriesId": b.SeriesID,
		},
		Presence: map[string]domain.Presence{
			"openTime": domain.Present, "seriesId": domain.Present,
		},
		Source: source, Order: order,
	}
	values := map[string]string{
		"open": b.Open, "high": b.High, "low": b.Low,
		"close": b.Close, "volume": b.Volume, "turnover": b.Turnover,
	}
	for name, v := range values {
		pres, ok := b.Presence[name]
		if !ok {
			pres = domain.Missing
		}
		row.Presence[name] = pres
		if pres == domain.Present {
			row.Fields[name] = v
		}
	}
	return row
}

