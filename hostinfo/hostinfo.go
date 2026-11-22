// Package hostinfo describes the machine a measurement ran on: CPU model, kernel, governor, load and Go version.
package hostinfo

import (
	"os"
	"runtime"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/schema"
)

// Reader reads the description from the proc and sys trees under Root ("/" when empty).
type Reader struct {
	Root string
}

// Read returns what can be read; a missing file leaves its field empty, since the machine may not expose it.
func (r Reader) Read() schema.Env {
	root := r.Root
	if root == "" {
		root = "/"
	}
	read := func(rel string) string {
		raw, err := os.ReadFile(strings.TrimSuffix(root, "/") + "/" + rel)
		if err != nil {
			return ""
		}
		return string(raw)
	}
	env := schema.Env{GoVersion: runtime.Version(), Kernel: strings.TrimSpace(read("proc/sys/kernel/osrelease")), Governor: strings.TrimSpace(read("sys/devices/system/cpu/cpu0/cpufreq/scaling_governor"))}
	for _, line := range strings.Split(read("proc/cpuinfo"), "\n") {
		if k, v, ok := strings.Cut(line, ":"); ok && strings.TrimSpace(k) == "model name" {
			env.CPUModel = strings.TrimSpace(v)
			break
		}
	}
	if f := strings.Fields(read("proc/loadavg")); len(f) > 0 {
		env.Load1, _ = strconv.ParseFloat(f[0], 64)
	}
	return env
}
