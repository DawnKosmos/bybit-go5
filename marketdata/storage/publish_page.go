package storage

import (
	"bytes"
	"fmt"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// PublishBarsPage runs one fetched page through the A2 journal:
// raw capture sealed + committed, bars as Parquet CAS object, then one
// atomic manifest publication (snapshot pinned by the returned ID).
// WHY raw first: the raw evidence must be durable before any derived
// object claims coverage (02 storage steps 1-3).
func (s *Store) PublishBarsPage(parentJob, seriesID, snapshotID, checkpoint string, bars []domain.Bar, raw []byte) (string, error) {
	att, err := s.BeginAttempt("job:"+parentJob, parentJob, checkpoint)
	if err != nil {
		return "", err
	}
	if err := s.WriteTemp(att.ID, raw); err != nil {
		return "", err
	}
	epoch, err := s.AcquireLease(att.ID, "worker-1")
	if err != nil {
		return "", err
	}
	rawHash, _, err := s.Seal(att.ID, epoch)
	if err != nil {
		return "", err
	}
	if err := s.CommitRaw(att.ID, epoch); err != nil {
		return "", err
	}
	var pq bytes.Buffer
	if err := WriteBarsParquet(&pq, bars); err != nil {
		return "", fmt.Errorf("parquet encode: %w", err)
	}
	parquetHash, err := s.PutBytes(pq.Bytes())
	if err != nil {
		return "", err
	}
	if len(bars) > 0 {
		if err := s.RegisterBarsObject(seriesID, parquetHash, bars[0].OpenTime, bars[len(bars)-1].EndExclusive); err != nil {
			return "", err
		}
	}
	if err := s.Stage(att.ID, epoch, ""); err != nil {
		return "", err
	}
	mf := Manifest{
		ID:         domain.NewID("mf"),
		SnapshotID: snapshotID,
		Checkpoint: checkpoint,
		Entries:    []string{rawHash, parquetHash},
		Parents:    []string{seriesID},
	}
	if err := s.Publish(att.ID, epoch, mf); err != nil {
		return "", err
	}
	return mf.ID, nil
}
