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
	a := []float64{1.0, 1.4, 0.8, 1.2, 0.9, 1.3, 1.1, 0.7, 1.0, 1.2}
	b := []float64{1.1, 0.9, 1.3, 1.0, 1.2, 0.8, 1.4, 1.0, 1.1, 0.9}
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
	a := []float64{1.00, 1.02, 0.98, 1.04, 0.96, 1.01, 0.99, 1.03, 0.97, 1.00}
	b := []float64{1.10, 1.07, 1.12, 1.06, 1.09, 1.11, 1.05, 1.08, 1.13, 1.04}
	o := opts
	o.MaxRegression = 0.02
	base := verdict.Evaluate("m", a, b, o)
	one := []verdict.Result{base}
	verdict.Decide(one, o)
	many := make([]verdict.Result, 400)
	for i := range many {
		many[i] = base
	}
	verdict.Decide(many, o)
	if one[0].Class != verdict.Regression || many[0].Class != verdict.NoChange {
		t.Fatalf("single %s (p %.5f), many %s (p_adj %.3f)", one[0].Class, one[0].P, many[0].Class, many[0].PAdj)
	}
}

func TestFewerThanNineSamplesPerSideGetNoVerdict(t *testing.T) {
	few, enough := series(1.0, 0.01, 8), series(2.0, 0.01, 9)
	rs := []verdict.Result{verdict.Evaluate("m", few, series(2.0, 0.01, 8), opts), verdict.Evaluate("m", enough, series(1.0, 0.01, 9), opts), verdict.Evaluate("m", few, series(2.0, 0.01, 9), opts)}
	verdict.Decide(rs, opts)
	if rs[0].Class != verdict.Insufficient || rs[2].Class != verdict.Insufficient || rs[1].Class != verdict.Improvement {
		t.Fatalf("%s %s %s", rs[0].Class, rs[1].Class, rs[2].Class)
	}
	if !strings.Contains(rs[0].Describe(), "insufficient samples") || !strings.Contains(rs[0].Describe(), "at least 9") {
		t.Fatal(rs[0].Describe())
	}
	if rs[1].PAdj != rs[1].P {
		t.Fatalf("an insufficient result must stay out of the Holm family: p %v p_adj %v", rs[1].P, rs[1].PAdj)
	}
}

func TestOutliersAreReportedAndKept(t *testing.T) {
	a := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 100}
	r := verdict.Evaluate("m", a, series(1, 0.1, 11), opts)
	if r.OutA.HighSevere != 1 || r.NA != 11 || r.OutB.Total() != 0 {
		t.Fatalf("%+v", r)
	}
	if !strings.Contains(r.Describe(), "outliers kept: A 1") {
		t.Fatal(r.Describe())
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

func TestEvaluatePairedSeesThroughNoiseSharedByARound(t *testing.T) {
	host := []float64{1.00, 1.30, 0.80, 1.10, 0.95, 1.25, 0.85, 1.05, 1.15}
	a, b := make([]float64, len(host)), make([]float64, len(host))
	for i, h := range host {
		a[i], b[i] = h, h*1.03*(1+0.001*float64(i%3))
	}
	o := verdict.Options{Alpha: 0.05, Resamples: 10000, Seed: 1}
	paired := []verdict.Result{verdict.EvaluatePaired("wall_s", a, b, o)}
	unpaired := []verdict.Result{verdict.Evaluate("wall_s", a, b, o)}
	verdict.Decide(paired, o)
	verdict.Decide(unpaired, o)
	if paired[0].Class != verdict.Regression || paired[0].Method != verdict.SignedRank || paired[0].Ratio < 1.03 || paired[0].Lo < 1.03 {
		t.Fatalf("paired: %+v", paired[0])
	}
	if unpaired[0].Class != verdict.NoChange {
		t.Fatalf("unpaired should not see a 3%% shift under 15%% round-to-round noise: %+v", unpaired[0])
	}
	if !strings.Contains(paired[0].Describe(), "paired by round") {
		t.Fatal(paired[0].Describe())
	}
	raw, _ := json.Marshal(paired[0])
	if !strings.Contains(string(raw), `"method":"wilcoxon-signed-rank"`) {
		t.Fatal(string(raw))
	}
}

func TestEvaluatePairedIgnoresAnUnpairedTail(t *testing.T) {
	r := verdict.EvaluatePaired("x", []float64{1, 2, 3}, []float64{1, 2}, verdict.Options{Resamples: 100})
	if r.NA != 2 || r.NB != 2 {
		t.Fatalf("%+v", r)
	}
}
