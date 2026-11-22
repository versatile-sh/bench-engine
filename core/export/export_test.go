package export_test

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/export"
	"github.com/versatile-sh/bench-engine/core/gate"
	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

func row() schema.Row {
	return schema.Row{
		Tool: "tool", Target: "t", Mode: "warm", Commit: "abc1234", Session: "s1", Runs: 3,
		WallS: []float64{1, 2, 3}, CPUSamplesS: []float64{0.5, 0.5, 0.5}, RSSKiB: []float64{100, 100, 100},
		Counters: map[string][]float64{"instructions": {10, 20, 30}},
	}
}

func keys(m map[string]any) map[string]bool {
	out := map[string]bool{}
	for k := range m {
		out[k] = true
	}
	return out
}

func TestHyperfineExportHasTheKeysOfARealHyperfine2Export(t *testing.T) {
	raw, err := os.ReadFile("testdata/hyperfine-2.0.0.json")
	if err != nil {
		t.Fatal(err)
	}
	var real, ours map[string]any
	if err := json.Unmarshal(raw, &real); err != nil {
		t.Fatal(err)
	}
	got, err := export.Hyperfine([]schema.Row{row()}, "bench-engine test")
	if err != nil || json.Unmarshal(got, &ours) != nil {
		t.Fatalf("%v\n%s", err, got)
	}
	for _, k := range []string{"schema_version", "metadata", "primary_metric", "results"} {
		if !keys(real)[k] || !keys(ours)[k] {
			t.Errorf("top-level key %q: real %v ours %v", k, keys(real)[k], keys(ours)[k])
		}
	}
	rr, or := real["results"].([]any)[0].(map[string]any), ours["results"].([]any)[0].(map[string]any)
	for _, k := range []string{"command", "measurements", "summary"} {
		if _, ok := rr[k]; !ok || or[k] == nil {
			t.Errorf("result key %q missing", k)
		}
	}
	rm, om := rr["measurements"].([]any)[0].(map[string]any), or["measurements"].([]any)[0].(map[string]any)
	for k := range om {
		if _, ok := rm[k]; !ok {
			t.Errorf("measurement key %q is not a hyperfine key", k)
		}
	}
	realSummary, ourSummary := rr["summary"].(map[string]any), or["summary"].(map[string]any)
	for k, v := range ourSummary {
		want, ok := realSummary[k].(map[string]any)
		if !ok {
			t.Errorf("summary metric %q is not a hyperfine metric", k)
			continue
		}
		for field := range v.(map[string]any) {
			if _, ok := want[field]; !ok {
				t.Errorf("summary %s field %q is not a hyperfine field", k, field)
			}
		}
	}
}

func TestHyperfineExportValues(t *testing.T) {
	got, _ := export.Hyperfine([]schema.Row{row()}, "g")
	var doc struct {
		Results []struct {
			Command      string
			Measurements []map[string]struct{ Value float64 }
			Summary      map[string]struct {
				Count  int
				Mean   float64
				Stddev *float64
				Median float64
			}
		}
	}
	if err := json.Unmarshal(got, &doc); err != nil {
		t.Fatal(err)
	}
	r := doc.Results[0]
	w := r.Summary["time_wall_clock"]
	if r.Command != "tool / t / warm" || len(r.Measurements) != 3 || w.Count != 3 || w.Mean != 2 || w.Median != 2 || math.Abs(*w.Stddev-1) > 1e-12 {
		t.Fatalf("%+v", r)
	}
	if r.Measurements[1]["memory_peak_resident"].Value != 102400 || r.Summary["instructions"].Mean != 20 {
		t.Fatalf("%+v", r)
	}
	if _, ok := r.Measurements[0]["exit_code"]; ok {
		t.Fatal("exit codes are not in the history and must not be invented")
	}
	one := row()
	one.Runs, one.WallS, one.CPUSamplesS, one.RSSKiB, one.Counters = 1, []float64{1}, []float64{1}, []float64{1}, nil
	raw, _ := export.Hyperfine([]schema.Row{one}, "g")
	if !strings.Contains(string(raw), `"stddev": null`) {
		t.Fatalf("a single run has no stddev: %s", raw)
	}
}

func TestGithubBenchmarkIsCustomSmallerIsBetter(t *testing.T) {
	raw, err := export.GithubBenchmark([]schema.Row{row()})
	var got []struct {
		Name, Unit, Range, Extra string
		Value                    float64
	}
	if err != nil || json.Unmarshal(raw, &got) != nil || len(got) != 4 {
		t.Fatalf("%v\n%s", err, raw)
	}
	if got[0].Name != "tool / t / warm / wall_s" || got[0].Unit != "s" || got[0].Value != 2 || got[0].Range != "± 1" || !strings.Contains(got[0].Extra, "commit: abc1234") {
		t.Fatalf("%+v", got[0])
	}
	if got[3].Name != "tool / t / warm / instructions" || got[3].Value != 20 {
		t.Fatalf("%+v", got[3])
	}
	if empty, _ := export.GithubBenchmark(nil); string(empty) != "[]" {
		t.Fatalf("no rows must be an empty array: %s", empty)
	}
}

func TestMarkdownTablesCarryTheVerdicts(t *testing.T) {
	rs := []verdict.Result{{Name: "wall_s", MedianA: 1, MedianB: 2, Ratio: 2, Lo: 1.8, Hi: 2.2, PAdj: 0.0001, Class: verdict.Regression}, {Name: "cpu_s", Class: verdict.Insufficient, PAdj: math.NaN()}}
	md := export.Results(rs)
	for _, want := range []string{"| metric |", "| wall_s | 1 | 2 | 2.000 | [1.800, 2.200] | < 0.001 | regression |", "| n/a | insufficient samples |"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in\n%s", want, md)
		}
	}
	g := export.Gate(gate.Report{Baseline: "a", Current: "b", Fail: true, Missing: []string{"k"}, Entries: []gate.Entry{{Key: "t|x|warm|", Results: rs[:1], Checks: []policy.Outcome{{Name: "m", Policy: "static:1", Class: verdict.Ignored, Detail: "d"}}}}})
	for _, want := range []string{"FAIL: a regression is proven", "`t|x|warm|`", "| m | `static:1` | ignored | d |", "not compared, no baseline row: `k`"} {
		if !strings.Contains(g, want) {
			t.Errorf("missing %q in\n%s", want, g)
		}
	}
}
