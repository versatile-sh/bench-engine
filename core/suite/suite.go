// Package suite parses benchmark suite files and builds the wrapped command line of one run.
package suite

import (
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/schema"
)

// Parse reads a suite file's bytes, expands ${VAR} in every string field through lookup, fails on an unset variable and resolves dir against baseDir.
func Parse(raw []byte, baseDir string, lookup func(string) (string, bool)) (schema.Suite, error) {
	var s schema.Suite
	if err := json.Unmarshal(raw, &s); err != nil {
		return schema.Suite{}, err
	}
	if err := expand(&s, lookup); err != nil {
		return schema.Suite{}, err
	}
	if len(s.Commands) == 0 || s.Runs < 1 {
		return schema.Suite{}, errors.New("a suite needs commands and runs >= 1")
	}
	for metric, spec := range s.Policies {
		if _, err := policy.Parse(spec); err != nil {
			return schema.Suite{}, fmt.Errorf("policies.%s: %w", metric, err)
		}
	}
	if !filepath.IsAbs(s.Dir) {
		s.Dir = filepath.Join(baseDir, s.Dir)
	}
	return s, nil
}

// Threads counts the CPUs of a taskset list such as "0-3" or "0,2", so runtimes can be told how many to use.
func Threads(cpus string) int {
	n := 0
	for _, part := range strings.Split(cpus, ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		a, errA := strconv.Atoi(strings.TrimSpace(lo))
		if errA != nil {
			continue
		}
		b := a
		if isRange {
			if v, err := strconv.Atoi(strings.TrimSpace(hi)); err == nil {
				b = v
			}
		}
		if b >= a {
			n += b - a + 1
		}
	}
	return n
}

// Contains reports whether a taskset list such as "0-3" or "0,2" holds the CPU n; an empty list means every CPU.
func Contains(cpus string, n int) bool {
	if strings.TrimSpace(cpus) == "" {
		return true
	}
	for _, part := range strings.Split(cpus, ",") {
		lo, hi, isRange := strings.Cut(part, "-")
		a, errA := strconv.Atoi(strings.TrimSpace(lo))
		b, errB := strconv.Atoi(strings.TrimSpace(hi))
		if errA != nil || (isRange && errB != nil) || !isRange {
			b = a
		}
		if errA == nil && n >= a && n <= b {
			return true
		}
	}
	return false
}

// Wrap prefixes argv with the memory ceiling, the CPU pinning and the niceness, so every child inherits the same budget.
func Wrap(s schema.Suite, cpus string, argv []string) []string {
	var out []string
	if s.Memory != "" {
		out = append(out, "systemd-run", "--user", "--scope", "-q", "-p", "MemoryMax="+s.Memory, "-p", "MemorySwapMax=0", "--")
	}
	if cpus != "" {
		out = append(out, "taskset", "-c", cpus)
	}
	if s.Nice != 0 {
		out = append(out, "nice", "-n", fmt.Sprint(s.Nice))
	}
	return append(out, argv...)
}

// Env returns the suite environment plus the thread-count variables for cpus.
func Env(s schema.Suite, cpus string) []string {
	n := Threads(cpus)
	if n == 0 {
		return s.Env
	}
	return append(append([]string{}, s.Env...), fmt.Sprintf("GOMAXPROCS=%d", n), fmt.Sprintf("RAYON_NUM_THREADS=%d", n))
}
