package verdict_test

import (
	"encoding/json"
	"math"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/verdict"
)

var opts = verdict.Options{MaxRegression: 0.05, Alpha: 0.05, Resamples: 10000, Seed: 1}

func series(base, step float64, n int) []float64 {
	out := make([]float64, n)
	for i := range out {
		out[i] = base + step*float64(i)
	}
	return out
}

func decide(a, b []float64) verdict.Result {
	rs := []verdict.Result{verdict.Evaluate("wall_s", a, b, opts)}
	verdict.Decide(rs, opts)
	return rs[0]
}

func TestAClearSlowdownBeyondTheThresholdIsARegression(t *testing.T) {
	r := decide(series(1.00, 0.01, 10), series(1.30, 0.01, 10))
	if r.Class != verdict.Regression || r.Cliff != 1 || r.Shift < 0.29 {
		t.Fatalf("%+v", r)
	}
}

func TestASlowdownInsideTheThresholdIsNoSignificantChange(t *testing.T) {
	r := decide(series(1.00, 0.002, 10), series(1.03, 0.002, 10))
	if r.Class != verdict.NoChange || r.Ratio > 1.05 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Describe(), "no significant change") {
		t.Fatal(r.Describe())
	}
}

func TestOverlappingNoiseIsNoSignificantChangeAndStatesTheDetectableEffect(t *testing.T) {
	a := []float64{1.0, 1.4, 0.8, 1.2, 0.9, 1.3, 1.1, 0.7}
	b := []float64{1.1, 0.9, 1.3, 1.0, 1.2, 0.8, 1.4, 1.0}
	r := decide(a, b)
	if r.Class != verdict.NoChange || !strings.Contains(r.Describe(), "below what this sample detects") {
		t.Fatal(r.Describe())
	}
}

func TestAClearSpeedupIsAnImprovement(t *testing.T) {
	if r := decide(series(1.30, 0.01, 10), series(1.00, 0.01, 10)); r.Class != verdict.Improvement {
		t.Fatalf("%+v", r)
	}
}

func TestHolmCorrectionCanTurnARegressionIntoNoChange(t *testing.T) {
	a, b := series(1.00, 0.01, 5), series(1.30, 0.01, 5)
	one := []verdict.Result{verdict.Evaluate("m", a, b, opts)}
	verdict.Decide(one, opts)
	many := make([]verdict.Result, 20)
	for i := range many {
		many[i] = verdict.Evaluate("m", a, b, opts)
	}
	verdict.Decide(many, opts)
	if one[0].Class != verdict.Regression || many[0].Class != verdict.NoChange {
		t.Fatalf("single %s, twenty %s (p_adj %.3f)", one[0].Class, many[0].Class, many[0].PAdj)
	}
}

func TestJSONWritesNaNAsNull(t *testing.T) {
	r := verdict.Evaluate("m", nil, []float64{1}, opts)
	if !math.IsNaN(r.Ratio) {
		t.Fatal("expected NaN ratio")
	}
	raw, err := json.Marshal(r)
	if err != nil || !strings.Contains(string(raw), `"ratio":null`) {
		t.Fatalf("%s %v", raw, err)
	}
}
