package export

import (
	"context"
	"encoding/csv"
	"fmt"
	"os"
	"sort"

	foxhound "github.com/sadewadee/foxhound"
)

// CSVWriter exports items to a CSV file.
// It implements the foxhound.Writer interface.
//
// If headers are provided at construction they are used as the column order.
// If no headers are provided, they are inferred (sorted alphabetically) from
// the first item written. Write rejects later items that introduce new fields.
// Missing field values are written as empty strings.
type CSVWriter struct {
	file     *os.File
	writer   *csv.Writer
	headers  []string
	inferred map[string]struct{} // nil when the caller selected columns
	written  bool                // true once the header row has been written
}

// NewCSV opens path for writing and returns a CSVWriter.
// Without headers, the first item's keys determine the complete column set.
// Provide explicit headers to select columns and their order, including any
// optional fields that may be absent from the first item.
func NewCSV(path string, headers ...string) (*CSVWriter, error) {
	f, err := os.Create(path)
	if err != nil {
		return nil, fmt.Errorf("export: opening CSV output file %q: %w", path, err)
	}
	w := &CSVWriter{
		file:    f,
		writer:  csv.NewWriter(f),
		headers: headers,
	}
	return w, nil
}

// Write serialises item.Fields as a CSV row. On the first Write the header
// row is emitted. If headers were not provided at construction they are
// inferred from this item's field keys (sorted alphabetically).
// If a later item has fields outside those inferred headers, Write returns
// an error naming the fields without writing a partial row.
func (w *CSVWriter) Write(_ context.Context, item *foxhound.Item) error {
	if !w.written {
		if len(w.headers) == 0 {
			w.headers = item.Keys()
			w.inferred = make(map[string]struct{}, len(w.headers))
			for _, key := range w.headers {
				w.inferred[key] = struct{}{}
			}
		}
		if err := w.writer.Write(w.headers); err != nil {
			return fmt.Errorf("export: writing CSV header row: %w", err)
		}
		w.written = true
	} else if w.inferred != nil {
		var extra []string
		for key := range item.Fields {
			if _, ok := w.inferred[key]; !ok {
				extra = append(extra, key)
			}
		}
		if len(extra) > 0 {
			sort.Strings(extra)
			return fmt.Errorf("export: CSV fields %q missing from inferred headers (pass explicit headers to NewCSV)", extra)
		}
	}

	row := make([]string, len(w.headers))
	for i, h := range w.headers {
		val, ok := item.Get(h)
		if !ok || val == nil {
			row[i] = ""
		} else {
			row[i] = fmt.Sprintf("%v", val)
		}
	}
	if err := w.writer.Write(row); err != nil {
		return fmt.Errorf("export: writing CSV data row: %w", err)
	}
	return nil
}

// Flush ensures all buffered CSV data is written to the file.
func (w *CSVWriter) Flush(_ context.Context) error {
	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		return fmt.Errorf("export: flushing CSV writer: %w", err)
	}
	return w.file.Sync()
}

// Close flushes and closes the underlying file.
func (w *CSVWriter) Close() error {
	w.writer.Flush()
	if err := w.writer.Error(); err != nil {
		_ = w.file.Close()
		return fmt.Errorf("export: flushing CSV on close: %w", err)
	}
	return w.file.Close()
}
