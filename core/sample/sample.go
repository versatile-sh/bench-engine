// Package sample turns runs into the numbers the statistics read: one series per metric and their medians.
package sample

import (
	"slices"
	"time"

	"github.com/versatile-sh/bench-engine/schema"
)

// Metric names one measured quantity of a run and how to read it from a Sample; lower is always better.
type Metric struct {
	Name string
	Pick func(schema.Sample) float64
}

// Metrics are wall time, CPU time and peak memory, in the units of a history row.
var Metrics = []Metric{
	{"wall_s", func(s schema.Sample) float64 { return s.Wall.Seconds() }},
	{"cpu_s", func(s schema.Sample) float64 { return (s.User + s.Sys).Seconds() }},
	{"maxrss_kib", func(s schema.Sample) float64 { return float64(s.MaxRSSKiB) }},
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
