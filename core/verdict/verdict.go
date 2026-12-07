// Package verdict decides whether a change is proven: the ratio's bootstrap interval must exclude the threshold and the
// Holm-corrected Mann-Whitney p-value must be below alpha, otherwise the answer is "no significant change".
package verdict

import (
	"encoding/json"
	"fmt"
	"math"

	"github.com/versatile-sh/bench-engine/core/stats"
)

// Class is the outcome for one metric.
type Class string

// The outcomes: nothing is ever called better or worse without proof, and nothing is called anything on too few samples.
const (
	Improvement Class = "improvement"
	Regression  Class = "regression"
	NoChange    Class = "no significant change"

	Insufficient Class = "insufficient samples"
	Ignored      Class = "ignored"
)

// MinSamples is the fewest samples per side a verdict is given on, the floor Google Benchmark's compare tool also states.
const MinSamples = 9

// Options sets the proof: the tolerated regression as a fraction (0.05 is 5%), alpha, bootstrap resamples and seed.
type Options struct {
	MaxRegression float64
	Alpha         float64
	Resamples     int
	Seed          uint64
}

// The tests behind a Result's p-value.
const (
	MannWhitney = "mann-whitney"
	SignedRank  = "wilcoxon-signed-rank"
)

// Result is the evidence for one metric of one pair of series: B is the candidate, A the reference; Method names the test.
type Result struct {
	Name    string
	Method  string
	NA, NB  int
	MedianA float64
	MedianB float64
	Ratio   float64
	Lo, Hi  float64
	P       float64
	PAdj    float64
	Shift   float64
	Cliff   float64
	MDE     float64
	OutA    stats.Outliers
	OutB    stats.Outliers
	Class   Class
}

// Threshold is the ratio above which a slowdown counts as a regression.
func (o Options) Threshold() float64 { return 1 + o.MaxRegression }

func (o Options) resamples() int {
	if o.Resamples < 1 {
		return 10000
	}
	return o.Resamples
}

// Evaluate computes the ratio of medians, its bootstrap interval, the Mann-Whitney p-value and the effect sizes; Class is set by Decide.
func Evaluate(name string, a, b []float64, o Options) Result {
	lo, hi := stats.BootstrapRatioCI(a, b, o.resamples(), o.Seed, 0.95)
	ma, mb := stats.Median(a), stats.Median(b)
	return Result{
		Name: name, Method: MannWhitney, NA: len(a), NB: len(b), MedianA: ma, MedianB: mb, Ratio: mb / ma, Lo: lo, Hi: hi,
		P: stats.MannWhitneyP(a, b), Shift: stats.HodgesLehmann(a, b), Cliff: stats.CliffsDelta(a, b),
		MDE: stats.MinDetectableEffect(a, len(a), len(b)), OutA: stats.Tukey(a), OutB: stats.Tukey(b), Class: NoChange,
	}
}

// EvaluatePaired judges rounds where a[i] and b[i] ran back to back: the ratio is the median per-round ratio b/a, its
// bootstrap resamples rounds and the p-value is the Wilcoxon signed-rank test of b-a. Extra values on one side are ignored.
func EvaluatePaired(name string, a, b []float64, o Options) Result {
	n := min(len(a), len(b))
	a, b = a[:n], b[:n]
	diffs := make([]float64, n)
	var ratios, logs []float64
	for i := range n {
		diffs[i] = b[i] - a[i]
		if a[i] > 0 && b[i] > 0 {
			ratios = append(ratios, b[i]/a[i])
			logs = append(logs, math.Log(b[i]/a[i]))
		}
	}
	lo, hi := stats.BootstrapMedianCI(ratios, o.resamples(), o.Seed, 0.95)
	return Result{
		Name: name, Method: SignedRank, NA: n, NB: n, MedianA: stats.Median(a), MedianB: stats.Median(b),
		Ratio: stats.Median(ratios), Lo: lo, Hi: hi, P: stats.WilcoxonSignedRankP(diffs), Shift: stats.Median(diffs),
		Cliff: stats.CliffsDelta(a, b), MDE: stats.PairedMinDetectableEffect(logs), OutA: stats.Tukey(a), OutB: stats.Tukey(b), Class: NoChange,
	}
}

// Sufficient reports whether both samples reach MinSamples.
func (r Result) Sufficient() bool { return r.NA >= MinSamples && r.NB >= MinSamples }

// Decide applies the Holm correction across the results of one run that have enough samples and classifies each; it edits rs in place.
// A result below MinSamples per side is Insufficient and stays out of the correction.
func Decide(rs []Result, o Options) {
	var ps []float64
	for _, r := range rs {
		if r.Sufficient() {
			ps = append(ps, r.P)
		}
	}
	adj := stats.Holm(ps)
	t := o.Threshold()
	for i := range rs {
		r := &rs[i]
		if !r.Sufficient() {
			r.PAdj, r.Class = math.NaN(), Insufficient
			continue
		}
		r.PAdj, adj = adj[0], adj[1:]
		switch {
		case r.PAdj < o.Alpha && r.Ratio > t && r.Lo > t:
			r.Class = Regression
		case r.PAdj < o.Alpha && r.Ratio < 1/t && r.Hi < 1/t:
			r.Class = Improvement
		default:
			r.Class = NoChange
		}
	}
}

// Describe renders the evidence on one line, with the effect sizes and the smallest effect the sample could detect.
func (r Result) Describe() string {
	s := fmt.Sprintf("%s: %s: ratio %.3fx, 95%% CI [%.3f, %.3f], p %s, Holm p %s, shift %+.4g, Cliff's delta %+.2f, n %d/%d",
		r.Name, r.Class, r.Ratio, r.Lo, r.Hi, pText(r.P), pText(r.PAdj), r.Shift, r.Cliff, r.NA, r.NB)
	if r.Method == SignedRank {
		s += ", paired by round"
	}
	if r.Class == Insufficient {
		s += fmt.Sprintf("; no verdict: at least %d samples per side are needed", MinSamples)
	}
	if n := r.OutA.Total() + r.OutB.Total(); n > 0 {
		s += fmt.Sprintf("; outliers kept: A %s, B %s", outliers(r.OutA), outliers(r.OutB))
	}
	if r.Class == NoChange && !math.IsNaN(r.MDE) {
		s += fmt.Sprintf("; no proof either way: effects under about %.0f%% are below what this sample detects", r.MDE*100)
	}
	return s
}

func outliers(o stats.Outliers) string {
	return fmt.Sprintf("%d (low %d mild %d severe, high %d mild %d severe)", o.Total(), o.LowMild, o.LowSevere, o.HighMild, o.HighSevere)
}

func pText(p float64) string {
	if math.IsNaN(p) {
		return "n/a"
	}
	if p < 0.001 {
		return "< 0.001"
	}
	return fmt.Sprintf("%.3f", p)
}

// MarshalJSON writes NaN as null, which JSON cannot carry.
func (r Result) MarshalJSON() ([]byte, error) {
	n := func(v float64) *float64 {
		if math.IsNaN(v) || math.IsInf(v, 0) {
			return nil
		}
		return &v
	}
	return json.Marshal(struct {
		Name    string         `json:"name"`
		Method  string         `json:"method,omitempty"`
		NA      int            `json:"n_a"`
		NB      int            `json:"n_b"`
		MedianA *float64       `json:"median_a"`
		MedianB *float64       `json:"median_b"`
		Ratio   *float64       `json:"ratio"`
		Lo      *float64       `json:"ci95_lo"`
		Hi      *float64       `json:"ci95_hi"`
		P       *float64       `json:"p"`
		PAdj    *float64       `json:"p_holm"`
		Shift   *float64       `json:"hodges_lehmann_shift"`
		Cliff   *float64       `json:"cliffs_delta"`
		MDE     *float64       `json:"min_detectable_effect"`
		OutA    stats.Outliers `json:"outliers_a"`
		OutB    stats.Outliers `json:"outliers_b"`
		Class   Class          `json:"verdict"`
	}{r.Name, r.Method, r.NA, r.NB, n(r.MedianA), n(r.MedianB), n(r.Ratio), n(r.Lo), n(r.Hi), n(r.P), n(r.PAdj), n(r.Shift), n(r.Cliff), n(r.MDE), r.OutA, r.OutB, r.Class})
}
