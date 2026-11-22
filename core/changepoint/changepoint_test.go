package changepoint_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/versatile-sh/bench-engine/core/changepoint"
)

var opts = changepoint.Options{MinSize: 5, Permutations: 499, Alpha: 0.01, Seed: 1}

func noisy(seed uint64, levels ...[2]float64) []float64 {
	rng := rand.New(rand.NewPCG(seed, 7))
	var xs []float64
	for _, l := range levels {
		for range int(l[1]) {
			xs = append(xs, l[0]+rng.NormFloat64()*0.5)
		}
	}
	return xs
}

func naive(xs []float64, tau int) float64 {
	left, right := xs[:tau], xs[tau:]
	m, k := float64(len(left)), float64(len(right))
	var cross, wl, wr float64
	for _, a := range left {
		for _, b := range right {
			cross += math.Abs(a - b)
		}
	}
	for i := range left {
		for j := i + 1; j < len(left); j++ {
			wl += math.Abs(left[i] - left[j])
		}
	}
	for i := range right {
		for j := i + 1; j < len(right); j++ {
			wr += math.Abs(right[i] - right[j])
		}
	}
	e := 2*cross/(m*k) - wl/(m*(m-1)/2) - wr/(k*(k-1)/2)
	return m * k / (m + k) * e
}

func TestStatisticByHand(t *testing.T) {
	if got := changepoint.Statistic([]float64{0, 0, 10, 10}, 2); got != 20 {
		t.Fatalf("Q = %v, want 20: cross 2/4*40 = 20, no within-part spread, weight 4/4", got)
	}
	if got := changepoint.Statistic([]float64{1, 1, 1, 1}, 2); got != 0 {
		t.Fatalf("a flat series has Q = %v", got)
	}
}

func TestStatisticAgreesWithTheDefinition(t *testing.T) {
	xs := noisy(3, [2]float64{1, 12}, [2]float64{4, 9})
	for _, tau := range []int{2, 7, 12, 19} {
		if got, want := changepoint.Statistic(xs, tau), naive(xs, tau); math.Abs(got-want) > 1e-9 {
			t.Errorf("tau %d: %v, want %v", tau, got, want)
		}
	}
}

func TestDetectFindsTheKnownChangePoints(t *testing.T) {
	xs := noisy(11, [2]float64{10, 30}, [2]float64{13, 30}, [2]float64{9, 40})
	pts, err := changepoint.Detect(xs, opts)
	if err != nil || len(pts) != 2 || pts[0].Index != 30 || pts[1].Index != 60 {
		t.Fatalf("points = %+v, err = %v, want changes at 30 and 60", pts, err)
	}
	ch := changepoint.Describe(xs, pts)
	if math.Abs(ch[0].Ratio-1.3) > 0.06 || math.Abs(ch[1].Ratio-9.0/13) > 0.05 || pts[0].P > 0.01 {
		t.Fatalf("%+v", ch)
	}
}

func TestDetectFindsASingleStepNearItsTrueIndex(t *testing.T) {
	xs := noisy(5, [2]float64{100, 24}, [2]float64{110, 16})
	pts, err := changepoint.Detect(xs, opts)
	if err != nil || len(pts) != 1 || pts[0].Index < 23 || pts[0].Index > 25 {
		t.Fatalf("%+v %v", pts, err)
	}
}

func TestDetectFindsNothingInNoise(t *testing.T) {
	flagged := 0
	for seed := uint64(1); seed <= 40; seed++ {
		pts, err := changepoint.Detect(noisy(seed, [2]float64{10, 60}), opts)
		if err != nil {
			t.Fatal(err)
		}
		if len(pts) > 0 {
			flagged++
		}
	}
	if flagged > 3 {
		t.Fatalf("%d of 40 pure-noise series flagged at alpha 0.01, expected about 0.4", flagged)
	}
	if pts, _ := changepoint.Detect([]float64{5, 5, 5, 5, 5, 5, 5, 5, 5, 5}, opts); len(pts) != 0 {
		t.Fatalf("a constant series has no change: %+v", pts)
	}
}

func TestDetectIsReproducibleAndHonoursTheMinimumSegment(t *testing.T) {
	xs := noisy(9, [2]float64{10, 20}, [2]float64{14, 20})
	a, _ := changepoint.Detect(xs, opts)
	b, _ := changepoint.Detect(xs, opts)
	if !slices.Equal(a, b) {
		t.Fatalf("the same seed must give the same points: %+v %+v", a, b)
	}
	if short, _ := changepoint.Detect(xs[:9], opts); len(short) != 0 {
		t.Fatalf("a series under twice the minimum has none: %+v", short)
	}
	wide := opts
	wide.MinSize = 25
	if pts, _ := changepoint.Detect(xs, wide); len(pts) != 0 {
		t.Fatalf("a change at 20 cannot be found with segments of 25: %+v", pts)
	}
}

func TestDetectRejectsBadInput(t *testing.T) {
	for _, o := range []changepoint.Options{{MinSize: 1, Permutations: 9, Alpha: 0.05}, {MinSize: 3, Alpha: 0.05}, {MinSize: 3, Permutations: 9}} {
		if _, err := changepoint.Detect(make([]float64, 20), o); err == nil {
			t.Errorf("%+v accepted", o)
		}
	}
	if _, err := changepoint.Detect(append(make([]float64, 20), math.NaN()), opts); err == nil {
		t.Error("NaN accepted")
	}
	if _, err := changepoint.Detect(make([]float64, changepoint.MaxSeries+1), opts); err == nil {
		t.Error("an oversized series accepted")
	}
}
