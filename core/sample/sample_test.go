package sample_test

import (
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/schema"
)

func TestSummarizeTakesMediansAndTheMinimum(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	got := sample.Summarize([]schema.Sample{
		{Wall: ms(30), User: ms(10), MaxRSSKiB: 300},
		{Wall: ms(10), User: ms(30), MaxRSSKiB: 100},
		{Wall: ms(20), User: ms(20), MaxRSSKiB: 200},
		{Wall: ms(40), User: ms(40), MaxRSSKiB: 400},
	})
	want := sample.Summary{Runs: 4, WallMedian: ms(25), WallMin: ms(10), CPUMedian: ms(25), RSSMedian: 250}
	if got != want {
		t.Fatalf("Summarize = %+v, want %+v", got, want)
	}
	if (sample.Summarize(nil) != sample.Summary{}) {
		t.Fatal("Summarize(nil) is not the zero summary")
	}
}

func TestValuesReadsEveryMetric(t *testing.T) {
	s := []schema.Sample{{Wall: time.Second, User: time.Second, Sys: time.Second, MaxRSSKiB: 7}}
	want := []float64{1, 2, 7}
	for i, m := range sample.Metrics {
		if got := sample.Values(s, m)[0]; got != want[i] {
			t.Errorf("%s = %v, want %v", m.Name, got, want[i])
		}
	}
}

func TestSelectResolvesAliasesAndRejectsUnknownNames(t *testing.T) {
	got, err := sample.Select("wall, branch-misses,instructions,wall")
	if err != nil || len(got) != 3 || got[0].Name != "wall_s" || got[1].Name != "branch_misses" || got[2].Name != "instructions" {
		t.Fatalf("Select = %v, %v", got, err)
	}
	if def, _ := sample.Select(""); len(def) != 3 || def[2].Name != "maxrss_kib" {
		t.Fatalf("default = %v", def)
	}
	if _, err := sample.Select("joules"); err == nil {
		t.Fatal("unknown metric accepted")
	}
	if names := sample.CounterNames(got); len(names) != 2 || names[0] != "branch_misses" {
		t.Fatalf("CounterNames = %v", names)
	}
}

func TestCounterMetricsReadSamplesAndRows(t *testing.T) {
	m, _ := sample.Select("cycles")
	if v := sample.Values([]schema.Sample{{Counters: map[string]int64{"cycles": 5}}}, m[0]); v[0] != 5 {
		t.Fatalf("Values = %v", v)
	}
	if r := m[0].Row(schema.Row{Counters: map[string][]float64{"cycles": {5, 6}}}); len(r) != 2 {
		t.Fatalf("Row = %v", r)
	}
}
