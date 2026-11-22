// Package counters maps hardware-counter metrics to perf events and parses the CSV that perf stat -x, writes.
package counters

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var events = map[string]string{"instructions": "instructions", "cycles": "cycles", "branch_misses": "branch-misses"}

// Events returns the perf event list for metrics, counting user space only, such as instructions:u,cycles:u.
func Events(metrics []string) (string, error) {
	var list []string
	for _, m := range metrics {
		e, ok := events[m]
		if !ok {
			return "", fmt.Errorf("%q is not a hardware counter metric", m)
		}
		list = append(list, e+":u")
	}
	return strings.Join(list, ","), nil
}

// ErrUnavailable marks counters the machine cannot provide: perf wrote nothing, or reported an event as not supported or not counted.
var ErrUnavailable = errors.New("hardware counters unavailable")

// Parse reads the CSV of perf stat -x, for metrics and returns one total per metric; any missing or uncounted event is an error.
// Comment and blank lines are skipped, hybrid names such as cpu_core/instructions/u fold into one total.
func Parse(raw string, metrics []string) (map[string]int64, error) {
	byEvent := map[string]string{}
	for _, m := range metrics {
		byEvent[events[m]] = m
	}
	out := map[string]int64{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, ",")
		if len(f) < 3 {
			return nil, fmt.Errorf("perf stat line %q has no event field", line)
		}
		metric, ok := byEvent[baseEvent(f[2])]
		if !ok {
			continue
		}
		v := strings.TrimSpace(f[0])
		if strings.HasPrefix(v, "<") {
			return nil, fmt.Errorf("%w: %s reported %s; the CPU or VM exposes no such PMU event", ErrUnavailable, f[2], v)
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil {
			return nil, fmt.Errorf("perf stat value %q of %s: %w", v, f[2], err)
		}
		out[metric] += n
	}
	for _, m := range metrics {
		if _, ok := out[m]; !ok {
			return nil, fmt.Errorf("%w: perf stat reported no %s; perf may have failed to start (check perf_event_paranoid <= 2, run bench doctor)", ErrUnavailable, m)
		}
	}
	return out, nil
}

func baseEvent(name string) string {
	name = strings.TrimSpace(name)
	if parts := strings.Split(name, "/"); len(parts) > 1 {
		name = parts[1]
	}
	base, _, _ := strings.Cut(name, ":")
	return base
}
