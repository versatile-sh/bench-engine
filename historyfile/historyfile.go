// Package historyfile stores the benchmark history as an append-only JSON lines file.
package historyfile

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/schema"
)

// Store implements port.History on the file at Path.
type Store struct {
	Path string
}

// Append validates rows and appends them in one write; it never reads or rewrites what is there and writes nothing when a row is invalid.
func (s Store) Append(rows ...schema.Row) error {
	raw, err := history.Encode(rows...)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.Path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(s.Path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.Write(raw); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// Read returns every row; a file that does not exist is an error, since a gate on no history must not pass.
func (s Store) Read() ([]schema.Row, error) {
	f, err := os.Open(s.Path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	rows, err := history.Decode(f)
	if err == nil && len(rows) == 0 {
		return nil, errors.New(s.Path + " holds no rows")
	}
	return rows, err
}
