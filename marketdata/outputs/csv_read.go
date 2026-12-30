package outputs

// WHY CSV reader lives in outputs next to the writer: the new-csv profile
// format is owned here; storage only provides verified bytes, app only
// interprets canonical rows. A malformed CSV must fail visibly instead of
// being treated as an empty stock.

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
)

// ParseNewCSV reads a new-csv artifact written by WriteNewCSV: UTF-8,
// LF, comma, header row with exact field order. WHY strict header/row
// width: a truncated or extra-column file is not a valid target result.
func ParseNewCSV(data []byte) ([]string, [][]string, error) {
	if len(data) == 0 {
		return nil, nil, fmt.Errorf("new-csv artifact is empty")
	}
	reader := csv.NewReader(bytes.NewReader(data))
	reader.FieldsPerRecord = -1 // checked manually so the error names the row
	reader.LazyQuotes = false
	header, err := reader.Read()
	if err != nil {
		return nil, nil, fmt.Errorf("new-csv header: %w", err)
	}
	if len(header) == 0 {
		return nil, nil, fmt.Errorf("new-csv header is empty")
	}
	var rows [][]string
	for line := 2; ; line++ {
		rec, rerr := reader.Read()
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, nil, fmt.Errorf("new-csv row %d: %w", line, rerr)
		}
		if strings.TrimSpace(strings.Join(rec, "")) == "" {
			continue // trailing blank line is tolerable
		}
		if len(rec) != len(header) {
			return nil, nil, fmt.Errorf("new-csv row %d has %d columns, header has %d", line, len(rec), len(header))
		}
		rows = append(rows, rec)
	}
	return header, rows, nil
}
