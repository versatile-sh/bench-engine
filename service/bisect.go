package service

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/versatile-sh/bench-engine/core/bisect"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

// BisectOptions describe a bisection: the build and run commands, the runs and warm-up of each commit, the metrics and the proof thresholds.
type BisectOptions struct {
	Build   []string
	Run     []string
	Runs    int
	Warmup  int
	CPUs    string
	Memory  string
	Metrics []sample.Metric
	Proof   verdict.Options
	Hist    port.History
}

// BisectStep is one commit that was judged: its position in the range, whether its samples came from the history and the evidence against good.
type BisectStep struct {
	Commit  string           `json:"commit"`
	Index   int              `json:"index"`
	Cached  bool             `json:"cached"`
	Bad     bool             `json:"bad"`
	Results []verdict.Result `json:"results"`
}

// BisectResult is the first commit proven slower than good, under the assumption that the range is monotonic.
type BisectResult struct {
	Good       string       `json:"good"`
	Bad        string       `json:"bad"`
	Commits    int          `json:"commits"`
	First      string       `json:"first"`
	FirstIndex int          `json:"first_index"`
	Subject    string       `json:"subject"`
	Steps      []BisectStep `json:"steps"`
}

type bisection struct {
	e     Engine
	repo  port.Repo
	m     Meta
	o     BisectOptions
	note  string
	rows  map[string]schema.Row
	steps []BisectStep
	cache []schema.Row
	good  schema.Row
}

// Bisect walks the commits between good and bad with git, builds and measures each one it must judge, and finds the first one the proof rule
// calls a regression against good. Rows already in the history for the same commit, target, run command and metrics are reused.
// It assumes the range is monotonic (asv find's assumption): a commit proven slower stays slower, so a regression that comes and goes is not found.
func (e Engine) Bisect(ctx context.Context, repo port.Repo, m Meta, goodRef, badRef string, o BisectOptions) (BisectResult, error) {
	if o.Runs < verdict.MinSamples {
		return BisectResult{}, fmt.Errorf("bisect needs at least %d runs per commit for the proof rule, got %d", verdict.MinSamples, o.Runs)
	}
	b := &bisection{e: e, repo: repo, m: m, o: o, rows: map[string]schema.Row{}}
	b.note = fmt.Sprintf("run: %s | metrics: %s | runs: %d", strings.Join(o.Run, " "), metricNames(o.Metrics), o.Runs)
	if o.Hist != nil {
		var err error
		if b.cache, err = o.Hist.Read(); err != nil {
			b.cache = nil
		}
	}
	good, err := repo.Resolve(ctx, goodRef)
	if err != nil {
		return BisectResult{}, err
	}
	bad, err := repo.Resolve(ctx, badRef)
	if err != nil {
		return BisectResult{}, err
	}
	commits, err := repo.Range(ctx, good, bad)
	if err != nil {
		return BisectResult{}, err
	}
	if b.good, _, err = b.row(ctx, good); err != nil {
		return BisectResult{}, fmt.Errorf("good %s: %w", good, err)
	}
	last := len(commits) - 1
	isBad, err := b.judge(ctx, commits, last)
	if err != nil {
		return BisectResult{}, err
	}
	res := BisectResult{Good: good, Bad: bad, Commits: len(commits)}
	if !isBad {
		res.Steps = b.steps
		return res, errors.New("bad is not proven slower than good: there is nothing to bisect")
	}
	first, err := bisect.First(len(commits), func(i int) (bool, error) { return b.judge(ctx, commits, i) })
	if err != nil {
		res.Steps = b.steps
		return res, err
	}
	res.First, res.FirstIndex, res.Steps = commits[first], first, b.steps
	res.Subject, _ = repo.Subject(ctx, commits[first])
	return res, nil
}

func metricNames(ms []sample.Metric) string {
	names := make([]string, len(ms))
	for i, m := range ms {
		names[i] = m.Name
	}
	return strings.Join(names, ",")
}

func (b *bisection) judge(ctx context.Context, commits []string, i int) (bool, error) {
	row, cached, err := b.row(ctx, commits[i])
	if err != nil {
		return false, fmt.Errorf("commit %s: %w", commits[i], err)
	}
	rs := make([]verdict.Result, 0, len(b.o.Metrics))
	for _, m := range b.o.Metrics {
		rs = append(rs, verdict.Evaluate(m.Name, m.Row(b.good), m.Row(row), b.o.Proof))
	}
	verdict.Decide(rs, b.o.Proof)
	bad := false
	for _, r := range rs {
		if r.Class == verdict.Insufficient {
			return false, fmt.Errorf("commit %s: only %d valid runs, %d are needed per side: raise -runs or fix the failing runs", commits[i], r.NB, verdict.MinSamples)
		}
		bad = bad || r.Class == verdict.Regression
	}
	b.steps = append(b.steps, BisectStep{Commit: commits[i], Index: i, Cached: cached, Bad: bad, Results: rs})
	return bad, nil
}

func (b *bisection) row(ctx context.Context, commit string) (schema.Row, bool, error) {
	if r, ok := b.rows[commit]; ok {
		return r, true, nil
	}
	for _, r := range b.cache {
		if r.Tool == "bisect" && r.Target == b.m.Target && r.Commit == commit && r.Note == b.note && r.Mode == "warm" && b.has(r) {
			b.rows[commit] = r
			return r, true, nil
		}
	}
	r, err := b.measure(ctx, commit)
	if err != nil {
		return schema.Row{}, false, err
	}
	b.rows[commit] = r
	if b.o.Hist != nil {
		if err := b.o.Hist.Append(r); err != nil {
			return schema.Row{}, false, err
		}
	}
	return r, false, nil
}

func (b *bisection) has(r schema.Row) bool {
	for _, m := range b.o.Metrics {
		if len(m.Row(r)) < verdict.MinSamples {
			return false
		}
	}
	return true
}

func (b *bisection) measure(ctx context.Context, commit string) (schema.Row, error) {
	dir, err := b.repo.Checkout(ctx, commit)
	if err != nil {
		return schema.Row{}, err
	}
	if len(b.o.Build) > 0 {
		tail := &tailWriter{}
		sm, err := b.e.Runner.Run(ctx, port.Request{Dir: dir, Out: tail, Argv: b.o.Build})
		if err != nil {
			return schema.Row{}, fmt.Errorf("build: %w", err)
		}
		if sm.Exit != 0 {
			return schema.Row{}, fmt.Errorf("build exited %d: %s", sm.Exit, tail.String())
		}
	}
	s := schema.Suite{Name: "bisect", Dir: dir, CPUs: b.o.CPUs, Memory: b.o.Memory, Nice: 19, Counters: sample.CounterNames(b.o.Metrics)}
	var valid []schema.Sample
	for run := -b.o.Warmup; run < b.o.Runs; run++ {
		sm, _, err := b.e.Once(ctx, s, b.o.Run, b.o.CPUs, nil)
		if err != nil {
			return schema.Row{}, err
		}
		if run >= 0 && sm.Exit == 0 {
			valid = append(valid, sm)
		}
	}
	if len(valid) == 0 {
		return schema.Row{}, errors.New("every run of the command failed")
	}
	m := b.m
	m.Commit, m.Note = commit, b.note
	return Row(m, "bisect", "", "warm", b.o.CPUs, valid), nil
}

