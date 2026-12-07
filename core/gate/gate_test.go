package gate_test

import (
	"testing"

	"github.com/versatile-sh/bench-engine/core/gate"
	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

var opts = verdict.Options{MaxRegression: 0.05, Alpha: 0.05, Resamples: 10000, Seed: 1}

func series(base float64) []float64 {
	out := make([]float64, 10)
	for i := range out {
		out[i] = base + 0.01*float64(i)
	}
	return out
}

func row(session string, wall, cpu float64) schema.Row {
	return schema.Row{Session: session, Tool: "t", Target: "x", Mode: "warm", WallS: series(wall), CPUSamplesS: series(cpu)}
}

func TestAGateFailsOnAProvenRegression(t *testing.T) {
	rep, err := gate.Evaluate([]schema.Row{row("base", 1, 1), row("cur", 1.3, 1)}, "base", "cur", opts, nil)
	if err != nil || !rep.Fail {
		t.Fatalf("fail=%v err=%v", rep.Fail, err)
	}
	if got := rep.Entries[0].Results; len(got) != 2 || got[0].Class != verdict.Regression || got[1].Class != verdict.NoChange {
		t.Fatalf("%+v", got)
	}
}

func TestAGatePassesOnNoSignificantChangeAndOnAnImprovement(t *testing.T) {
	for _, wall := range []float64{1.0, 0.7} {
		rep, err := gate.Evaluate([]schema.Row{row("base", 1, 1), row("cur", wall, 1)}, "base", "cur", opts, nil)
		if err != nil || rep.Fail {
			t.Fatalf("wall %v: fail=%v err=%v", wall, rep.Fail, err)
		}
	}
}

func TestAGateReportsAKeyWithoutACounterpartAndRejectsEmptySelections(t *testing.T) {
	other := row("cur", 1, 1)
	other.Tool = "new"
	rows := []schema.Row{row("base", 1, 1), row("cur", 1, 1), other}
	rep, err := gate.Evaluate(rows, "base", "cur", opts, nil)
	if err != nil || len(rep.Missing) != 1 {
		t.Fatalf("missing=%v err=%v", rep.Missing, err)
	}
	if _, err := gate.Evaluate(rows, "nope", "cur", opts, nil); err == nil {
		t.Fatal("unknown baseline accepted")
	}
	if _, err := gate.Evaluate(rows, "base", "nope", opts, nil); err == nil {
		t.Fatal("unknown current accepted")
	}
	if _, err := gate.Evaluate([]schema.Row{row("base", 1, 1), other}, "base", other.Session, opts, nil); err == nil {
		t.Fatal("disjoint keys accepted")
	}
}

func TestAGateNeverFailsOnFewerThanNineSamples(t *testing.T) {
	short := func(session string, wall float64) schema.Row {
		r := row(session, wall, 1)
		r.WallS, r.CPUSamplesS = r.WallS[:5], r.CPUSamplesS[:5]
		return r
	}
	rep, err := gate.Evaluate([]schema.Row{short("base", 1), short("cur", 5)}, "base", "cur", opts, nil)
	if err != nil || rep.Fail || rep.Entries[0].Results[0].Class != verdict.Insufficient {
		t.Fatalf("fail=%v err=%v %+v", rep.Fail, err, rep.Entries)
	}
}

func pols(t *testing.T, kv map[string]string) map[string]policy.Policy {
	t.Helper()
	out := map[string]policy.Policy{}
	for k, v := range kv {
		p, err := policy.Parse(v)
		if err != nil {
			t.Fatal(err)
		}
		out[k] = p
	}
	return out
}

func TestAPolicyReplacesTheProofRuleForItsMetricOnly(t *testing.T) {
	rows := []schema.Row{row("base", 1, 1), row("cur", 1.3, 1)}
	rep, err := gate.Evaluate(rows, "base", "cur", opts, pols(t, map[string]string{"wall_s": "ignore"}))
	if err != nil || rep.Fail {
		t.Fatalf("an ignored metric never fails: fail=%v err=%v", rep.Fail, err)
	}
	e := rep.Entries[0]
	if len(e.Results) != 1 || e.Results[0].Name != "cpu_s" || len(e.Checks) != 1 || e.Checks[0].Class != verdict.Ignored {
		t.Fatalf("%+v", e)
	}
	rep, _ = gate.Evaluate(rows, "base", "cur", opts, pols(t, map[string]string{"wall_s": "static:1.2"}))
	if !rep.Fail || rep.Entries[0].Checks[0].Class != verdict.Regression {
		t.Fatalf("median 1.345 is over the static 1.2: %+v", rep.Entries[0])
	}
	rep, _ = gate.Evaluate(rows, "base", "cur", opts, pols(t, map[string]string{"wall_s": "statistical"}))
	if !rep.Fail || len(rep.Entries[0].Checks) != 0 {
		t.Fatalf("statistical is the default rule: %+v", rep.Entries[0])
	}
}

func TestAPolicyReadsTheHistoryBeforeTheCurrentRows(t *testing.T) {
	rows := []schema.Row{row("h1", 1.00, 1), row("h2", 1.02, 1), row("h3", 0.98, 1), row("h4", 1.01, 1), row("cur", 1.30, 1)}
	for spec, want := range map[string]verdict.Class{
		"z-score:3":                   verdict.Regression,
		"percentage:10%":              verdict.Regression,
		"percentage:50%":              verdict.NoChange,
		"percentage:10%,min-sample=9": verdict.Insufficient,
		"z-score:3,window=2":          verdict.Regression,
	} {
		p, err := policy.Parse(spec)
		if err != nil {
			continue
		}
		rep, err := gate.Evaluate(rows, "h1", "cur", opts, map[string]policy.Policy{"wall_s": p})
		if err != nil || rep.Entries[0].Checks[0].Class != want {
			t.Errorf("%s: %+v err=%v, want %s", spec, rep.Entries[0].Checks, err, want)
		}
	}
}

func TestAGateNamesAMetricOnlyOneSideCarries(t *testing.T) {
	base := row("base", 1, 1)
	base.Counters = map[string][]float64{"instructions": series(1e6)}
	rep, err := gate.Evaluate([]schema.Row{base, row("cur", 1, 1)}, "base", "cur", opts, nil)
	if err != nil || rep.Fail {
		t.Fatalf("fail=%v err=%v", rep.Fail, err)
	}
	if u := rep.Entries[0].Unjudged; len(u) != 1 || u[0] != "instructions (only the baseline carries it)" {
		t.Fatalf("unjudged %q", u)
	}
}
