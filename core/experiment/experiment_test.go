package experiment_test

import (
	"math"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/experiment"
	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

func rows(control, cand []float64, outcomes []string) []schema.Row {
	var rs []schema.Row
	for _, w := range control {
		rs = append(rs, schema.Row{Source: "bench experiment", Target: "e", Tool: "control", WallS: []float64{w}})
	}
	for i, w := range cand {
		rs = append(rs, schema.Row{Source: "bench experiment", Target: "e", Tool: "c", WallS: []float64{w}, Outcome: outcomes[i]})
	}
	return rs
}

func series(n int, base float64) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = base + float64(i%5)*base/100
	}
	return out
}

func repeat(n int, s string) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = s
	}
	return out
}

func TestWilsonUpperBoundForZeroMismatchesIsNearRuleOfThree(t *testing.T) {
	for _, n := range []int{30, 100, 1000} {
		_, hi := stats.Wilson(0, n, stats.Z95)
		rule := 3 / float64(n)
		want := 3.841458820694124 / (float64(n) + 3.841458820694124)
		if math.Abs(hi-want) > 1e-12 || hi < rule*0.8 || hi > rule*1.3 {
			t.Fatalf("n=%d upper %.5f, rule of three %.5f", n, hi, rule)
		}
	}
}

func TestReportZeroMismatchesVerdict(t *testing.T) {
	rep, err := experiment.Build(rows(series(100, 1), series(100, 1.0), repeat(100, "matched")), "e", "", verdict.Options{Alpha: 0.05, Seed: 1})
	if err != nil {
		t.Fatal(err)
	}
	c := rep.Candidates[0]
	if c.Mismatch.Runs != 100 || c.Mismatch.Mismatched != 0 || !strings.HasPrefix(c.Verdict, "candidate c matches control: 0 mismatches in 100 runs, upper bound 3.70% at 95%") {
		t.Fatalf("%+v", c)
	}
	if !strings.HasSuffix(c.Verdict, "no significant change in timing") {
		t.Fatal(c.Verdict)
	}
}

func TestReportMismatchAndTiming(t *testing.T) {
	outcomes := append(repeat(5, "mismatched"), repeat(5, "ignored")...)
	outcomes = append(outcomes, repeat(40, "matched")...)
	for name, tc := range map[string]struct {
		base float64
		want string
	}{"faster": {0.5, "candidate faster"}, "slower": {2, "candidate slower"}} {
		t.Run(name, func(t *testing.T) {
			rep, err := experiment.Build(rows(series(50, 1), series(50, tc.base), outcomes), "e", "c", verdict.Options{Alpha: 0.05, Seed: 1})
			if err != nil {
				t.Fatal(err)
			}
			c := rep.Candidates[0]
			m := c.Mismatch
			if m.Mismatched != 5 || m.Ignored != 5 || m.Matched != 40 || math.Abs(m.Rate-0.1) > 1e-12 || !strings.Contains(c.Verdict, "differs from control: 5 mismatches in 50 runs") || !strings.Contains(c.Verdict, tc.want) {
				t.Fatalf("%+v", c)
			}
		})
	}
}

func TestReportErrors(t *testing.T) {
	if _, err := experiment.Build(nil, "e", "", verdict.Options{}); err == nil {
		t.Fatal("no rows must fail")
	}
	if _, err := experiment.Build(rows(nil, series(3, 1), repeat(3, "matched")), "e", "", verdict.Options{}); err == nil {
		t.Fatal("no control must fail")
	}
}

func TestEqualModes(t *testing.T) {
	cases := []struct {
		mode, a, b string
		want       bool
	}{
		{"stdout", "a\nb\n", "a\nb\n", true},
		{"stdout", "a\nb\n", "b\na\n", false},
		{"exit", "x", "y", true},
		{"lines-set", "b\na\n\na\n", "a\nb", true},
		{"lines-set", "a\nb", "a\nc", false},
		{"json-set", `[{"a":1,"b":2},3]`, `[3,{"b":2,"a":1}]`, true},
		{"json-set", `[1,2]`, `[1,2,2]`, false},
		{"json-set", `{"k":[2,1]}`, `{"k":[1,2]}`, true},
		{"json-set", `not json`, `not json`, false},
	}
	for _, c := range cases {
		eq, err := experiment.Equal(c.mode)
		if err != nil || eq([]byte(c.a), []byte(c.b)) != c.want {
			t.Errorf("%s %q %q: want %v err %v", c.mode, c.a, c.b, c.want, err)
		}
	}
	if _, err := experiment.Equal("nope"); err == nil {
		t.Fatal("unknown mode must fail")
	}
}
