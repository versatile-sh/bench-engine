// Package changepoint finds the points where a series changes level with E-Divisive means (Matteson and James, 2014), significant by a seeded
// permutation test, the method MongoDB applies to its performance history (Daly et al., ICPE 2020). It is pure and takes any series.
package changepoint

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"

	"github.com/versatile-sh/bench-engine/core/stats"
)

// MaxSeries bounds the series length: the search keeps an n by n table of distances, rebuilt for every permutation.
const MaxSeries = 2000

// Options set the search: the shortest segment, the permutations of the significance test, its level and the seed.
type Options struct {
	MinSize      int
	Permutations int
	Alpha        float64
	Seed         uint64
}

// Point is a change: the series changes level at Index, the first element of the new level; Q is the energy statistic and P its permutation p-value.
type Point struct {
	Index int     `json:"index"`
	Q     float64 `json:"q"`
	P     float64 `json:"p"`
}

// Change is a Point with the median of the segment before and after it; Ratio is After over Before.
type Change struct {
	Point
	Before float64 `json:"before"`
	After  float64 `json:"after"`
	Ratio  float64 `json:"ratio"`
}

// Detect returns the significant change points of xs in order of position. A series shorter than twice MinSize has none.
func Detect(xs []float64, o Options) ([]Point, error) {
	if o.MinSize < 2 || o.Permutations < 1 || o.Alpha <= 0 || o.Alpha >= 1 {
		return nil, errors.New("changepoint needs MinSize >= 2, Permutations >= 1 and 0 < Alpha < 1")
	}
	if len(xs) > MaxSeries {
		return nil, errors.New("series too long for change-point detection")
	}
	if slices.ContainsFunc(xs, func(x float64) bool { return math.IsNaN(x) || math.IsInf(x, 0) }) {
		return nil, errors.New("series holds a NaN or an infinity")
	}
	rng := rand.New(rand.NewPCG(o.Seed, 0x9e3779b97f4a7c15))
	var out []Point
	split(xs, 0, o, rng, &out)
	slices.SortFunc(out, func(a, b Point) int { return a.Index - b.Index })
	return out, nil
}

func split(xs []float64, offset int, o Options, rng *rand.Rand, out *[]Point) {
	if len(xs) < 2*o.MinSize {
		return
	}
	tau, q := best(xs, o.MinSize)
	exceed := 0
	perm := slices.Clone(xs)
	for range o.Permutations {
		rng.Shuffle(len(perm), func(i, j int) { perm[i], perm[j] = perm[j], perm[i] })
		if _, pq := best(perm, o.MinSize); pq >= q {
			exceed++
		}
	}
	p := float64(1+exceed) / float64(o.Permutations+1)
	if p > o.Alpha {
		return
	}
	*out = append(*out, Point{Index: offset + tau, Q: q, P: p})
	split(xs[:tau], offset, o, rng, out)
	split(xs[tau:], offset+tau, o, rng, out)
}

// Statistic is the energy statistic Q of splitting xs before index tau: m*k/(m+k) times the divergence between the two parts,
// 2/(mk) * sum|x-y| - sum|x-x'|/C(m,2) - sum|y-y'|/C(k,2). tau must leave two or more values on each side.
func Statistic(xs []float64, tau int) float64 {
	return scan(xs, 2, func(t int, q float64) bool { return t == tau })
}

func best(xs []float64, minSize int) (tau int, q float64) {
	q = math.Inf(-1)
	scan(xs, minSize, func(t int, v float64) bool {
		if v > q {
			tau, q = t, v
		}
		return false
	})
	return tau, q
}

func scan(xs []float64, minSize int, visit func(tau int, q float64) bool) float64 {
	n := len(xs)
	w := n + 1
	table := make([]float64, w*w)
	for i := range n {
		var row float64
		for j := range n {
			row += math.Abs(xs[i] - xs[j])
			table[(i+1)*w+j+1] = table[i*w+j+1] + row
		}
	}
	rect := func(r0, r1, c0, c1 int) float64 {
		return table[r1*w+c1] - table[r0*w+c1] - table[r1*w+c0] + table[r0*w+c0]
	}
	for tau := minSize; tau <= n-minSize; tau++ {
		m, k := float64(tau), float64(n-tau)
		e := 2*rect(0, tau, tau, n)/(m*k) - rect(0, tau, 0, tau)/(m*(m-1)) - rect(tau, n, tau, n)/(k*(k-1))
		if q := m * k / (m + k) * e; visit(tau, q) {
			return q
		}
	}
	return math.NaN()
}

// Describe adds to each point the medians of the segments on either side, the magnitude of the change.
func Describe(xs []float64, points []Point) []Change {
	out := make([]Change, len(points))
	for i, p := range points {
		start, end := 0, len(xs)
		if i > 0 {
			start = points[i-1].Index
		}
		if i+1 < len(points) {
			end = points[i+1].Index
		}
		before, after := stats.Median(xs[start:p.Index]), stats.Median(xs[p.Index:end])
		out[i] = Change{Point: p, Before: before, After: after, Ratio: after / before}
	}
	return out
}
