package metrics_test

import (
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/metrics"
	"github.com/versatile-sh/bench-engine/schema"
)

func TestRenderWritesOneGaugeFamilyPerQuantity(t *testing.T) {
	out := metrics.Render([]schema.Row{{Tool: "t", Target: "x", Mode: "warm", CPUs: "0-3", RunID: "r", MedianS: 0.25, Runs: 10, RSSMB: 12.5}})
	for _, want := range []string{
		"# TYPE bench_wall_median_seconds gauge\n",
		`bench_wall_median_seconds{tool="t",target="x",mode="warm",cpus="0-3",run_id="r"} 0.25`,
		`bench_runs{tool="t",target="x",mode="warm",cpus="0-3",run_id="r"} 10`,
		`bench_rss_median_megabytes{tool="t",target="x",mode="warm",cpus="0-3",run_id="r"} 12.5`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in\n%s", want, out)
		}
	}
	if strings.Count(out, "# HELP") != 5 {
		t.Errorf("families:\n%s", out)
	}
}

func TestRenderEscapesLabelValues(t *testing.T) {
	out := metrics.Render([]schema.Row{{Tool: "a\"b\nc"}})
	if !strings.Contains(out, `tool="a\"b\nc"`) {
		t.Fatalf("%s", out)
	}
}
