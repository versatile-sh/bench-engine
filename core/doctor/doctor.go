// Package doctor judges the settings of a machine for benchmarking: governor, boost, SMT, ASLR, CPU 0, perf access, load, memory and noise.
package doctor

import (
	"fmt"
	"math"
	"strings"

	"github.com/versatile-sh/bench-engine/core/suite"
)

// Facts are what was read from the machine; an empty string or a negative number means it could not be read.
type Facts struct {
	Governor     string  `json:"governor"`
	Boost        string  `json:"boost"`
	SMT          string  `json:"smt"`
	ASLR         string  `json:"aslr"`
	Paranoid     string  `json:"perf_event_paranoid"`
	PerfPath     string  `json:"perf"`
	Load1        float64 `json:"load1"`
	MemAvailKiB  int64   `json:"mem_avail_kib"`
	MeasuredCPUs string  `json:"measured_cpus"`
	CV           float64 `json:"-"`
	PilotRuns    int     `json:"pilot_runs"`
	PilotError   string  `json:"pilot_error,omitempty"`
}

// Options set the thresholds of the warnings.
type Options struct {
	MinMemKiB int64
	CVWarn    float64
}

// Finding is one line of the report: OK, WARN or INFO when the setting could not be read.
type Finding struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Status string `json:"status"`
	Advice string `json:"advice,omitempty"`
}

// Evaluate turns facts into findings in a fixed order; a warning never changes the exit status of the command.
func Evaluate(f Facts, o Options) []Finding {
	var out []Finding
	add := func(name, value string, bad bool, advice string) {
		status := "ok"
		switch {
		case value == "":
			status, value = "info", "unreadable"
		case bad:
			status = "warn"
		default:
			advice = ""
		}
		out = append(out, Finding{name, value, status, advice})
	}
	add("governor", f.Governor, f.Governor != "performance", "set the performance governor: cpupower frequency-set -g performance")
	add("turbo/boost", f.Boost, f.Boost == "on", "frequency changes under load add noise: disable boost")
	add("SMT", f.SMT, f.SMT == "on", "a sibling thread shares the core: disable SMT or keep the sibling idle")
	add("ASLR", aslr(f.ASLR), f.ASLR != "" && f.ASLR != "0", "address layout varies between runs: run under setarch -R")
	cpu0 := "not in the measured set"
	if suite.Contains(f.MeasuredCPUs, 0) {
		cpu0 = "in the measured set"
	}
	add("CPU 0", cpu0, suite.Contains(f.MeasuredCPUs, 0), "CPU 0 carries most interrupts and background work: pin to other CPUs")
	add("perf_event_paranoid", f.Paranoid, paranoidTooHigh(f.Paranoid), "needs 2 or lower to count your own processes: instruction counts are unavailable")
	perf := f.PerfPath
	if perf == "" {
		perf = "not installed"
	}
	add("perf", perf, f.PerfPath == "", "instruction counts need the perf tool")
	add("load average", fmt.Sprintf("%.2f", f.Load1), f.Load1 > 0.5*float64(max(1, suite.Threads(f.MeasuredCPUs))), "the machine is busy: wait or stop other work")
	add("available memory", fmt.Sprintf("%d MiB", f.MemAvailKiB>>10), f.MemAvailKiB < o.MinMemKiB, "below the minimum: runs would be refused")
	return append(out, pilot(f, o))
}

func pilot(f Facts, o Options) Finding {
	switch {
	case f.PilotError != "":
		return Finding{"pilot run", f.PilotError, "warn", "the pilot could not run, so noise is unknown"}
	case f.PilotRuns == 0:
		return Finding{"pilot run", "skipped", "info", ""}
	case math.IsNaN(f.CV):
		return Finding{"pilot run", "no spread", "info", ""}
	}
	value := fmt.Sprintf("CV %.1f%% over %d runs", f.CV*100, f.PilotRuns)
	if f.CV > o.CVWarn {
		return Finding{"pilot run", value, "warn", fmt.Sprintf("above %.1f%%: this machine is too noisy for small differences", o.CVWarn*100)}
	}
	return Finding{"pilot run", value, "ok", ""}
}

func aslr(v string) string {
	switch v {
	case "":
		return ""
	case "0":
		return "off"
	}
	return "on (" + v + ")"
}

func paranoidTooHigh(v string) bool {
	var n int
	_, err := fmt.Sscanf(strings.TrimSpace(v), "%d", &n)
	return err == nil && n > 2
}
