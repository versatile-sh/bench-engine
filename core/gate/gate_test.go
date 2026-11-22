package gate_test

import (
	"testing"

	"github.com/versatile-sh/bench-engine/core/gate"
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
	rep, err := gate.Evaluate([]schema.Row{row("base", 1, 1), row("cur", 1.3, 1)}, "base", "cur", opts)
	if err != nil || !rep.Fail {
		t.Fatalf("fail=%v err=%v", rep.Fail, err)
	}
	if got := rep.Entries[0].Results; len(got) != 2 || got[0].Class != verdict.Regression || got[1].Class != verdict.NoChange {
		t.Fatalf("%+v", got)
	}
}

func TestAGatePassesOnNoSignificantChangeAndOnAnImprovement(t *testing.T) {
	for _, wall := range []float64{1.0, 0.7} {
		rep, err := gate.Evaluate([]schema.Row{row("base", 1, 1), row("cur", wall, 1)}, "base", "cur", opts)
		if err != nil || rep.Fail {
			t.Fatalf("wall %v: fail=%v err=%v", wall, rep.Fail, err)
		}
	}
}

func TestAGateReportsAKeyWithoutACounterpartAndRejectsEmptySelections(t *testing.T) {
	other := row("cur", 1, 1)
	other.Tool = "new"
	rows := []schema.Row{row("base", 1, 1), row("cur", 1, 1), other}
	rep, err := gate.Evaluate(rows, "base", "cur", opts)
	if err != nil || len(rep.Missing) != 1 {
		t.Fatalf("missing=%v err=%v", rep.Missing, err)
	}
	if _, err := gate.Evaluate(rows, "nope", "cur", opts); err == nil {
		t.Fatal("unknown baseline accepted")
	}
	if _, err := gate.Evaluate(rows, "base", "nope", opts); err == nil {
		t.Fatal("unknown current accepted")
	}
	if _, err := gate.Evaluate([]schema.Row{row("base", 1, 1), other}, "base", other.Session, opts); err == nil {
		t.Fatal("disjoint keys accepted")
	}
}

func TestAGateNeverFailsOnFewerThanNineSamples(t *testing.T) {
	short := func(session string, wall float64) schema.Row {
		r := row(session, wall, 1)
		r.WallS, r.CPUSamplesS = r.WallS[:5], r.CPUSamplesS[:5]
		return r
	}
	rep, err := gate.Evaluate([]schema.Row{short("base", 1), short("cur", 5)}, "base", "cur", opts)
	if err != nil || rep.Fail || rep.Entries[0].Results[0].Class != verdict.Insufficient {
		t.Fatalf("fail=%v err=%v %+v", rep.Fail, err, rep.Entries)
	}
}
