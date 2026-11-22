package doctor_test

import (
	"math"
	"testing"

	"github.com/versatile-sh/bench-engine/core/doctor"
)

func byName(fs []doctor.Finding) map[string]doctor.Finding {
	m := map[string]doctor.Finding{}
	for _, f := range fs {
		m[f.Name] = f
	}
	return m
}

func TestEvaluateWarnsOnEverySettingThatAddsNoise(t *testing.T) {
	got := byName(doctor.Evaluate(doctor.Facts{
		Governor: "powersave", Boost: "on", SMT: "on", ASLR: "2", Paranoid: "3", MeasuredCPUs: "0-3",
		Load1: 3, MemAvailKiB: 1 << 20, PilotRuns: 10, CV: 0.2,
	}, doctor.Options{MinMemKiB: 10 << 20, CVWarn: 0.05}))
	for _, name := range []string{"governor", "turbo/boost", "SMT", "ASLR", "CPU 0", "perf_event_paranoid", "perf", "load average", "available memory", "pilot run"} {
		if got[name].Status != "warn" {
			t.Errorf("%s = %+v, want a warning", name, got[name])
		}
	}
}

func TestEvaluateAcceptsATunedMachine(t *testing.T) {
	fs := doctor.Evaluate(doctor.Facts{
		Governor: "performance", Boost: "off", SMT: "off", ASLR: "0", Paranoid: "2", PerfPath: "/usr/bin/perf", MeasuredCPUs: "4-7",
		Load1: 0.1, MemAvailKiB: 20 << 20, PilotRuns: 10, CV: 0.01,
	}, doctor.Options{MinMemKiB: 10 << 20, CVWarn: 0.05})
	for _, f := range fs {
		if f.Status != "ok" || f.Advice != "" {
			t.Errorf("%+v", f)
		}
	}
}

func TestEvaluateReportsWhatItCannotRead(t *testing.T) {
	got := byName(doctor.Evaluate(doctor.Facts{CV: math.NaN(), MeasuredCPUs: "1"}, doctor.Options{}))
	if got["governor"].Status != "info" || got["pilot run"].Value != "skipped" {
		t.Fatalf("%+v", got)
	}
	failed := byName(doctor.Evaluate(doctor.Facts{PilotError: "boom"}, doctor.Options{}))
	if failed["pilot run"].Status != "warn" {
		t.Fatalf("%+v", failed["pilot run"])
	}
	spread := byName(doctor.Evaluate(doctor.Facts{PilotRuns: 3, CV: math.NaN()}, doctor.Options{}))
	if spread["pilot run"].Value != "no spread" {
		t.Fatalf("%+v", spread["pilot run"])
	}
}
