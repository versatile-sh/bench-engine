package hostinfo_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/versatile-sh/bench-engine/hostinfo"
)

func put(t *testing.T, root, rel, body string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestReadParsesTheProcAndSysFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, "proc/cpuinfo", "processor : 0\nmodel name\t: Test CPU 9000\n")
	put(t, root, "proc/sys/kernel/osrelease", "7.2.5\n")
	put(t, root, "proc/loadavg", "0.42 0.30 0.20 1/100 999\n")
	put(t, root, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "performance\n")
	env := hostinfo.Reader{Root: root}.Read()
	if env.CPUModel != "Test CPU 9000" || env.Kernel != "7.2.5" || env.Load1 != 0.42 || env.Governor != "performance" || env.GoVersion != runtime.Version() {
		t.Fatalf("%+v", env)
	}
}

func TestReadLeavesMissingFieldsEmpty(t *testing.T) {
	env := hostinfo.Reader{Root: t.TempDir()}.Read()
	if env.CPUModel != "" || env.Governor != "" || env.GoVersion == "" {
		t.Fatalf("%+v", env)
	}
}

func TestFactsReadTheTuningFiles(t *testing.T) {
	root := t.TempDir()
	put(t, root, "sys/devices/system/cpu/cpu0/cpufreq/scaling_governor", "powersave\n")
	put(t, root, "sys/devices/system/cpu/cpufreq/boost", "1\n")
	put(t, root, "sys/devices/system/cpu/smt/active", "0\n")
	put(t, root, "proc/sys/kernel/randomize_va_space", "2\n")
	put(t, root, "proc/sys/kernel/perf_event_paranoid", "2\n")
	put(t, root, "proc/meminfo", "MemTotal: 10 kB\nMemAvailable:    2048 kB\n")
	f := hostinfo.Reader{Root: root}.Facts("0-3")
	if f.Governor != "powersave" || f.Boost != "on" || f.SMT != "off" || f.ASLR != "2" || f.Paranoid != "2" || f.MemAvailKiB != 2048 || f.MeasuredCPUs != "0-3" {
		t.Fatalf("%+v", f)
	}
}

func TestFactsReadIntelNoTurboInverted(t *testing.T) {
	root := t.TempDir()
	put(t, root, "sys/devices/system/cpu/intel_pstate/no_turbo", "1\n")
	if f := (hostinfo.Reader{Root: root}).Facts(""); f.Boost != "off" {
		t.Fatalf("Boost = %q", f.Boost)
	}
}
