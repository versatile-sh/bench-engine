package stats_test

import (
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/versatile-sh/bench-engine/core/stats"
)

func near(t *testing.T, name string, got, want, tol float64) {
	t.Helper()
	if math.IsNaN(got) || math.Abs(got-want) > tol*math.Max(1, math.Abs(want)) {
		t.Errorf("%s = %.15g, want %.15g", name, got, want)
	}
}

func TestMedianAndMin(t *testing.T) {
	xs := []float64{5, 1, 4, 2}
	near(t, "even median", stats.Median(xs), 3, 0)
	near(t, "odd median", stats.Median([]float64{9, 1, 5}), 5, 0)
	near(t, "min", stats.Min(xs), 1, 0)
	if !slices.Equal(xs, []float64{5, 1, 4, 2}) {
		t.Errorf("Median reordered its input: %v", xs)
	}
	if !math.IsNaN(stats.Median(nil)) || !math.IsNaN(stats.Min(nil)) {
		t.Error("empty input must give NaN")
	}
}

func TestWilsonMatchesReferenceIntervals(t *testing.T) {
	for _, c := range []struct {
		k, n   int
		lo, hi float64
	}{
		{0, 10, 0, 0.2775327998628892},
		{10, 10, 0.7224672001371108, 1},
		{5, 10, 0.236593090512564, 0.7634069094874361},
		{81, 263, 0.2552885198782742, 0.36620957698280004},
		{7, 20, 0.18119182410108206, 0.5671457233147638},
		{48, 50, 0.8653990931249297, 0.9889611156723802},
	} {
		lo, hi := stats.Wilson(c.k, c.n, stats.Z95)
		near(t, "lo", lo, c.lo, 1e-9)
		near(t, "hi", hi, c.hi, 1e-9)
	}
	if lo, hi := stats.Wilson(0, 0, stats.Z95); lo != 0 || hi != 1 {
		t.Errorf("Wilson(0,0) = [%v,%v], want [0,1]", lo, hi)
	}
}

func TestMcNemarExactMatchesTheBinomialReference(t *testing.T) {
	for _, c := range []struct {
		b, c int
		p    float64
	}{
		{0, 5, 0.0625},
		{2, 9, 0.0654296875},
		{3, 10, 0.09228515625},
		{1, 11, 0.00634765625},
		{5, 5, 1},
		{12, 0, 0.00048828125},
		{10, 13, 0.6776394844055176},
	} {
		r := stats.McNemar(c.b, c.c)
		if !r.Exact {
			t.Errorf("McNemar(%d,%d) is not exact", c.b, c.c)
		}
		near(t, "p", r.P, c.p, 1e-12)
		near(t, "p symmetric", stats.McNemar(c.c, c.b).P, c.p, 1e-12)
	}
}

func TestMcNemarChiSquareMatchesTheReference(t *testing.T) {
	for _, c := range []struct {
		b, c   int
		chi, p float64
	}{
		{150, 86, 16.81779661016949, 4.114562281345942e-05},
		{40, 20, 6.016666666666667, 0.01417138825401233},
		{25, 10, 5.6, 0.017960477526078766},
		{30, 30, 0, 1},
	} {
		r := stats.McNemar(c.b, c.c)
		if r.Exact {
			t.Errorf("McNemar(%d,%d) should use chi-square", c.b, c.c)
		}
		near(t, "chi", r.ChiSquare, c.chi, 1e-12)
		near(t, "p", r.P, c.p, 1e-9)
	}
}

func TestMcNemarSwitchesMethodAtTwentyFiveDiscordantPairs(t *testing.T) {
	if !stats.McNemar(20, 4).Exact || stats.McNemar(20, 5).Exact {
		t.Error("exact below 25 discordant pairs, chi-square from 25")
	}
	if r := stats.McNemar(0, 0); r.P != 1 {
		t.Errorf("no discordant pairs: p = %v, want 1", r.P)
	}
}

func TestMannWhitneyExactMatchesHandComputedSeparations(t *testing.T) {
	near(t, "3 vs 3", stats.MannWhitneyP([]float64{1, 2, 3}, []float64{4, 5, 6}), 0.1, 1e-12)
	near(t, "4 vs 4", stats.MannWhitneyP([]float64{1, 2, 3, 4}, []float64{5, 6, 7, 8}), 2.0/70, 1e-12)
	near(t, "5 vs 5", stats.MannWhitneyP([]float64{1, 2, 3, 4, 5}, []float64{6, 7, 8, 9, 10}), 2.0/252, 1e-12)
	near(t, "reversed", stats.MannWhitneyP([]float64{6, 7, 8, 9, 10}, []float64{1, 2, 3, 4, 5}), 2.0/252, 1e-12)
	near(t, "5 vs 6 interleaved", stats.MannWhitneyP([]float64{1.1, 2.3, 3.5, 4.2, 5.9}, []float64{0.4, 2.8, 6.1, 7.3, 8.8, 9.0}), 0.24675324675324675, 1e-12)
}

func bruteForceP(a, b []float64) float64 {
	all := append(slices.Clone(a), b...)
	order := make([]int, len(all))
	for i := range order {
		order[i] = i
	}
	slices.SortFunc(order, func(x, y int) int {
		switch {
		case all[x] < all[y]:
			return -1
		case all[x] > all[y]:
			return 1
		}
		return 0
	})
	rank := make([]int, len(all))
	for r, i := range order {
		rank[i] = r + 1
	}
	m := len(a)
	var u0 int
	for i := range m {
		u0 += rank[i]
	}
	u0 -= m * (m + 1) / 2
	var lower, upper, total float64
	var walk func(from, picked, sum int)
	walk = func(from, picked, sum int) {
		if picked == m {
			u := sum - m*(m+1)/2
			total++
			if u <= u0 {
				lower++
			}
			if u >= u0 {
				upper++
			}
			return
		}
		for i := from; i < len(all); i++ {
			walk(i+1, picked+1, sum+rank[i])
		}
	}
	walk(0, 0, 0)
	return math.Min(1, 2*math.Min(lower, upper)/total)
}

func TestMannWhitneyExactAgreesWithEnumeratingEverySplit(t *testing.T) {
	rng := rand.New(rand.NewPCG(7, 11))
	for _, size := range [][2]int{{2, 3}, {4, 5}, {6, 6}, {3, 8}, {7, 5}} {
		for range 5 {
			a, b := make([]float64, size[0]), make([]float64, size[1])
			for i := range a {
				a[i] = rng.Float64()
			}
			for i := range b {
				b[i] = rng.Float64() + 0.2
			}
			near(t, "exact p", stats.MannWhitneyP(a, b), bruteForceP(a, b), 1e-9)
		}
	}
}

func TestMannWhitneyNormalApproximationWithTiesMatchesReference(t *testing.T) {
	a := []float64{1.83, 0.50, 1.62, 2.48, 1.68, 1.88, 1.55, 3.06, 1.30, 0.878, 0.647, 0.598}
	b := []float64{2.05, 1.06, 1.29, 1.06, 3.14, 1.29, 2.6, 3.3, 2.9, 1.06, 2.2, 3.0, 2.7, 2.45, 1.5}
	near(t, "ties p", stats.MannWhitneyP(a, b), 0.1125015021841645, 1e-9)
	near(t, "ties p swapped", stats.MannWhitneyP(b, a), 0.1125015021841645, 1e-9)
	c := []float64{3, 1, 4, 1, 5, 9, 2, 6}
	d := []float64{5, 3, 5, 8, 9, 7, 9, 3, 2, 3, 8, 4}
	near(t, "heavy ties p", stats.MannWhitneyP(c, d), 0.2132182274323351, 1e-9)
}

func TestMannWhitneyIdenticalSamplesAreNotSignificant(t *testing.T) {
	x := []float64{1, 1, 1, 1}
	near(t, "all equal", stats.MannWhitneyP(x, x), 1, 0)
	y := []float64{1, 2, 3, 4, 5, 6}
	near(t, "same values", stats.MannWhitneyP(y, y), 1, 1e-12)
	if !math.IsNaN(stats.MannWhitneyP(nil, y)) {
		t.Error("an empty sample must give NaN")
	}
}

func TestMannWhitneyLargeSeparatedSamplesAreSignificant(t *testing.T) {
	a, b := make([]float64, 40), make([]float64, 40)
	for i := range a {
		a[i], b[i] = float64(i), float64(i)+100
	}
	if p := stats.MannWhitneyP(a, b); p > 1e-10 {
		t.Errorf("p = %g, want a tiny p-value", p)
	}
}

func TestBootstrapRatioCIOfConstantSamplesIsThePointRatio(t *testing.T) {
	a := []float64{1, 1, 1, 1, 1}
	b := []float64{15.3, 15.3, 15.3, 15.3, 15.3}
	lo, hi := stats.BootstrapRatioCI(a, b, 10000, 1, 0.95)
	near(t, "lo", lo, 15.3, 1e-12)
	near(t, "hi", hi, 15.3, 1e-12)
}

func TestBootstrapRatioCIIsSeededAndBracketsTheRatio(t *testing.T) {
	a := []float64{10, 11, 12, 13, 14, 12.5, 11.5, 13.5}
	b := []float64{20, 21, 22, 23, 24, 22.5, 21.5, 23.5}
	lo1, hi1 := stats.BootstrapRatioCI(a, b, 10000, 42, 0.95)
	lo2, hi2 := stats.BootstrapRatioCI(a, b, 10000, 42, 0.95)
	if lo1 != lo2 || hi1 != hi2 {
		t.Fatalf("same seed gave [%v,%v] and [%v,%v]", lo1, hi1, lo2, hi2)
	}
	if lo3, hi3 := stats.BootstrapRatioCI(a, b, 10000, 43, 0.95); lo3 == lo1 && hi3 == hi1 {
		t.Error("a different seed gave the identical interval")
	}
	point := stats.Median(b) / stats.Median(a)
	if !(lo1 < point && point < hi1) {
		t.Errorf("CI [%v,%v] does not bracket the point ratio %v", lo1, hi1, point)
	}
	if lo1 < 20.0/14 || hi1 > 24.0/10 {
		t.Errorf("CI [%v,%v] leaves the range of possible ratios", lo1, hi1)
	}
	wlo, whi := stats.BootstrapRatioCI(a, b, 10000, 42, 0.5)
	if !(wlo > lo1 && whi < hi1) {
		t.Errorf("a 50%% interval [%v,%v] should sit inside the 95%% one [%v,%v]", wlo, whi, lo1, hi1)
	}
}

func TestBootstrapRatioCICoversTheTrueRatioAtTheNominalRate(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 5))
	covered, trials := 0, 200
	for i := range trials {
		a, b := make([]float64, 20), make([]float64, 20)
		for j := range a {
			a[j] = 10 + rng.NormFloat64()
			b[j] = 20 + 2*rng.NormFloat64()
		}
		lo, hi := stats.BootstrapRatioCI(a, b, 1000, uint64(i), 0.95)
		if lo <= 2 && 2 <= hi {
			covered++
		}
	}
	if rate := float64(covered) / float64(trials); rate < 0.88 || rate > 0.995 {
		t.Errorf("coverage of the true ratio 2 = %.3f, want about 0.95", rate)
	}
}

func TestBootstrapRatioCIRejectsEmptyInput(t *testing.T) {
	lo, hi := stats.BootstrapRatioCI(nil, []float64{1}, 100, 1, 0.95)
	if !math.IsNaN(lo) || !math.IsNaN(hi) {
		t.Errorf("got [%v,%v], want NaN", lo, hi)
	}
}

func TestHodgesLehmannIsTheMedianPairwiseShift(t *testing.T) {
	near(t, "shift", stats.HodgesLehmann([]float64{1, 2, 3}, []float64{2, 3, 4}), 1, 1e-12)
	near(t, "negative", stats.HodgesLehmann([]float64{5, 6}, []float64{1, 2}), -4, 1e-12)
	if !math.IsNaN(stats.HodgesLehmann(nil, []float64{1})) {
		t.Fatal("empty input is not NaN")
	}
}

func TestCliffsDeltaMatchesHandCounts(t *testing.T) {
	near(t, "all greater", stats.CliffsDelta([]float64{1, 2}, []float64{3, 4}), 1, 1e-12)
	near(t, "all smaller", stats.CliffsDelta([]float64{3, 4}, []float64{1, 2}), -1, 1e-12)
	near(t, "mixed with ties", stats.CliffsDelta([]float64{1, 2, 3}, []float64{2, 3, 4}), 5.0/9, 1e-12)
	near(t, "identical", stats.CliffsDelta([]float64{1, 2}, []float64{1, 2}), 0, 1e-12)
}

func TestHolmMatchesTheHandComputedAdjustment(t *testing.T) {
	got := stats.Holm([]float64{0.01, 0.04, 0.03})
	for i, want := range []float64{0.03, 0.06, 0.06} {
		near(t, "holm", got[i], want, 1e-12)
	}
	near(t, "cap", stats.Holm([]float64{0.8, 0.9})[1], 1, 1e-12)
	near(t, "single", stats.Holm([]float64{0.02})[0], 0.02, 1e-12)
}

func TestMinDetectableEffectMatchesTheFormula(t *testing.T) {
	near(t, "mde", stats.MinDetectableEffect([]float64{8, 9, 10, 11, 12}, 10, 10), 0.2328, 1e-3)
	if !math.IsNaN(stats.MinDetectableEffect([]float64{1}, 5, 5)) {
		t.Fatal("one value is not NaN")
	}
}

func TestBootstrapMedianCIBracketsTheMedian(t *testing.T) {
	xs := []float64{10, 11, 12, 13, 14, 15, 16}
	lo, hi := stats.BootstrapMedianCI(xs, 5000, 3, 0.95)
	if !(lo <= 13 && 13 <= hi) || lo < 10 || hi > 16 {
		t.Fatalf("CI [%v, %v]", lo, hi)
	}
	l2, h2 := stats.BootstrapMedianCI(xs, 5000, 3, 0.95)
	if l2 != lo || h2 != hi {
		t.Fatal("same seed gave another interval")
	}
}

func TestCVIsTheSampleDeviationOverTheMean(t *testing.T) {
	if got := stats.CV([]float64{1, 2, 3}); math.Abs(got-0.5) > 1e-12 {
		t.Fatalf("CV = %v, want 0.5", got)
	}
	if !math.IsNaN(stats.CV([]float64{4})) || !math.IsNaN(stats.CV([]float64{-1, 1})) {
		t.Fatal("CV of one value or a zero mean is NaN")
	}
}

func TestTukeyFencesByHand(t *testing.T) {
	base := []float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}
	got := stats.Tukey(append(slices.Clone(base), 100))
	if got != (stats.Outliers{HighSevere: 1}) {
		t.Fatalf("Q1 3.5, Q3 8.5, IQR 5: 100 is beyond 23.5: %+v", got)
	}
	if got := stats.Tukey(append(slices.Clone(base), 20)); got != (stats.Outliers{HighMild: 1}) || got.Total() != 1 {
		t.Fatalf("20 lies between 16 and 23.5: %+v", got)
	}
	if got := stats.Tukey([]float64{-100, -10, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10}); got.LowSevere != 1 || got.LowMild != 1 {
		t.Fatalf("%+v", got)
	}
	if stats.Tukey(base).Total() != 0 || stats.Tukey([]float64{1, 100, 2}).Total() != 0 {
		t.Fatal("no outliers in a plain series, nothing flagged below four values")
	}
}

func referenceRatioCI(a, b []float64, resamples int, seed uint64, level float64) (lo, hi float64) {
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	ra, rb := make([]float64, len(a)), make([]float64, len(b))
	var ratios []float64
	for range resamples {
		for i := range ra {
			ra[i] = a[rng.IntN(len(a))]
		}
		for i := range rb {
			rb[i] = b[rng.IntN(len(b))]
		}
		if r := stats.Median(rb) / stats.Median(ra); !math.IsNaN(r) {
			ratios = append(ratios, r)
		}
	}
	slices.Sort(ratios)
	alpha := 1 - level
	n := float64(len(ratios))
	return ratios[int(math.Floor(alpha/2*n))], ratios[min(len(ratios)-1, int(math.Ceil((1-alpha/2)*n))-1)]
}

func TestBootstrapRatioCIIsIdenticalToSortingFreshCopies(t *testing.T) {
	rng := rand.New(rand.NewPCG(3, 4))
	for trial := range 50 {
		a, b := make([]float64, 5+trial%13), make([]float64, 4+trial%17)
		for i := range a {
			a[i] = 1 + rng.NormFloat64()*0.05
		}
		for i := range b {
			b[i] = math.Round((1+rng.NormFloat64()*0.05)*100) / 100
		}
		lo, hi := stats.BootstrapRatioCI(a, b, 2000, uint64(trial), 0.95)
		wlo, whi := referenceRatioCI(a, b, 2000, uint64(trial), 0.95)
		if lo != wlo || hi != whi {
			t.Fatalf("trial %d: [%v, %v], want [%v, %v]", trial, lo, hi, wlo, whi)
		}
	}
}

func TestBootstrapRatioCIAllocatesOnlyItsBuffers(t *testing.T) {
	a := []float64{1, 1.01, 0.99, 1.02, 0.98, 1.03, 0.97, 1.0, 1.01}
	if n := testing.AllocsPerRun(5, func() { stats.BootstrapRatioCI(a, a, 10000, 1, 0.95) }); n > 5 {
		t.Fatalf("%v allocations, want at most 5 whatever the resamples", n)
	}
}

func TestWilcoxonSignedRankExactAgreesWithEnumeratingEverySign(t *testing.T) {
	for n := 1; n <= 12; n++ {
		mags := make([]float64, n)
		for i := range mags {
			mags[i] = float64(i + 1)
		}
		total := 1 << n
		dist := make([]int, n*(n+1)/2+1)
		for mask := range total {
			w := 0
			for i := range n {
				if mask&(1<<i) != 0 {
					w += i + 1
				}
			}
			dist[w]++
		}
		for _, mask := range []int{0, 1, total / 3, total - 1} {
			d := make([]float64, n)
			w := 0
			for i := range n {
				d[i] = -mags[i]
				if mask&(1<<i) != 0 {
					d[i], w = mags[i], w+i+1
				}
			}
			var lower, upper int
			for k, c := range dist {
				if k <= w {
					lower += c
				}
				if k >= w {
					upper += c
				}
			}
			want := math.Min(1, 2*float64(min(lower, upper))/float64(total))
			near(t, "signed-rank p", stats.WilcoxonSignedRankP(d), want, 1e-12)
		}
	}
}

func TestWilcoxonSignedRankDropsZerosAndHandlesTies(t *testing.T) {
	if p := stats.WilcoxonSignedRankP([]float64{0, 0, 0}); p != 1 {
		t.Fatalf("all zero p = %v, want 1", p)
	}
	d := []float64{1, 1, 1, 1, 1, 1, 1, 1, 1, 1, -1, 0}
	n, tie := 11.0, 11.0*11*11-11
	w := 10 * 6.0
	z := (math.Abs(w-n*(n+1)/4) - 0.5) / math.Sqrt(n*(n+1)*(2*n+1)/24-tie/48)
	near(t, "tied p", stats.WilcoxonSignedRankP(d), math.Erfc(z/math.Sqrt2), 1e-12)
	if p := stats.WilcoxonSignedRankP([]float64{1, 2, 3, 4, 5, 6, 7, 8, 9, 10}); p > 0.002 {
		t.Fatalf("ten positive differences p = %v", p)
	}
}
