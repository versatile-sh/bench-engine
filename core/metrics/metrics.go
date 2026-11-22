// Package metrics renders history rows in the Prometheus text exposition format, for the node exporter's textfile collector.
package metrics

import (
	"fmt"
	"strings"

	"github.com/versatile-sh/bench-engine/schema"
)

type gauge struct {
	name, help string
	value      func(schema.Row) float64
}

var gauges = []gauge{
	{"bench_wall_median_seconds", "Median wall time of the measured runs.", func(r schema.Row) float64 { return r.MedianS }},
	{"bench_wall_min_seconds", "Minimum wall time of the measured runs.", func(r schema.Row) float64 { return r.MinS }},
	{"bench_cpu_median_seconds", "Median user plus system CPU time.", func(r schema.Row) float64 { return r.CPUS }},
	{"bench_rss_median_megabytes", "Median peak resident set of the largest process.", func(r schema.Row) float64 { return r.RSSMB }},
	{"bench_runs", "Measured runs behind the medians.", func(r schema.Row) float64 { return float64(r.Runs) }},
}

var escaper = strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`)

// Render writes one gauge family per quantity with a sample per row, labelled by tool, target, mode, cpus and run id.
func Render(rows []schema.Row) string {
	var sb strings.Builder
	for _, g := range gauges {
		fmt.Fprintf(&sb, "# HELP %s %s\n# TYPE %s gauge\n", g.name, g.help, g.name)
		for _, r := range rows {
			fmt.Fprintf(&sb, "%s{tool=\"%s\",target=\"%s\",mode=\"%s\",cpus=\"%s\",run_id=\"%s\"} %g\n", g.name, escaper.Replace(r.Tool), escaper.Replace(r.Target), escaper.Replace(r.Mode), escaper.Replace(r.CPUs), escaper.Replace(r.RunID), g.value(r))
		}
	}
	return sb.String()
}
