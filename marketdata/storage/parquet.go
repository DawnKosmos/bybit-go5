package storage

import (
	"bytes"
	"fmt"
	"io"
	"math/big"
	"strings"
	"time"

	"github.com/parquet-go/parquet-go"

	"github.com/DawnKosmos/bybit-go5/marketdata/domain"
)

// WHY DECIMAL(38,18): Parquet DECIMAL with checked precision/scale per
// schema (02-daten.md). A value needing more fractional digits or more
// precision than the schema carries is an ERROR (mapping locked, raw
// value preserved upstream) — never a rounded write.
const (
	DecimalPrecision = 38
	DecimalScale     = 18
)

// EncodeDecimal128 converts a canonical decimal string to the 16-byte
// two's-complement big-endian representation of DECIMAL(38,18).
func EncodeDecimal128(canonical string) ([16]byte, error) {
	var out [16]byte
	neg := strings.HasPrefix(canonical, "-")
	s := strings.TrimPrefix(canonical, "-")
	intPart, fracPart := s, ""
	if i := strings.IndexByte(s, '.'); i >= 0 {
		intPart, fracPart = s[:i], s[i+1:]
	}
	if len(fracPart) > DecimalScale {
		return out, fmt.Errorf("decimal %q needs scale > %d: mapping locked", canonical, DecimalScale)
	}
	digits := intPart + fracPart + strings.Repeat("0", DecimalScale-len(fracPart))
	digits = strings.TrimLeft(digits, "0")
	if digits == "" {
		return out, nil
	}
	if len(digits) > DecimalPrecision {
		return out, fmt.Errorf("decimal %q exceeds precision %d: mapping locked", canonical, DecimalPrecision)
	}
	unscaled := new(big.Int)
	if _, ok := unscaled.SetString(digits, 10); !ok {
		return out, fmt.Errorf("decimal %q not numeric", canonical)
	}
	if neg {
		unscaled.Neg(unscaled)
	}
	// Two's complement 128-bit big-endian.
	b := unscaled.Bytes()
	if neg {
		// big.Int.Bytes() is magnitude; compute 2^128 - magnitude.
		mod := new(big.Int).Lsh(big.NewInt(1), 128)
		tc := new(big.Int).Sub(mod, new(big.Int).Abs(unscaled))
		b = tc.Bytes()
	}
	if len(b) > 16 {
		return out, fmt.Errorf("decimal %q overflows DECIMAL128", canonical)
	}
	copy(out[16-len(b):], b)
	if neg {
		for i := 0; i < 16-len(b); i++ {
			out[i] = 0xFF
		}
	}
	return out, nil
}

// DecodeDecimal128 renders DECIMAL(38,18) bytes back to canonical form.
func DecodeDecimal128(b [16]byte) (string, error) {
	v := new(big.Int).SetBytes(b[:])
	if b[0]&0x80 != 0 {
		mod := new(big.Int).Lsh(big.NewInt(1), 128)
		v.Sub(v, mod)
	}
	neg := v.Sign() < 0
	digits := new(big.Int).Abs(v).String()
	for len(digits) <= DecimalScale {
		digits = "0" + digits
	}
	intPart := digits[:len(digits)-DecimalScale]
	fracPart := digits[len(digits)-DecimalScale:]
	s := intPart + "." + fracPart
	if neg {
		s = "-" + s
	}
	return domain.CanonicalDecimal(s)
}

type barRow struct {
	OpenTimeMs        int64     `parquet:"open_time_ms"`
	SeriesID          string    `parquet:"series_id"`
	Open              *[16]byte `parquet:"open,decimal(18:38),optional"`
	High              *[16]byte `parquet:"high,decimal(18:38),optional"`
	Low               *[16]byte `parquet:"low,decimal(18:38),optional"`
	Close             *[16]byte `parquet:"close,decimal(18:38),optional"`
	Volume            *[16]byte `parquet:"volume,decimal(18:38),optional"`
	Turnover          *[16]byte `parquet:"turnover,decimal(18:38),optional"`
	PresenceMask      int64     `parquet:"presence_mask"` // bit per field: 1=present, 2=null-value, 0=missing (open..turnover order)
	Final             bool      `parquet:"final"`
	InstrumentVersion int64     `parquet:"instrument_version"`
	RawRef            string    `parquet:"raw_ref"`
	RowPos            int64     `parquet:"row_pos"`
}

func presenceMask(p map[string]domain.Presence, fields []string) int64 {
	var mask int64
	for i, f := range fields {
		switch p[f] {
		case domain.Present:
			mask |= 1 << uint(2*i)
		case domain.Null:
			mask |= 2 << uint(2*i)
		}
	}
	return mask
}

var barFields = []string{"open", "high", "low", "close", "volume", "turnover"}

func encodeField(b domain.Bar, name string) (*[16]byte, error) {
	if b.Presence[name] != domain.Present {
		return nil, nil
	}
	v := map[string]string{
		"open": b.Open, "high": b.High, "low": b.Low,
		"close": b.Close, "volume": b.Volume, "turnover": b.Turnover,
	}[name]
	canon, err := domain.CanonicalDecimal(v)
	if err != nil {
		return nil, err
	}
	enc, err := EncodeDecimal128(canon)
	if err != nil {
		return nil, err
	}
	return &enc, nil
}

// WriteBarsParquet writes validated PT1M bars as one immutable Parquet
// object. The caller seals it through the CAS/journal path (A2).
func WriteBarsParquet(w io.Writer, bars []domain.Bar) error {
	// WHY explizites Schema: parquet-go leitet das Schema sonst erst beim
	// ersten Write ab; bei einer leeren Provider-Seite (0 Bars) stürzte
	// Close() über ein nil-ColumnWriters ab und riss die HTTP-Verbindung ab.
	// Mit deklariertem Schema entsteht immer ein gültiges, lesbares
	// Parquet-Objekt (Katalog/Ziel wird erzeugt oder aktualisiert).
	pw := parquet.NewWriter(w, parquet.SchemaOf(barRow{}), parquet.Compression(&parquet.Snappy))
	for _, b := range bars {
		if err := b.Validate(domain.IntervalPT1M); err != nil {
			return err
		}
		row := barRow{
			OpenTimeMs:        b.OpenTime.UnixMilli(),
			SeriesID:          b.SeriesID,
			PresenceMask:      presenceMask(b.Presence, barFields),
			Final:             b.Final,
			InstrumentVersion: b.InstrumentVersion,
			RawRef:            b.RawRef,
			RowPos:            b.RowPos,
		}
		var err error
		if row.Open, err = encodeField(b, "open"); err != nil {
			return err
		}
		if row.High, err = encodeField(b, "high"); err != nil {
			return err
		}
		if row.Low, err = encodeField(b, "low"); err != nil {
			return err
		}
		if row.Close, err = encodeField(b, "close"); err != nil {
			return err
		}
		if row.Volume, err = encodeField(b, "volume"); err != nil {
			return err
		}
		if row.Turnover, err = encodeField(b, "turnover"); err != nil {
			return err
		}
		if err := pw.Write(row); err != nil {
			return err
		}
	}
	return pw.Close()
}

// ReadBarsParquetBytes reads a complete verified bar Parquet artifact.
// WHY thin wrapper: callers holding CAS bytes need the same decoder as
// file-based roundtrip tests, without duplicating reader setup.
func ReadBarsParquetBytes(data []byte) ([]domain.Bar, error) {
	return ReadBarsParquet(bytes.NewReader(data), int64(len(data)))
}

// ReadBarsParquet reads bars written by WriteBarsParquet (roundtrip).
func ReadBarsParquet(r io.ReaderAt, size int64) ([]domain.Bar, error) {
	f, err := parquet.OpenFile(r, size)
	if err != nil {
		return nil, err
	}
	gr := parquet.NewGenericReader[barRow](f)
	defer gr.Close()
	rows := make([]barRow, 0, f.NumRows())
	buf := make([]barRow, 64)
	for {
		n, err := gr.Read(buf)
		rows = append(rows, buf[:n]...)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if n == 0 {
			break
		}
	}
	out := make([]domain.Bar, 0, len(rows))
	for _, row := range rows {
		b := domain.Bar{
			SeriesID:          row.SeriesID,
			Final:             row.Final,
			InstrumentVersion: row.InstrumentVersion,
			RawRef:            row.RawRef,
			RowPos:            row.RowPos,
			Presence:          map[string]domain.Presence{},
		}
		b.OpenTime = msToTime(row.OpenTimeMs)
		end, err := domain.AddInterval(b.OpenTime, domain.IntervalPT1M)
		if err != nil {
			return nil, err
		}
		b.EndExclusive = end
		vals := map[string]*[16]byte{
			"open": row.Open, "high": row.High, "low": row.Low,
			"close": row.Close, "volume": row.Volume, "turnover": row.Turnover,
		}
		for i, name := range barFields {
			code := (row.PresenceMask >> uint(2*i)) & 3
			switch code {
			case 1:
				b.Presence[name] = domain.Present
				s, err := DecodeDecimal128(*vals[name])
				if err != nil {
					return nil, err
				}
				setBarField(&b, name, s)
			case 2:
				b.Presence[name] = domain.Null
			default:
				b.Presence[name] = domain.Missing
			}
		}
		out = append(out, b)
	}
	return out, nil
}

func setBarField(b *domain.Bar, name, v string) {
	switch name {
	case "open":
		b.Open = v
	case "high":
		b.High = v
	case "low":
		b.Low = v
	case "close":
		b.Close = v
	case "volume":
		b.Volume = v
	case "turnover":
		b.Turnover = v
	}
}

func msToTime(ms int64) time.Time { return time.UnixMilli(ms).UTC() }
