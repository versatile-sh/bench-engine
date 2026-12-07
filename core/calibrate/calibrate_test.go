package calibrate_test

import (
	"math/rand/v2"
	"testing"

	"github.com/versatile-sh/bench-engine/core/calibrate"
	"github.com/versatile-sh/bench-engine/core/verdict"
)

var fast = verdict.Options{Alpha: 0.05, Resamples: 2000}

func iid(cv float64) calibrate.Noise { return calibrate.Noise{CV: cv} }

func sharedVM(cv float64) calibrate.Noise { return calibrate.Noise{CV: cv, HostCV: 0.05, Drift: 0.03} }

type pin struct {
	name   string
	paired bool
	noise  calibrate.Noise
	n      int
	effect float64
	floor  float64
}

var pins = []pin{
	{"unpaired iid CV 1%", false, iid(0.01), 9, 0.02, 0.85},
	{"unpaired iid CV 1%", false, iid(0.01), 15, 0.02, 0.95},
	{"unpaired iid CV 3%", false, iid(0.03), 9, 0.10, 0.95},
	{"unpaired iid CV 3%", false, iid(0.03), 15, 0.05, 0.85},
	{"unpaired iid CV 8%", false, iid(0.08), 15, 0.10, 0.60},
	{"paired iid CV 1%", true, iid(0.01), 9, 0.02, 0.80},
	{"paired iid CV 3%", true, iid(0.03), 15, 0.05, 0.80},
	{"paired shared-VM CV 1%", true, sharedVM(0.01), 9, 0.02, 0.80},
	{"paired shared-VM CV 3%", true, sharedVM(0.03), 15, 0.05, 0.80},
}

func TestTheMinimumDetectableEffectDoesNotGetWorse(t *testing.T) {
	for _, p := range pins {
		order := calibrate.ABAB
		if p.paired {
			order = calibrate.ABBA
		}
		r := calibrate.Run(calibrate.Case{N: p.n, Effect: p.effect, Noise: p.noise, Order: order, Paired: p.paired, Trials: 200, Seed: 11, Options: fast})
		t.Logf("%s, n %d, %.0f%%: detected %.3f", p.name, p.n, p.effect*100, r.Detection())
		if r.Detection() < p.floor {
			t.Errorf("%s, n %d: a %.0f%% slowdown is detected %.3f of the time, the pinned floor is %.2f", p.name, p.n, p.effect*100, r.Detection(), p.floor)
		}
		if r.Improvements > 0 {
			t.Errorf("%s, n %d: a slowdown was called an improvement %d times", p.name, p.n, r.Improvements)
		}
	}
}

func TestPairedBeatsUnpairedOnASharedHost(t *testing.T) {
	c := calibrate.Case{N: 9, Effect: 0.05, Noise: sharedVM(0.01), Trials: 200, Seed: 11, Options: fast}
	u := calibrate.Run(c)
	c.Paired, c.Order = true, calibrate.ABBA
	p := calibrate.Run(c)
	if p.Detection() < 0.95 || u.Detection() > 0.5 {
		t.Fatalf("5%% slowdown on a shared host, n 9: paired %.3f, unpaired %.3f", p.Detection(), u.Detection())
	}
}

func TestAnAATestStaysWithinAlphaAcrossThreeMetrics(t *testing.T) {
	for _, c := range []struct {
		name   string
		paired bool
		order  calibrate.Order
		noise  calibrate.Noise
	}{
		{"unpaired iid", false, calibrate.ABAB, iid(0.03)},
		{"unpaired iid, quantized", false, calibrate.ABAB, calibrate.Noise{CV: 0.01, Quantum: 0.005}},
		{"paired iid", true, calibrate.ABBA, iid(0.03)},
		{"paired shared-VM", true, calibrate.ABBA, sharedVM(0.03)},
		{"paired shared-VM, quantized", true, calibrate.ABBA, calibrate.Noise{CV: 0.01, HostCV: 0.05, Drift: 0.03, Quantum: 0.005}},
	} {
		for _, n := range []int{9, 15} {
			r := calibrate.Run(calibrate.Case{N: n, Noise: c.noise, Order: c.order, Paired: c.paired, Metrics: 3, Trials: aaTrials, Seed: 23, Options: fast})
			t.Logf("%s, n %d: A/A false positives %d/%d", c.name, n, r.AnyChange, r.Trials)
			if r.FalsePositive() > fast.Alpha {
				t.Errorf("%s, n %d: %d of %d A/A trials called a change, %.3f > alpha %.2f", c.name, n, r.AnyChange, r.Trials, r.FalsePositive(), fast.Alpha)
			}
		}
	}
}

func TestRunIsDeterministic(t *testing.T) {
	c := calibrate.Case{N: 9, Effect: 0.02, Noise: iid(0.03), Paired: true, Order: calibrate.ABBA, Metrics: 2, Trials: 50, Seed: 5, Options: fast}
	if a, b := calibrate.Run(c), calibrate.Run(c); a != b {
		t.Fatalf("%+v != %+v", a, b)
	}
}

func TestSeriesAppliesTheEffectAndTheOrder(t *testing.T) {
	a, b := calibrate.Series(rand.New(rand.NewPCG(1, 2)), 4, 0.5, calibrate.Noise{Drift: 0.7}, calibrate.ABBA)
	want := [][2]float64{{1, 1.5 * 1.1}, {1.3, 1.5 * 1.2}, {1.4, 1.5 * 1.5}, {1.7, 1.5 * 1.6}}
	for i, w := range want {
		if d := a[i] - w[0]; d*d > 1e-18 {
			t.Errorf("a[%d] = %v, want %v", i, a[i], w[0])
		}
		if d := b[i] - w[1]; d*d > 1e-18 {
			t.Errorf("b[%d] = %v, want %v", i, b[i], w[1])
		}
	}
}
