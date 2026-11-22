package service

import (
	"math"
	"slices"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/schema"
)

// Meta identifies one invocation in every row it writes.
type Meta struct {
	Date    string
	RunID   string
	Session string
	Commit  string
	Target  string
	Source  string
	Seed    uint64
	Env     schema.Env
	Note    string
}

const resamples = 10000

// Row summarises samples of one tool in one mode into a history row, keeping the raw series for the gate.
func Row(m Meta, tool, version, mode, cpus string, samples []schema.Sample) schema.Row {
	series := func(i int) []float64 { return sample.Values(samples, sample.Metrics[i]) }
	wall, cpu, rss := series(0), series(1), series(2)
	lo, hi := stats.BootstrapMedianCI(wall, resamples, m.Seed, 0.95)
	round := func(xs []float64) []float64 {
		out := make([]float64, len(xs))
		for i, v := range xs {
			out[i] = history.Round4(v)
		}
		return out
	}
	row := schema.Row{
		Date: m.Date, RunID: m.RunID, Session: m.Session, Commit: m.Commit, Tool: tool, ToolVersion: version,
		Target: m.Target, Mode: mode, CPUs: cpus, Runs: len(samples),
		MedianS: history.Round4(stats.Median(wall)), MinS: history.Round4(stats.Min(wall)),
		CI95: [2]float64{history.Round4(lo), history.Round4(hi)},
		CPUS: history.Round4(stats.Median(cpu)), RSSMB: history.Round4(stats.Median(rss) / 1024),
		WallS: round(wall), CPUSamplesS: round(cpu), RSSKiB: rss,
		Env: m.Env, Source: m.Source, Note: m.Note,
	}
	for _, c := range sample.Counters {
		if counted(samples, c.Name) {
			if row.Counters == nil {
				row.Counters = map[string][]float64{}
			}
			row.Counters[c.Name] = sample.Values(samples, c)
		}
	}
	return row
}

func counted(samples []schema.Sample, name string) bool {
	return len(samples) > 0 && !slices.ContainsFunc(samples, func(s schema.Sample) bool { _, ok := s.Counters[name]; return !ok })
}

// SuiteRows turns suite results into history rows: a warm row per command and CPU set, plus a cold row when cold runs exist.
func SuiteRows(m Meta, results []Result) []schema.Row {
	var rows []schema.Row
	for _, r := range results {
		env := m.Env
		env.MemAvailBefore, env.MemAvailAfter = r.MemBefore, r.MemAfter
		mm := m
		mm.Env = env
		rows = append(rows, Row(mm, r.Command.Name, r.Command.Version, "warm", r.CPUs, r.Warm))
		if len(r.Cold) > 0 {
			rows = append(rows, Row(mm, r.Command.Name, r.Command.Version, "cold", r.CPUs, r.Cold))
		}
	}
	return rows
}

// CompareRows returns the A row and the B row, the latter carrying the ratio B/A and its interval against A.
func CompareRows(m Meta, names [2]string, cpus string, cmp Comparison) []schema.Row {
	a := Row(m, names[0], "", "warm", cpus, cmp.Valid[0])
	b := Row(m, names[1], "", "warm", cpus, cmp.Valid[1])
	lo, hi := stats.BootstrapRatioCI(a.WallS, b.WallS, resamples, m.Seed, 0.95)
	b.BaselineTool = names[0]
	if a.MedianS > 0 && !math.IsNaN(lo) {
		b.Ratio = history.Round4(b.MedianS / a.MedianS)
		b.RatioCI95 = &[2]float64{history.Round4(lo), history.Round4(hi)}
	}
	return []schema.Row{a, b}
}
