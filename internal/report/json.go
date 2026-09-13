package report

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
)

// WriteJSON serializes the report as indented JSON to w.
func (r *Report) WriteJSON(w io.Writer) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	if err := enc.Encode(r); err != nil {
		return fmt.Errorf("encode report as JSON: %w", err)
	}
	return nil
}

// WriteJSONFile writes the report to the given file path, creating
// or truncating the file. The file is written with mode 0600.
func (r *Report) WriteJSONFile(path string) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return fmt.Errorf("create %s: %w", path, err)
	}
	defer f.Close()

	if err := r.WriteJSON(f); err != nil {
		return err
	}
	return f.Sync()
}
