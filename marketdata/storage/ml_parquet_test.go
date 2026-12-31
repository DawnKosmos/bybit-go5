package storage

import (
	"bytes"
	"testing"

	"github.com/DawnKosmos/bybit-go5/marketdata/compute"
)

// WHY the ML writer shares parquet-go's first-Write schema inference:
// an empty projection must still write a valid typed Parquet object
// even though the infocard no longer offers ml-parquet (A6 export/curate
// callers can still receive an empty example set).
func TestWriteMLParquetEmptyCreatesValidArtifact(t *testing.T) {
	var buf bytes.Buffer
	if err := WriteMLParquet(&buf, nil); err != nil {
		t.Fatalf("empty ML parquet: %v", err)
	}
	if buf.Len() < 4 || string(buf.Bytes()[buf.Len()-4:]) != "PAR1" {
		t.Fatalf("empty ML artifact is not parquet (%d bytes)", buf.Len())
	}
	got, err := ReadMLParquetBytes(buf.Bytes())
	if err != nil {
		t.Fatalf("read empty ML parquet: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("empty ML artifact decoded %d rows", len(got))
	}
}

var _ = compute.MLExample{}
