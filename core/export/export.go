// Package export renders history rows for other tools: hyperfine's JSON (schema version 2), github-action-benchmark's
// customSmallerIsBetter and a Markdown table for a GitHub step summary. It takes rows from any source.
package export

import (
	"encoding/json"
	"fmt"
	"math"
	"slices"
	"strings"

	"github.com/versatile-sh/bench-engine/core/gate"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

type quantity struct {
	Value float64 `json:"value"`
	Unit  string  `json:"unit,omitempty"`
}

type summary struct {
	Unit   string   `json:"unit,omitempty"`
	Count  int      `json:"count"`
	Mean   float64  `json:"mean"`
	Stddev *float64 `json:"stddev"`
	Median float64  `json:"median"`
	Min    float64  `json:"min"`
	Max    float64  `json:"max"`
}

type hyperfineResult struct {
	Command      string                `json:"command"`
	Measurements []map[string]quantity `json:"measurements"`
	Summary      map[string]summary    `json:"summary"`
}

var hyperfineNames = map[string]struct {
	name string
	unit string
	to   float64
}{
	"wall_s":        {"time_wall_clock", "second", 1},
	"cpu_s":         {"time_cpu", "second", 1},
	"maxrss_kib":    {"memory_peak_resident", "byte", 1024},
	"instructions":  {"instructions", "", 1},
	"cycles":        {"cpu_cycles", "", 1},
	"branch_misses": {"branch_misses", "", 1},
}

// Hyperfine renders rows as the JSON of hyperfine 2.0 (--export-json, schema_version 2): one result per row, one measurement per sample.
// The history keeps CPU as one total and keeps no exit codes, so time_user, time_system and exit_code are left out rather than invented.
func Hyperfine(rows []schema.Row, generator string) ([]byte, error) {
	results := make([]hyperfineResult, 0, len(rows))
	for _, r := range rows {
		res := hyperfineResult{Command: r.Tool + " / " + r.Target + " / " + r.Mode, Summary: map[string]summary{}}
		res.Measurements = make([]map[string]quantity, len(r.WallS))
		for i := range res.Measurements {
			res.Measurements[i] = map[string]quantity{}
		}
		for _, m := range sample.All() {
			h := hyperfineNames[m.Name]
			xs := m.Row(r)
			if len(xs) != len(r.WallS) {
				continue
			}
			scaled := make([]float64, len(xs))
			for i, x := range xs {
				scaled[i] = x * h.to
				res.Measurements[i][h.name] = quantity{scaled[i], h.unit}
			}
			res.Summary[h.name] = summarize(scaled, h.unit)
		}
		results = append(results, res)
	}
	return json.MarshalIndent(map[string]any{
		"schema_version": 2,
		"metadata":       map[string]string{"generator": generator},
		"primary_metric": "time_wall_clock",
		"results":        results,
	}, "", "  ")
}

func summarize(xs []float64, unit string) summary {
	s := summary{Unit: unit, Count: len(xs), Mean: stats.Mean(xs), Median: stats.Median(xs), Min: stats.Min(xs), Max: slices.Max(xs)}
	if sd := stats.Stdev(xs); !math.IsNaN(sd) {
		s.Stddev = &sd
	}
	return s
}

type benchmark struct {
	Name  string  `json:"name"`
	Unit  string  `json:"unit"`
	Value float64 `json:"value"`
	Range string  `json:"range,omitempty"`
	Extra string  `json:"extra,omitempty"`
}

// GithubBenchmark renders rows as the customSmallerIsBetter input of github-action-benchmark: one entry per row and metric,
// the median as the value and the sample standard deviation as the range.
func GithubBenchmark(rows []schema.Row) ([]byte, error) {
	out := []benchmark{}
	for _, r := range rows {
		for _, m := range sample.All() {
			xs := m.Row(r)
			if len(xs) == 0 {
				continue
			}
			b := benchmark{Name: strings.Join([]string{r.Tool, r.Target, r.Mode, m.Name}, " / "), Unit: m.Unit, Value: stats.Median(xs), Extra: fmt.Sprintf("runs: %d, commit: %s, session: %s", len(xs), r.Commit, r.Session)}
			if sd := stats.Stdev(xs); !math.IsNaN(sd) {
				b.Range = fmt.Sprintf("± %.4g", sd)
			}
			out = append(out, b)
		}
	}
	return json.MarshalIndent(out, "", "  ")
}

// Results renders the evidence of one run as a Markdown table, one row per metric.
func Results(rs []verdict.Result) string {
	var sb strings.Builder
	sb.WriteString("| metric | A median | B median | B/A | 95% CI | Holm p | verdict |\n|---|---:|---:|---:|---|---:|---|\n")
	for _, r := range rs {
		fmt.Fprintf(&sb, "| %s | %.4g | %.4g | %.3f | [%.3f, %.3f] | %s | %s |\n", r.Name, r.MedianA, r.MedianB, r.Ratio, r.Lo, r.Hi, pText(r.PAdj), r.Class)
	}
	return sb.String()
}

// Gate renders a gate report as Markdown for a GitHub step summary: the decision, a table per key and the policy checks.
func Gate(rep gate.Report) string {
	var sb strings.Builder
	decision := "PASS: no regression is proven"
	if rep.Fail {
		decision = "FAIL: a regression is proven"
	}
	fmt.Fprintf(&sb, "**bench gate: %s** (baseline `%s`, current `%s`)\n", decision, rep.Baseline, rep.Current)
	for _, e := range rep.Entries {
		fmt.Fprintf(&sb, "\n`%s`\n\n", e.Key)
		if len(e.Results) > 0 {
			sb.WriteString(Results(e.Results))
		}
		if len(e.Checks) > 0 {
			sb.WriteString("\n| metric | policy | verdict | detail |\n|---|---|---|---|\n")
			for _, c := range e.Checks {
				fmt.Fprintf(&sb, "| %s | `%s` | %s | %s |\n", c.Name, c.Policy, c.Class, c.Detail)
			}
		}
	}
	for _, k := range rep.Missing {
		fmt.Fprintf(&sb, "\nnot compared, no baseline row: `%s`\n", k)
	}
	return sb.String()
}

func pText(p float64) string {
	switch {
	case math.IsNaN(p):
		return "n/a"
	case p < 0.001:
		return "< 0.001"
	}
	return fmt.Sprintf("%.3f", p)
}
