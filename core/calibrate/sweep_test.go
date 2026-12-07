package calibrate_test

import (
	"flag"
	"fmt"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/calibrate"
	"github.com/versatile-sh/bench-engine/core/verdict"
)

var sweep = flag.Int("calibrate.trials", 0, "trials per cell of the printed calibration sweep at production resamples; 0 runs a 2-trial smoke pass")

var production = verdict.Options{Alpha: 0.05, Resamples: 10000}

func TestSweep(t *testing.T) {
	trials, o := *sweep, production
	if trials == 0 {
		trials, o = 2, fast
	}
	var sb strings.Builder
	fmt.Fprintf(&sb, "\nmethod   order host  CV   n   A/A-fwer  1%%     2%%     5%%     10%%\n")
	for _, m := range []struct {
		name   string
		paired bool
		order  calibrate.Order
		host   float64
		drift  float64
	}{
		{"unpaired", false, calibrate.ABAB, 0, 0},
		{"paired", true, calibrate.ABBA, 0, 0},
		{"unpaired", false, calibrate.ABAB, 0.05, 0.03},
		{"paired", true, calibrate.ABAB, 0.05, 0.03},
		{"paired", true, calibrate.ABBA, 0.05, 0.03},
	} {
		for _, cv := range []float64{0.01, 0.03, 0.08} {
			for _, n := range []int{9, 15} {
				nz := calibrate.Noise{CV: cv, HostCV: m.host, Drift: m.drift}
				aa := calibrate.Run(calibrate.Case{N: n, Noise: nz, Order: m.order, Paired: m.paired, Metrics: 3, Trials: trials, Seed: 7, Options: o})
				fmt.Fprintf(&sb, "%-8s %-5s %4.0f%% %3.0f%% %3d  %6.3f", m.name, m.order, m.host*100, cv*100, n, aa.FalsePositive())
				for _, e := range []float64{0.01, 0.02, 0.05, 0.10} {
					r := calibrate.Run(calibrate.Case{N: n, Effect: e, Noise: nz, Order: m.order, Paired: m.paired, Trials: trials, Seed: 11, Options: o})
					fmt.Fprintf(&sb, "  %5.3f", r.Detection())
				}
				sb.WriteString("\n")
			}
		}
	}
	t.Log(sb.String())
}
