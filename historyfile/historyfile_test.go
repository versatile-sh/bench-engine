package historyfile_test

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/schema"
)

func row(tool string) schema.Row {
	return schema.Row{Date: "2026-11-22", RunID: "r", Session: "s", Tool: tool, Target: "t", Mode: "warm", Runs: 1, WallS: []float64{1}, Source: "bench run"}
}

func TestAppendKeepsExistingBytesAndAddsOneLinePerRow(t *testing.T) {
	path := filepath.Join(t.TempDir(), "deep", "history.jsonl")
	s := historyfile.Store{Path: path}
	if err := s.Append(row("a"), row("b")); err != nil {
		t.Fatal(err)
	}
	before, _ := os.ReadFile(path)
	if err := s.Append(row("c")); err != nil {
		t.Fatal(err)
	}
	after, _ := os.ReadFile(path)
	if !bytes.HasPrefix(after, before) || bytes.Count(after, []byte("\n")) != 3 {
		t.Fatalf("%q", after)
	}
	rows, err := s.Read()
	if err != nil || len(rows) != 3 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
}

func TestAnInvalidRowWritesNothingAndAMissingFileIsAnError(t *testing.T) {
	path := filepath.Join(t.TempDir(), "h.jsonl")
	s := historyfile.Store{Path: path}
	if err := s.Append(row("a"), schema.Row{}); err == nil {
		t.Fatal("invalid row accepted")
	}
	if _, err := os.Stat(path); err == nil {
		t.Fatal("a file was created")
	}
	if _, err := s.Read(); err == nil {
		t.Fatal("a missing file read as empty")
	}
}
