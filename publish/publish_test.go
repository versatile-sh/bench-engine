package publish_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/publish"
	"github.com/versatile-sh/bench-engine/schema"
)

var trial = schema.Trial{
	Name:    "lint",
	Control: schema.Observation{Name: "control", Duration: 1500 * time.Microsecond, Cleaned: "a"},
	Candidates: []schema.Observation{
		{Name: "fast", Duration: time.Millisecond, Cleaned: "a", Outcome: schema.Matched},
		{Name: "bad", Duration: 2 * time.Millisecond, Cleaned: "b", Err: "boom", Outcome: schema.Mismatched},
	},
	Order:   []string{"fast", "control", "bad"},
	Context: map[string]any{"pr": 7},
}

func TestHistoryWritesAValidRowPerBranch(t *testing.T) {
	store := historyfile.Store{Path: filepath.Join(t.TempDir(), "h.jsonl")}
	now := func() time.Time { return time.Date(2026, 11, 22, 10, 0, 0, 0, time.UTC) }
	h := publish.History{Store: store, Who: publish.Identity{RunID: "r1", Session: "s1", Commit: "abc1234"}, Now: now}
	if err := h.Publish(t.Context(), trial); err != nil {
		t.Fatal(err)
	}
	rows, err := store.Read()
	if err != nil || len(rows) != 3 {
		t.Fatalf("%v %d", err, len(rows))
	}
	c, bad := rows[0], rows[2]
	if c.Tool != "control" || c.Target != "lint" || c.Source != "bench experiment" || c.Runs != 1 || c.WallS[0] != 0.0015 || c.Outcome != "" || c.Date != "2026-11-22" || c.RunID != "r1" {
		t.Fatalf("%+v", c)
	}
	if bad.Tool != "bad" || bad.Outcome != "mismatched" || bad.BaselineTool != "control" || bad.Note != "boom" || bad.WallS[0] != 0.002 {
		t.Fatalf("%+v", bad)
	}
}

func TestSlogWritesOneJSONLinePerMismatchOnly(t *testing.T) {
	var buf bytes.Buffer
	if err := (publish.Slog{Log: slog.New(slog.NewJSONHandler(&buf, nil))}).Publish(t.Context(), trial); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("%q", buf.String())
	}
	var rec map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &rec); err != nil {
		t.Fatal(err)
	}
	if rec["experiment"] != "lint" || rec["candidate"] != "bad" || rec["control"] != "a" || rec["candidate_value"] != "b" || rec["candidate_error"] != "boom" || rec["candidate_ms"] != 2.0 || rec["control_ms"] != 1.5 {
		t.Fatalf("%v", rec)
	}
}
