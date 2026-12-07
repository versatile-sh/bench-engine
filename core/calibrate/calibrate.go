// Package calibrate runs the verdict on synthetic workloads with a known effect and known noise, so its detection rate
// (power) and its false-positive rate are measured, not assumed. It is pure and deterministic for a given seed.
package calibrate

import (
	"math"
	"math/rand/v2"
	"runtime"
	"sync"

	"github.com/versatile-sh/bench-engine/core/verdict"
)

// Order is the order of the two runs of each round: ABAB puts A first in every round, ABBA alternates AB and BA.
type Order string

// The orders a comparison can run in.
const (
	ABAB Order = "abab"
	ABBA Order = "abba"
)

// Noise models a host: CV is lognormal jitter per run, HostCV a lognormal factor shared by both runs of a round, Drift a
// slowdown growing linearly to 1+Drift by the last run, and Quantum rounds every value to its multiple (0 keeps them exact).
type Noise struct {
	CV      float64
	HostCV  float64
	Drift   float64
	Quantum float64
}

// Case is one calibration cell: N rounds per trial, B slower than A by Effect (0.05 is 5%), Metrics independent metrics
// judged together under one Holm correction (at least 1), Trials repetitions from Seed.
type Case struct {
	N       int
	Effect  float64
	Noise   Noise
	Order   Order
	Paired  bool
	Metrics int
	Trials  int
	Seed    uint64
	Options verdict.Options
}

// Rate counts the trials of a case: Regressions and Improvements on the first metric, AnyChange on any metric.
type Rate struct {
	Trials       int
	Regressions  int
	Improvements int
	AnyChange    int
}

// Detection is the share of trials whose first metric was called a regression.
func (r Rate) Detection() float64 { return float64(r.Regressions) / float64(r.Trials) }

// FalsePositive is the share of trials where any metric was called anything but no significant change.
func (r Rate) FalsePositive() float64 { return float64(r.AnyChange) / float64(r.Trials) }

// Run judges Trials synthetic comparisons of the case through verdict.Evaluate (or EvaluatePaired) and verdict.Decide.
func Run(c Case) Rate {
	metrics := max(c.Metrics, 1)
	type outcome struct{ reg, imp, any bool }
	out := make([]outcome, c.Trials)
	var wg sync.WaitGroup
	type job struct {
		at  int
		seq uint64
	}
	next := make(chan job)
	for range runtime.GOMAXPROCS(0) {
		wg.Go(func() {
			for j := range next {
				rs := trial(c, metrics, j.seq)
				o := outcome{reg: rs[0].Class == verdict.Regression, imp: rs[0].Class == verdict.Improvement}
				for _, r := range rs {
					o.any = o.any || r.Class == verdict.Regression || r.Class == verdict.Improvement
				}
				out[j.at] = o
			}
		})
	}
	var seq uint64
	for t := range c.Trials {
		next <- job{t, seq}
		seq++
	}
	close(next)
	wg.Wait()
	r := Rate{Trials: c.Trials}
	for _, o := range out {
		r.Regressions += b2i(o.reg)
		r.Improvements += b2i(o.imp)
		r.AnyChange += b2i(o.any)
	}
	return r
}

func trial(c Case, metrics int, t uint64) []verdict.Result {
	rng := rand.New(rand.NewPCG(c.Seed, t))
	o := c.Options
	o.Seed = c.Seed*0x9e3779b97f4a7c15 + t
	rs := make([]verdict.Result, metrics)
	for m := range metrics {
		a, b := Series(rng, c.N, c.Effect, c.Noise, c.Order)
		if c.Paired {
			rs[m] = verdict.EvaluatePaired("m", a, b, o)
		} else {
			rs[m] = verdict.Evaluate("m", a, b, o)
		}
	}
	verdict.Decide(rs, o)
	return rs
}

// Series draws n rounds of A and B on the noise model in the given order; a[i] and b[i] ran in the same round.
func Series(rng *rand.Rand, n int, effect float64, nz Noise, order Order) (a, b []float64) {
	a, b = make([]float64, n), make([]float64, n)
	sigma, host := lognormalSigma(nz.CV), lognormalSigma(nz.HostCV)
	slots := float64(max(2*n-1, 1))
	for r := range n {
		h := math.Exp(host * rng.NormFloat64())
		first, second := 2*r, 2*r+1
		if order == ABBA && r%2 == 1 {
			first, second = second, first
		}
		a[r] = quantize(h*(1+nz.Drift*float64(first)/slots)*math.Exp(sigma*rng.NormFloat64()), nz.Quantum)
		b[r] = quantize((1+effect)*h*(1+nz.Drift*float64(second)/slots)*math.Exp(sigma*rng.NormFloat64()), nz.Quantum)
	}
	return a, b
}

func lognormalSigma(cv float64) float64 { return math.Sqrt(math.Log1p(cv * cv)) }

func quantize(v, q float64) float64 {
	if q <= 0 {
		return v
	}
	return math.Round(v/q) * q
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
