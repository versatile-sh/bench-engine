// Package stats holds the small-sample statistics bench reports: medians, a bootstrap interval for a ratio of medians,
// the Mann-Whitney U and Wilcoxon signed-rank tests, Hodges-Lehmann and Cliff effect sizes, Holm correction, the Wilson interval and McNemar. It is pure.
package stats

import (
	"math"
	"math/rand/v2"
	"slices"
)

// Z95 is the two-sided 95% standard normal quantile.
const Z95 = 1.959963984540054

// Median returns the median of xs without reordering it; NaN for no values.
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	s := slices.Sorted(slices.Values(xs))
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}

func sortedMedian(xs []float64) float64 {
	if len(xs) <= 32 {
		for i := 1; i < len(xs); i++ {
			for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
				xs[j], xs[j-1] = xs[j-1], xs[j]
			}
		}
	} else {
		slices.Sort(xs)
	}
	n := len(xs)
	if n%2 == 1 {
		return xs[n/2]
	}
	return (xs[n/2-1] + xs[n/2]) / 2
}

// Min returns the smallest of xs; NaN for no values.
func Min(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	return slices.Min(xs)
}

// BootstrapRatioCI returns the percentile interval at the given level (0.95) for median(b)/median(a): both samples are
// resampled with replacement resamples times from a PCG seeded with seed, so the same input and seed give the same interval.
func BootstrapRatioCI(a, b []float64, resamples int, seed uint64, level float64) (lo, hi float64) {
	if len(a) == 0 || len(b) == 0 || resamples < 1 {
		return math.NaN(), math.NaN()
	}
	rng := rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	ra, rb := make([]float64, len(a)), make([]float64, len(b))
	ratios := make([]float64, 0, resamples)
	for range resamples {
		for i := range ra {
			ra[i] = a[rng.IntN(len(a))]
		}
		for i := range rb {
			rb[i] = b[rng.IntN(len(b))]
		}
		if r := sortedMedian(rb) / sortedMedian(ra); !math.IsNaN(r) {
			ratios = append(ratios, r)
		}
	}
	if len(ratios) == 0 {
		return math.NaN(), math.NaN()
	}
	slices.Sort(ratios)
	alpha := 1 - level
	n := float64(len(ratios))
	loIdx := int(math.Floor(alpha / 2 * n))
	hiIdx := min(len(ratios)-1, int(math.Ceil((1-alpha/2)*n))-1)
	return ratios[loIdx], ratios[hiIdx]
}

const exactMax = 25

// MannWhitneyP returns the two-sided p-value of the Mann-Whitney U test of a against b. It is exact when there are no
// ties and both samples have at most 25 values; otherwise it is the normal approximation with tie and continuity correction.
func MannWhitneyP(a, b []float64) float64 {
	m, n := len(a), len(b)
	if m == 0 || n == 0 {
		return math.NaN()
	}
	type obs struct {
		v     float64
		first bool
	}
	all := make([]obs, 0, m+n)
	for _, v := range a {
		all = append(all, obs{v, true})
	}
	for _, v := range b {
		all = append(all, obs{v, false})
	}
	slices.SortFunc(all, func(x, y obs) int {
		switch {
		case x.v < y.v:
			return -1
		case x.v > y.v:
			return 1
		}
		return 0
	})
	total := m + n
	var rankSum, tieTerm float64
	for i := 0; i < total; {
		j := i
		for j < total && all[j].v == all[i].v {
			j++
		}
		mid := float64(i+1+j) / 2
		for k := i; k < j; k++ {
			if all[k].first {
				rankSum += mid
			}
		}
		t := float64(j - i)
		tieTerm += t*t*t - t
		i = j
	}
	u := rankSum - float64(m*(m+1))/2
	if tieTerm == 0 && m <= exactMax && n <= exactMax {
		return exactP(int(math.Round(u)), m, n)
	}
	return normalP(u, m, n, tieTerm)
}

func normalP(u float64, m, n int, tieTerm float64) float64 {
	fm, fn, fN := float64(m), float64(n), float64(m+n)
	variance := fm * fn / 12 * ((fN + 1) - tieTerm/(fN*(fN-1)))
	if variance <= 0 {
		return 1
	}
	z := math.Max(math.Abs(u-fm*fn/2)-0.5, 0) / math.Sqrt(variance)
	return math.Min(1, math.Erfc(z/math.Sqrt2))
}

func exactP(u, m, n int) float64 {
	counts := uCounts(m, n)
	var total, lower, upper float64
	for k, c := range counts {
		total += c
		if k <= u {
			lower += c
		}
		if k >= u {
			upper += c
		}
	}
	return math.Min(1, 2*math.Min(lower, upper)/total)
}

func uCounts(m, n int) []float64 {
	size := m*n + 1
	poly := make([]float64, size)
	poly[0] = 1
	for i := 1; i <= m; i++ {
		for k := size - 1; k >= n+i; k-- {
			poly[k] -= poly[k-(n+i)]
		}
		for k := i; k < size; k++ {
			poly[k] += poly[k-i]
		}
	}
	return poly
}

// WilcoxonSignedRankP returns the two-sided p-value of the Wilcoxon signed-rank test that the paired differences d are centred
// on zero; zeros are dropped, exact without ties up to 25 values, else normal with tie and continuity correction.
func WilcoxonSignedRankP(d []float64) float64 {
	nz := make([]float64, 0, len(d))
	for _, v := range d {
		if v != 0 && !math.IsNaN(v) {
			nz = append(nz, v)
		}
	}
	n := len(nz)
	if n == 0 {
		return 1
	}
	slices.SortFunc(nz, func(x, y float64) int {
		switch ax, ay := math.Abs(x), math.Abs(y); {
		case ax < ay:
			return -1
		case ax > ay:
			return 1
		}
		return 0
	})
	var wPlus, tieTerm float64
	for i := 0; i < n; {
		j := i
		for j < n && math.Abs(nz[j]) == math.Abs(nz[i]) {
			j++
		}
		mid := float64(i+1+j) / 2
		for k := i; k < j; k++ {
			if nz[k] > 0 {
				wPlus += mid
			}
		}
		t := float64(j - i)
		tieTerm += t*t*t - t
		i = j
	}
	if tieTerm == 0 && n <= exactMax {
		return signedRankExactP(int(math.Round(wPlus)), n)
	}
	fn := float64(n)
	variance := fn*(fn+1)*(2*fn+1)/24 - tieTerm/48
	if variance <= 0 {
		return 1
	}
	z := math.Max(math.Abs(wPlus-fn*(fn+1)/4)-0.5, 0) / math.Sqrt(variance)
	return math.Min(1, math.Erfc(z/math.Sqrt2))
}

func signedRankExactP(w, n int) float64 {
	size := n*(n+1)/2 + 1
	counts := make([]float64, size)
	counts[0] = 1
	for r := 1; r <= n; r++ {
		for k := size - 1; k >= r; k-- {
			counts[k] += counts[k-r]
		}
	}
	var total, lower, upper float64
	for k, c := range counts {
		total += c
		if k <= w {
			lower += c
		}
		if k >= w {
			upper += c
		}
	}
	return math.Min(1, 2*math.Min(lower, upper)/total)
}

// Wilson returns the Wilson score interval for k successes in n trials at the normal quantile z (Z95 for 95%).
func Wilson(k, n int, z float64) (lo, hi float64) {
	if n <= 0 {
		return 0, 1
	}
	fn := float64(n)
	p := float64(k) / fn
	den := 1 + z*z/fn
	center := (p + z*z/(2*fn)) / den
	half := z * math.Sqrt(p*(1-p)/fn+z*z/(4*fn*fn)) / den
	return math.Max(0, center-half), math.Min(1, center+half)
}

// McNemarResult is the outcome of McNemar's test on the discordant counts B and C.
type McNemarResult struct {
	B, C      int
	P         float64
	Exact     bool
	ChiSquare float64
}

// McNemar tests paired binary outcomes from their discordant counts: b pairs where only the first tool succeeded,
// c pairs where only the second did. It uses the exact binomial test when b+c < 25 and the continuity-corrected chi-square otherwise.
func McNemar(b, c int) McNemarResult {
	n := b + c
	res := McNemarResult{B: b, C: c, P: 1}
	if n == 0 {
		return res
	}
	if n < 25 {
		res.Exact = true
		coef, sum := 1.0, 0.0
		for k := 0; k <= min(b, c); k++ {
			sum += coef
			coef = coef * float64(n-k) / float64(k+1)
		}
		res.P = math.Min(1, 2*math.Ldexp(sum, -n))
		return res
	}
	d := math.Max(math.Abs(float64(b-c))-1, 0)
	res.ChiSquare = d * d / float64(n)
	res.P = math.Erfc(math.Sqrt(res.ChiSquare / 2))
	return res
}

// BootstrapMedianCI returns the percentile interval of the median of xs at the given level, seeded like BootstrapRatioCI.
func BootstrapMedianCI(xs []float64, resamples int, seed uint64, level float64) (lo, hi float64) {
	return BootstrapRatioCI([]float64{1}, xs, resamples, seed, level)
}

// HodgesLehmann returns the median of every difference b[j]-a[i]: the shift of b relative to a; NaN for empty input.
func HodgesLehmann(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return math.NaN()
	}
	diffs := make([]float64, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			diffs = append(diffs, y-x)
		}
	}
	return Median(diffs)
}

// CliffsDelta returns P(b > a) - P(b < a) over every pair, in [-1, 1]; NaN for empty input.
func CliffsDelta(a, b []float64) float64 {
	if len(a) == 0 || len(b) == 0 {
		return math.NaN()
	}
	var gt, lt int
	for _, x := range a {
		for _, y := range b {
			switch {
			case y > x:
				gt++
			case y < x:
				lt++
			}
		}
	}
	return float64(gt-lt) / float64(len(a)*len(b))
}

// Holm returns the Holm-Bonferroni adjusted p-values in the order of ps, capped at 1.
func Holm(ps []float64) []float64 {
	idx := make([]int, len(ps))
	for i := range idx {
		idx[i] = i
	}
	slices.SortFunc(idx, func(x, y int) int {
		switch {
		case ps[x] < ps[y]:
			return -1
		case ps[x] > ps[y]:
			return 1
		}
		return 0
	})
	out := make([]float64, len(ps))
	running := 0.0
	for rank, i := range idx {
		running = math.Max(running, math.Min(1, ps[i]*float64(len(ps)-rank)))
		out[i] = running
	}
	return out
}

const zPower80 = 0.8416212335729143

// MinDetectableEffect is a rough relative shift of the median that a two-sample comparison of sizes n1 and n2 detects at
// the two-sided 5% level with 80% power, from the robust spread of a: 1.2533 * (z95 + z80) * cv * sqrt(1/n1 + 1/n2).
func MinDetectableEffect(a []float64, n1, n2 int) float64 {
	m := Median(a)
	if len(a) < 2 || n1 < 1 || n2 < 1 || m == 0 {
		return math.NaN()
	}
	dev := make([]float64, len(a))
	for i, v := range a {
		dev[i] = math.Abs(v - m)
	}
	sigma := 1.4826 * Median(dev)
	return 1.2533141373155003 * (Z95 + zPower80) * sigma / math.Abs(m) * math.Sqrt(1/float64(n1)+1/float64(n2))
}

// PairedMinDetectableEffect is the rough relative shift a paired comparison of the per-round log ratios detects at the
// two-sided 5% level with 80% power: (z95 + z80) * robust sd / sqrt(n), the signed-rank test being nearly as efficient as t.
func PairedMinDetectableEffect(logRatios []float64) float64 {
	n := len(logRatios)
	if n < 2 {
		return math.NaN()
	}
	m := Median(logRatios)
	dev := make([]float64, n)
	for i, v := range logRatios {
		dev[i] = math.Abs(v - m)
	}
	return math.Expm1((Z95 + zPower80) * 1.4826 * Median(dev) / math.Sqrt(float64(n)) / math.Sqrt(3/math.Pi))
}

// Stdev is the sample standard deviation (n-1) of xs; NaN for fewer than two values.
func Stdev(xs []float64) float64 {
	n := float64(len(xs))
	if n < 2 {
		return math.NaN()
	}
	m := mean(xs)
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss / (n - 1))
}

// Mean is the arithmetic mean of xs; NaN for no values.
func Mean(xs []float64) float64 {
	if len(xs) == 0 {
		return math.NaN()
	}
	return mean(xs)
}

func mean(xs []float64) float64 {
	var sum float64
	for _, x := range xs {
		sum += x
	}
	return sum / float64(len(xs))
}

// CV is the coefficient of variation: the sample standard deviation over the mean; NaN for fewer than two values or a zero mean.
func CV(xs []float64) float64 {
	if m := Mean(xs); m != 0 {
		return Stdev(xs) / m
	}
	return math.NaN()
}

// Outliers counts the values outside the Tukey fences: mild beyond 1.5 and severe beyond 3 interquartile ranges from the quartiles.
type Outliers struct {
	LowSevere  int `json:"low_severe"`
	LowMild    int `json:"low_mild"`
	HighMild   int `json:"high_mild"`
	HighSevere int `json:"high_severe"`
}

// Total is the number of flagged values.
func (o Outliers) Total() int { return o.LowSevere + o.LowMild + o.HighMild + o.HighSevere }

// Tukey flags the outliers of xs with the quartiles interpolated linearly; the values are never removed.
func Tukey(xs []float64) Outliers {
	if len(xs) < 4 {
		return Outliers{}
	}
	s := slices.Sorted(slices.Values(xs))
	q1, q3 := quantile(s, 0.25), quantile(s, 0.75)
	iqr := q3 - q1
	var o Outliers
	for _, x := range s {
		switch {
		case x < q1-3*iqr:
			o.LowSevere++
		case x < q1-1.5*iqr:
			o.LowMild++
		case x > q3+3*iqr:
			o.HighSevere++
		case x > q3+1.5*iqr:
			o.HighMild++
		}
	}
	return o
}

func quantile(sorted []float64, p float64) float64 {
	pos := p * float64(len(sorted)-1)
	lo := int(math.Floor(pos))
	if lo+1 >= len(sorted) {
		return sorted[lo]
	}
	return sorted[lo] + (pos-float64(lo))*(sorted[lo+1]-sorted[lo])
}
