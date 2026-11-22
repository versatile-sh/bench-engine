package policy_test

import (
	"math"
	"testing"

	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/core/verdict"
)

func points(medians ...float64) [][]float64 {
	out := make([][]float64, len(medians))
	for i, m := range medians {
		out[i] = []float64{m - 1, m, m + 1}
	}
	return out
}

func mustParse(t *testing.T, spec string) policy.Policy {
	t.Helper()
	p, err := policy.Parse(spec)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseReadsEveryName(t *testing.T) {
	for spec, want := range map[string]policy.Policy{
		"statistical":                         {Kind: policy.Statistical},
		"ignore":                              {Kind: policy.Ignore},
		"static:1.5e9":                        {Kind: policy.Static, Limit: 1.5e9},
		"percentage:10%":                      {Kind: policy.Percentage, Limit: 0.1},
		"z-score:3":                           {Kind: policy.ZScore, Limit: 3},
		"zscore:2.5,window=30":                {Kind: policy.ZScore, Limit: 2.5, Window: 30},
		"percentage:5%,min-sample=4,window=8": {Kind: policy.Percentage, Limit: 0.05, Window: 8, MinSample: 4},
	} {
		got, err := policy.Parse(spec)
		if err != nil || got.Kind != want.Kind || math.Abs(got.Limit-want.Limit) > 1e-12 || got.Window != want.Window || got.MinSample != want.MinSample {
			t.Errorf("Parse(%q) = %+v, %v, want %+v", spec, got, err, want)
		}
		if back, err := policy.Parse(got.String()); err != nil || back != got {
			t.Errorf("String round trip of %q gave %q, %+v, %v", spec, got.String(), back, err)
		}
	}
}

func TestParseRejectsBadSpecs(t *testing.T) {
	for _, spec := range []string{"", "fast", "static", "static:0", "static:-1", "percentage:x%", "ignore:3", "z-score:3,window=0", "z-score:3,window=x", "static:1,size=3", "static:Inf"} {
		if _, err := policy.Parse(spec); err == nil {
			t.Errorf("Parse(%q) accepted", spec)
		}
	}
}

func TestStaticHoldsTheMedianToAnAbsoluteLimit(t *testing.T) {
	p := mustParse(t, "static:100")
	if o := p.Check("instructions", []float64{99, 100, 101}, nil); o.Class != verdict.NoChange || o.Value != 100 {
		t.Fatalf("%+v", o)
	}
	if o := p.Check("instructions", []float64{101, 102, 103}, nil); o.Class != verdict.Regression {
		t.Fatalf("%+v", o)
	}
	if o := mustParse(t, "static:100,min-sample=5").Check("m", []float64{500}, nil); o.Class != verdict.Insufficient {
		t.Fatalf("%+v", o)
	}
	if o := p.Check("m", []float64{500}, nil); o.Class != verdict.Regression {
		t.Fatal("a static limit is judged on a single sample")
	}
}

func TestPercentageComparesWithTheMeanOfTheWindow(t *testing.T) {
	h := points(1000, 100, 100, 100)
	p := mustParse(t, "percentage:10%,window=3")
	if o := p.Check("m", []float64{111}, h); o.Class != verdict.Regression || o.Points != 3 {
		t.Fatalf("mean of the last 3 is 100, 111 is +11%%: %+v", o)
	}
	if o := p.Check("m", []float64{110}, h); o.Class != verdict.NoChange {
		t.Fatalf("exactly +10%% is within the limit: %+v", o)
	}
	if o := p.Check("m", []float64{89}, h); o.Class != verdict.Improvement {
		t.Fatalf("%+v", o)
	}
	if o := mustParse(t, "percentage:10%").Check("m", []float64{111}, h); o.Class != verdict.Improvement {
		t.Fatalf("without the window the old 1000 point lifts the mean to 325, so 111 is far below it: %+v", o)
	}
}

func TestZScoreByHand(t *testing.T) {
	h := points(10, 12, 14)
	p := mustParse(t, "z-score:2")
	if o := p.Check("m", []float64{15.5}, h); o.Class != verdict.NoChange {
		t.Fatalf("mean 12, sd 2, z = 1.75: %+v", o)
	}
	if o := p.Check("m", []float64{16.5}, h); o.Class != verdict.Regression {
		t.Fatalf("z = 2.25: %+v", o)
	}
	if o := p.Check("m", []float64{7}, h); o.Class != verdict.Improvement {
		t.Fatalf("z = -2.5: %+v", o)
	}
}

func TestZScoreOfAFlatHistoryAndTooFewPoints(t *testing.T) {
	flat := points(5, 5, 5)
	p := mustParse(t, "z-score:3")
	if o := p.Check("m", []float64{5}, flat); o.Class != verdict.NoChange {
		t.Fatalf("%+v", o)
	}
	if o := p.Check("m", []float64{6}, flat); o.Class != verdict.Regression {
		t.Fatalf("any rise over a flat history is infinite sigmas: %+v", o)
	}
	if o := p.Check("m", []float64{6}, points(5)); o.Class != verdict.Insufficient {
		t.Fatalf("a z-score needs two points: %+v", o)
	}
	if o := mustParse(t, "z-score:3,min-sample=5").Check("m", []float64{6}, flat); o.Class != verdict.Insufficient {
		t.Fatalf("min-sample raises the need: %+v", o)
	}
}

func TestIgnoreRecordsAndNeverJudges(t *testing.T) {
	o := mustParse(t, "ignore").Check("m", []float64{1e9}, points(1, 1, 1))
	if o.Class != verdict.Ignored {
		t.Fatalf("%+v", o)
	}
}
