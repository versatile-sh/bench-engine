// Package hostinfo describes the machine a measurement ran on: CPU model, kernel, governor, load and Go version.
package hostinfo

import (
	"math"
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/core/doctor"
	"github.com/versatile-sh/bench-engine/meminfo"
	"github.com/versatile-sh/bench-engine/schema"
)

// Reader reads the description from the proc and sys trees under Root ("/" when empty).
type Reader struct {
	Root string
}

func (r Reader) file(rel string) string {
	root := r.Root
	if root == "" {
		root = "/"
	}
	raw, err := os.ReadFile(strings.TrimSuffix(root, "/") + "/" + rel)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

// Read returns what can be read; a missing file leaves its field empty, since the machine may not expose it.
func (r Reader) Read() schema.Env {
	env := schema.Env{GoVersion: runtime.Version(), Kernel: r.file("proc/sys/kernel/osrelease"), Governor: r.file("sys/devices/system/cpu/cpu0/cpufreq/scaling_governor")}
	for _, line := range strings.Split(r.file("proc/cpuinfo"), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			env.CPUModel = strings.TrimSpace(v)
			break
		}
	}
	if f := strings.Fields(r.file("proc/loadavg")); len(f) > 0 {
		env.Load1, _ = strconv.ParseFloat(f[0], 64)
	}
	return env
}

// Facts reads the tuning the doctor judges: governor, boost, SMT, ASLR, perf_event_paranoid, load and available memory.
func (r Reader) Facts(measuredCPUs string) doctor.Facts {
	env := r.Read()
	f := doctor.Facts{Governor: env.Governor, Load1: env.Load1, MeasuredCPUs: measuredCPUs, SMT: onOff(r.file("sys/devices/system/cpu/smt/active"), "1"), ASLR: r.file("proc/sys/kernel/randomize_va_space"), Paranoid: r.file("proc/sys/kernel/perf_event_paranoid"), CV: math.NaN()}
	switch {
	case r.file("sys/devices/system/cpu/intel_pstate/no_turbo") != "":
		f.Boost = onOff(r.file("sys/devices/system/cpu/intel_pstate/no_turbo"), "0")
	default:
		f.Boost = onOff(r.file("sys/devices/system/cpu/cpufreq/boost"), "1")
	}
	root := r.Root
	if root == "" {
		root = "/"
	}
	f.MemAvailKiB, _ = meminfo.Gauge{Path: strings.TrimSuffix(root, "/") + "/proc/meminfo"}.AvailableKiB()
	return f
}

func onOff(raw, on string) string {
	switch raw {
	case "":
		return ""
	case on:
		return "on"
	}
	return "off"
}
