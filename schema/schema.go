// Package schema holds the data every layer shares: one measured run, a benchmark suite and a history row.
package schema

import (
	"slices"
	"time"
)

// Sample is one run: wall clock, user and system CPU, the peak resident set of the largest process in KiB, the exit code
// and the hardware counters (instructions, cycles, branch_misses) when the run was counted.
type Sample struct {
	Wall      time.Duration
	User      time.Duration
	Sys       time.Duration
	MaxRSSKiB int64
	Exit      int
	Counters  map[string]int64
}

// Suite is a benchmark file: commands run one after another in one directory, each warmed up then measured.
type Suite struct {
	Name     string            `json:"name"`
	Dir      string            `json:"dir"`
	Env      []string          `json:"env"`
	CPUs     string            `json:"cpus"`
	CPUSets  []string          `json:"cpu_sets"`
	Memory   string            `json:"memory_max"`
	Timeout  int               `json:"timeout_s"`
	Nice     int               `json:"nice"`
	Counters []string          `json:"counters"`
	Policies map[string]string `json:"policies"`
	Warmup   int               `json:"warmup"`
	Runs     int               `json:"runs"`
	Commands []Command         `json:"commands"`
}

// Command is one measured tool: its argv, the paths deleted and the reset_cmd run before its cold runs, how many cold runs, its tier and its accepted exits.
type Command struct {
	Name     string   `json:"name"`
	Version  string   `json:"version"`
	Argv     []string `json:"argv"`
	Reset    []string `json:"reset"`
	Tier     string   `json:"tier"`
	OkExit   []int    `json:"ok_exit"`
	ColdRuns int      `json:"cold_runs"`
	ResetCmd []string `json:"reset_cmd"`
}

// Accepts reports whether an exit code is a valid result of the command: ok_exit, or 0 and 1 when the list is empty.
// A signal death reports -1 and is never valid.
func (c Command) Accepts(exit int) bool {
	if len(c.OkExit) == 0 {
		return exit == 0 || exit == 1
	}
	return slices.Contains(c.OkExit, exit)
}

// Sets returns the CPU lists every command runs on: cpu_sets when given, else the single cpus value.
func (s Suite) Sets() []string {
	if len(s.CPUSets) > 0 {
		return s.CPUSets
	}
	return []string{s.CPUs}
}

// Env describes the machine and the moment of a measurement.
type Env struct {
	CPUModel       string  `json:"cpu_model,omitempty"`
	Cores          int     `json:"cores,omitempty"`
	Kernel         string  `json:"kernel,omitempty"`
	Governor       string  `json:"governor,omitempty"`
	Load1          float64 `json:"load1"`
	MemAvailBefore int64   `json:"mem_avail_before_kib"`
	MemAvailAfter  int64   `json:"mem_avail_after_kib"`
	GoVersion      string  `json:"go_version,omitempty"`
	BenchVersion   string  `json:"bench_version,omitempty"`
}

// Row is one line of a history file: one measured tool on one target in one mode, with the raw samples the gate tests need.
type Row struct {
	Date         string               `json:"date"`
	RunID        string               `json:"run_id"`
	Session      string               `json:"session"`
	Commit       string               `json:"commit"`
	Tool         string               `json:"tool"`
	ToolVersion  string               `json:"tool_version,omitempty"`
	Target       string               `json:"target"`
	TargetCommit string               `json:"target_commit,omitempty"`
	Mode         string               `json:"mode"`
	CPUs         string               `json:"cpus,omitempty"`
	Runs         int                  `json:"runs"`
	MedianS      float64              `json:"median_s"`
	MinS         float64              `json:"min_s"`
	CI95         [2]float64           `json:"ci95"`
	CPUS         float64              `json:"cpu_s"`
	RSSMB        float64              `json:"rss_mb"`
	WallS        []float64            `json:"samples_s"`
	CPUSamplesS  []float64            `json:"cpu_samples_s,omitempty"`
	RSSKiB       []float64            `json:"rss_samples_kib,omitempty"`
	Counters     map[string][]float64 `json:"counters,omitempty"`
	BaselineTool string               `json:"baseline_tool,omitempty"`
	Ratio        float64              `json:"ratio,omitempty"`
	RatioCI95    *[2]float64          `json:"ratio_ci95,omitempty"`
	Env          Env                  `json:"env"`
	Outcome      string               `json:"outcome,omitempty"`
	Source       string               `json:"source"`
	Note         string               `json:"note,omitempty"`
}
