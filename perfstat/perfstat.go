// Package perfstat counts hardware events by wrapping a command in perf stat, with the counters written to a private file.
package perfstat

import (
	"fmt"
	"os"
	"os/exec"

	"github.com/versatile-sh/bench-engine/core/counters"
	"github.com/versatile-sh/bench-engine/port"
)

// Counter implements port.Counter on the perf binary named Bin ("perf" when empty), with its files in TempDir.
type Counter struct {
	Bin     string
	TempDir string
}

type counting struct {
	prefix []string
	path   string
	events []string
}

// Start fails when perf is not installed; it never falls back to another source.
func (c Counter) Start(metrics []string) (port.Counting, error) {
	bin := c.Bin
	if bin == "" {
		bin = "perf"
	}
	path, err := exec.LookPath(bin)
	if err != nil {
		return nil, fmt.Errorf("%w: perf is required for %v: %w", counters.ErrUnavailable, metrics, err)
	}
	list, err := counters.Events(metrics)
	if err != nil {
		return nil, err
	}
	f, err := os.CreateTemp(c.TempDir, "bench-perf-*.csv")
	if err != nil {
		return nil, err
	}
	if err := f.Close(); err != nil {
		return nil, err
	}
	return &counting{prefix: []string{path, "stat", "-x,", "-e", list, "-o", f.Name(), "--"}, path: f.Name(), events: metrics}, nil
}

func (c *counting) Prefix() []string { return c.prefix }

func (c *counting) Read() (map[string]int64, error) {
	raw, err := os.ReadFile(c.path)
	if err != nil {
		return nil, err
	}
	return counters.Parse(string(raw), c.events)
}

func (c *counting) Close() { _ = os.Remove(c.path) }
