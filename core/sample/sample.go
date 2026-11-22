// Package sample turns runs into the numbers the statistics read: one series per metric and their medians.
package sample

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/versatile-sh/bench-engine/schema"
)

// Metric names one measured quantity of a run: how to read it from a Sample and from a history Row; lower is always better.
type Metric struct {
	Name    string
	Alias   string
	Unit    string
	Counter bool
	Pick    func(schema.Sample) float64
	Row     func(schema.Row) []float64
}

// Metrics are wall time, CPU time and peak memory, in the units of a history row.
var Metrics = []Metric{
	{Name: "wall_s", Alias: "wall", Unit: "s", Pick: func(s schema.Sample) float64 { return s.Wall.Seconds() }, Row: func(r schema.Row) []float64 { return r.WallS }},
	{Name: "cpu_s", Alias: "cpu", Unit: "s", Pick: func(s schema.Sample) float64 { return (s.User + s.Sys).Seconds() }, Row: func(r schema.Row) []float64 { return r.CPUSamplesS }},
	{Name: "maxrss_kib", Alias: "rss", Unit: "KiB", Pick: func(s schema.Sample) float64 { return float64(s.MaxRSSKiB) }, Row: func(r schema.Row) []float64 { return r.RSSKiB }},
}

// Counters are the hardware counters read through perf stat: instructions, cycles and branch misses.
var Counters = []Metric{counter("instructions"), counter("cycles"), counter("branch_misses")}

func counter(name string) Metric {
	return Metric{
		Name: name, Alias: name, Unit: name, Counter: true,
		Pick: func(s schema.Sample) float64 { return float64(s.Counters[name]) },
		Row:  func(r schema.Row) []float64 { return r.Counters[name] },
	}
}

// All lists every metric a row can carry.
func All() []Metric { return append(slices.Clone(Metrics), Counters...) }

// Select resolves a comma-separated list of metric names or aliases (wall, cpu, rss, instructions, cycles, branch-misses); empty means the time metrics.
func Select(list string) ([]Metric, error) {
	if strings.TrimSpace(list) == "" {
		return Metrics, nil
	}
	var out []Metric
	for _, name := range strings.Split(list, ",") {
		name = strings.ReplaceAll(strings.TrimSpace(name), "-", "_")
		i := slices.IndexFunc(All(), func(m Metric) bool { return m.Name == name || m.Alias == name })
		if i < 0 {
			return nil, fmt.Errorf("unknown metric %q, want one of wall, cpu, rss, instructions, cycles, branch-misses", name)
		}
		if m := All()[i]; !slices.ContainsFunc(out, func(o Metric) bool { return o.Name == m.Name }) {
			out = append(out, m)
		}
	}
	return out, nil
}

// CounterNames lists the names of the counter metrics among ms.
func CounterNames(ms []Metric) []string {
	var out []string
	for _, m := range ms {
		if m.Counter {
			out = append(out, m.Name)
		}
	}
	return out
}

// Values reads one metric from every sample.
func Values(samples []schema.Sample, m Metric) []float64 {
	out := make([]float64, len(samples))
	for i, s := range samples {
		out[i] = m.Pick(s)
	}
	return out
}

// Summary is the median and the minimum of the wall time and the median CPU and memory of several samples.
type Summary struct {
	Runs       int
	WallMedian time.Duration
	WallMin    time.Duration
	CPUMedian  time.Duration
	RSSMedian  int64
}

// Summarize reduces samples to their medians and minimum; it returns the zero Summary for no samples.
func Summarize(samples []schema.Sample) Summary {
	if len(samples) == 0 {
		return Summary{}
	}
	wall := make([]time.Duration, len(samples))
	cpu := make([]time.Duration, len(samples))
	rss := make([]int64, len(samples))
	for i, s := range samples {
		wall[i], cpu[i], rss[i] = s.Wall, s.User+s.Sys, s.MaxRSSKiB
	}
	slices.Sort(wall)
	slices.Sort(cpu)
	slices.Sort(rss)
	return Summary{Runs: len(samples), WallMedian: median(wall), WallMin: wall[0], CPUMedian: median(cpu), RSSMedian: median(rss)}
}

func median[T int64 | time.Duration](sorted []T) T {
	n := len(sorted)
	if n%2 == 1 {
		return sorted[n/2]
	}
	return (sorted[n/2-1] + sorted[n/2]) / 2
}
