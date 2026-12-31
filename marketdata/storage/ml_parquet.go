package storage

import (
	"bytes"
	"fmt"
	"io"

	"github.com/parquet-go/parquet-go"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// ML example Parquet (04 ML profile v1): fixed schema over the six bar
// fields as last-value features. WHY fixed: typed Parquet columns keep
// the DECIMAL(38,18) exactness contract; arbitrary derived feature
// names are rejected by the caller before this writer runs.
type mlRow struct {
	DecisionTimeMs int64     `parquet:"decision_time_ms"`
	SeriesID       string    `parquet:"series_id"`
	FeatureStartMs int64     `parquet:"feature_start_ms"`
	LabelTimeMs    *int64    `parquet:"label_time_ms,optional"`
	Label          *[16]byte `parquet:"label,decimal(18:38),optional"`
	FeatOpen       *[16]byte `parquet:"feat_open,decimal(18:38),optional"`
	FeatHigh       *[16]byte `parquet:"feat_high,decimal(18:38),optional"`
	FeatLow        *[16]byte `parquet:"feat_low,decimal(18:38),optional"`
	FeatClose      *[16]byte `parquet:"feat_close,decimal(18:38),optional"`
	FeatVolume     *[16]byte `parquet:"feat_volume,decimal(18:38),optional"`
	FeatTurnover   *[16]byte `parquet:"feat_turnover,decimal(18:38),optional"`
	FeatureBars    int64     `parquet:"feature_bars"`
	Split          string    `parquet:"split"`
	Mode           string    `parquet:"mode"`
}

func encodeDecimalStr(v *string) (*[16]byte, error) {
	if v == nil {
		return nil, nil
	}
	canon, err := domain.CanonicalDecimal(*v)
	if err != nil {
		return nil, err
	}
	enc, err := EncodeDecimal128(canon)
	if err != nil {
		return nil, err
	}
	return &enc, nil
}

// WriteMLParquet writes accepted ML examples (excluded stay in the JSON
// manifest only). Feature fields outside the six bar fields are an
// error at the caller, never silently dropped here.
func WriteMLParquet(w io.Writer, examples []compute.MLExample) error {
	// WHY explizites Schema wie in WriteBarsParquet: eine leere Beispielmenge
	// darf keinen nil-ColumnWriters-Panic beim Close erzeugen, sondern
	// schreibt ein gültiges Parquet-Objekt mit festem Schema.
	pw := parquet.NewWriter(w, parquet.SchemaOf(mlRow{}), parquet.Compression(&parquet.Snappy))
	for _, ex := range examples {
		row := mlRow{
			DecisionTimeMs: ex.DecisionTime.UnixMilli(),
			SeriesID:       ex.SeriesID,
			FeatureStartMs: ex.FeatureStart.UnixMilli(),
			FeatureBars:    int64(ex.FeatureBars),
			Split:          ex.Split,
			Mode:           ex.Mode,
		}
		if ex.LabelTime != nil {
			ms := ex.LabelTime.UnixMilli()
			row.LabelTimeMs = &ms
		}
		var err error
		if row.Label, err = encodeDecimalStr(ex.Label); err != nil {
			return fmt.Errorf("label: %w", err)
		}
		feats := map[string]*[16]byte{}
		for _, f := range []string{"open", "high", "low", "close", "volume", "turnover"} {
			enc, ferr := encodeDecimalStr(ex.Features[f])
			if ferr != nil {
				return fmt.Errorf("feature %s: %w", f, ferr)
			}
			feats[f] = enc
		}
		row.FeatOpen, row.FeatHigh, row.FeatLow = feats["open"], feats["high"], feats["low"]
		row.FeatClose, row.FeatVolume, row.FeatTurnover = feats["close"], feats["volume"], feats["turnover"]
		if err := pw.Write(row); err != nil {
			return err
		}
	}
	return pw.Close()
}

// ReadMLParquetBytes reads a complete verified ML Parquet artifact.
// WHY thin wrapper: targeted profile reads share the exact A6 decoder.
func ReadMLParquetBytes(data []byte) ([]compute.MLExample, error) {
	return ReadMLParquet(bytes.NewReader(data), int64(len(data)))
}

// ReadMLParquet is the roundtrip reader for WriteMLParquet (tests/A6).
func ReadMLParquet(r io.ReaderAt, size int64) ([]compute.MLExample, error) {
	f, err := parquet.OpenFile(r, size)
	if err != nil {
		return nil, err
	}
	gr := parquet.NewGenericReader[mlRow](f)
	defer gr.Close()
	out := []compute.MLExample{}
	buf := make([]mlRow, 64)
	for {
		n, rerr := gr.Read(buf)
		for i := 0; i < n; i++ {
			row := buf[i]
			ex := compute.MLExample{
				SeriesID:     row.SeriesID,
				DecisionTime: msToTime(row.DecisionTimeMs),
				FeatureStart: msToTime(row.FeatureStartMs),
				FeatureBars:  int(row.FeatureBars),
				Split:        row.Split,
				Mode:         row.Mode,
				Features:     map[string]*string{},
			}
			if row.LabelTimeMs != nil {
				t := msToTime(*row.LabelTimeMs)
				ex.LabelTime = &t
			}
			if row.Label != nil {
				s, derr := DecodeDecimal128(*row.Label)
				if derr != nil {
					return nil, derr
				}
				ex.Label = &s
			}
			for name, enc := range map[string]*[16]byte{
				"open": row.FeatOpen, "high": row.FeatHigh, "low": row.FeatLow,
				"close": row.FeatClose, "volume": row.FeatVolume, "turnover": row.FeatTurnover,
			} {
				if enc == nil {
					ex.Features[name] = nil
					continue
				}
				s, derr := DecodeDecimal128(*enc)
				if derr != nil {
					return nil, derr
				}
				ex.Features[name] = &s
			}
			out = append(out, ex)
		}
		if rerr != nil {
			break
		}
	}
	return out, nil
}
