package history_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/schema"
)

func row(tool, session, commit string) schema.Row {
	return schema.Row{Date: "2026-11-22", RunID: "r1", Session: session, Commit: commit, Tool: tool, Target: "t", Mode: "warm", Runs: 2, MedianS: 1, WallS: []float64{1, 1}, Source: "bench run"}
}

func TestEncodeThenDecodeRoundTripsOneLinePerRow(t *testing.T) {
	raw, err := history.Encode(row("a", "s1", "abc"), row("b", "s1", "abc"))
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(raw, []byte("\n")) != 2 {
		t.Fatalf("lines: %q", raw)
	}
	rows, err := history.Decode(bytes.NewReader(append(raw, '\n')))
	if err != nil || len(rows) != 2 || rows[1].Tool != "b" {
		t.Fatalf("rows=%v err=%v", rows, err)
	}
}

func TestValidateRejectsEveryBrokenRow(t *testing.T) {
	broken := map[string]func(*schema.Row){
		"date":     func(r *schema.Row) { r.Date = "22/11" },
		"run_id":   func(r *schema.Row) { r.RunID = "" },
		"session":  func(r *schema.Row) { r.Session = "" },
		"tool":     func(r *schema.Row) { r.Tool = "" },
		"mode":     func(r *schema.Row) { r.Mode = "hot" },
		"source":   func(r *schema.Row) { r.Source = "hand" },
		"samples":  func(r *schema.Row) { r.WallS = []float64{1} },
		"interval": func(r *schema.Row) { r.CI95 = [2]float64{2, 1} },
		"ratio":    func(r *schema.Row) { r.Ratio = 2 },
	}
	for name, mutate := range broken {
		r := row("a", "s", "c")
		mutate(&r)
		if _, err := history.Encode(r); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := history.Encode(row("a", "s", "c"), schema.Row{}); err == nil {
		t.Error("a bad second row was accepted")
	}
}

func TestDecodeNamesTheBadLine(t *testing.T) {
	_, err := history.Decode(strings.NewReader("{}\n\nnot json\n"))
	if err == nil || !strings.Contains(err.Error(), "line 3") {
		t.Fatalf("err = %v", err)
	}
}

func TestLatestSelectsBySessionOrCommitPrefixKeepingTheLastPerKey(t *testing.T) {
	first, second := row("a", "s1", "abcdef1234"), row("a", "s1", "abcdef1234")
	second.MedianS = 9
	rows := []schema.Row{first, row("b", "s2", "ffffffff"), second}
	if got := history.Latest(rows, "s1"); len(got) != 1 || got[0].MedianS != 9 {
		t.Fatalf("by session: %v", got)
	}
	if got := history.Latest(rows, "abcdef1"); len(got) != 1 {
		t.Fatalf("by commit prefix: %v", got)
	}
	if got := history.Latest(rows, "abc"); len(got) != 0 {
		t.Fatalf("a short prefix matched: %v", got)
	}
	if history.Round4(1.23456789) != 1.2346 {
		t.Fatal("Round4")
	}
}

func TestBeforeReturnsTheEarlierRowsOfTheKeyOnly(t *testing.T) {
	r := func(session, tool string) schema.Row {
		return schema.Row{Session: session, Tool: tool, Target: "t", Mode: "warm"}
	}
	rows := []schema.Row{r("a", "x"), r("b", "y"), r("c", "x"), r("d", "x"), r("e", "x")}
	got := history.Before(rows, history.Key(r("", "x")), "d")
	if len(got) != 2 || got[0].Session != "a" || got[1].Session != "c" {
		t.Fatalf("%+v", got)
	}
	if got := history.Before(rows, history.Key(r("", "x")), "zzz"); len(got) != 0 {
		t.Fatalf("no current rows means no history: %+v", got)
	}
}
