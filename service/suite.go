package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

// Step is one run of a suite, reported as it ends; Dropped marks a run whose exit is not accepted.
type Step struct {
	Suite    string
	Command  schema.Command
	CPUs     string
	Label    string
	Sample   schema.Sample
	Dropped  bool
	TimedOut bool
}

// RunOptions tune RunSuite: where the last output of every command goes and who hears of each step.
type RunOptions struct {
	OutDir string
	OnStep func(Step)
}

// Result is what one command measured on one CPU set, with the memory available before and after.
type Result struct {
	Command   schema.Command
	CPUs      string
	Warm      []schema.Sample
	Cold      []schema.Sample
	Failed    int
	ColdN     int
	MemBefore int64
	MemAfter  int64
}

// RunSuite measures every command on every CPU set: cold runs after a reset, warm-up runs, then the measured runs.
// A failing command does not stop the others; the errors are joined.
func (e Engine) RunSuite(ctx context.Context, s schema.Suite, o RunOptions) ([]Result, error) {
	var results []Result
	var failures []error
	for _, c := range s.Commands {
		for _, cpus := range s.Sets() {
			r, err := e.runCommand(ctx, s, c, cpus, o)
			if err != nil {
				failures = append(failures, fmt.Errorf("%s: %w", c.Name, err))
				continue
			}
			results = append(results, r)
		}
	}
	return results, errors.Join(failures...)
}

func (e Engine) runCommand(ctx context.Context, s schema.Suite, c schema.Command, cpus string, o RunOptions) (Result, error) {
	res := Result{Command: c, CPUs: cpus, MemBefore: e.Available(ctx)}
	step := func(label, outPath string, bucket *[]schema.Sample) error {
		sink := io.Discard
		if outPath != "" && e.Create != nil {
			f, err := e.Create(outPath)
			if err != nil {
				return err
			}
			defer f.Close()
			sink = f
		}
		sm, timedOut, err := e.Once(ctx, s, c.Argv, cpus, sink)
		if err != nil {
			return err
		}
		dropped := !c.Accepts(sm.Exit)
		if o.OnStep != nil {
			o.OnStep(Step{Suite: s.Name, Command: c, CPUs: cpus, Label: label, Sample: sm, Dropped: dropped, TimedOut: timedOut})
		}
		if timedOut {
			return fmt.Errorf("cpus=%s: timed out after %ds, no valid sample", cpus, s.Timeout)
		}
		switch {
		case dropped:
			res.Failed++
		case bucket != nil:
			*bucket = append(*bucket, sm)
		}
		return nil
	}
	switch {
	case c.ColdRuns > 0:
		res.ColdN = c.ColdRuns
		for i := 1; i <= c.ColdRuns; i++ {
			if err := e.reset(ctx, s, c); err != nil {
				return Result{}, err
			}
			if err := step("cold"+strconv.Itoa(i), "", &res.Cold); err != nil {
				return Result{}, err
			}
		}
	case len(c.Reset)+len(c.ResetCmd) > 0:
		res.ColdN = 1
		if err := e.reset(ctx, s, c); err != nil {
			return Result{}, err
		}
	}
	for run := -s.Warmup; run < s.Runs; run++ {
		var bucket *[]schema.Sample
		if run >= 0 {
			bucket = &res.Warm
		}
		if err := step(strconv.Itoa(run), lastOutputPath(o.OutDir, c.Name, cpus, run == s.Runs-1), bucket); err != nil {
			return Result{}, err
		}
	}
	if len(res.Warm) == 0 {
		return Result{}, fmt.Errorf("cpus=%s: no valid sample (%d failed runs)", cpus, res.Failed)
	}
	res.MemAfter = e.Available(ctx)
	return res, nil
}

func (e Engine) reset(ctx context.Context, s schema.Suite, c schema.Command) error {
	for _, p := range c.Reset {
		if !filepath.IsAbs(p) {
			p = filepath.Join(s.Dir, p)
		}
		if err := e.RemoveAll(p); err != nil {
			return err
		}
	}
	if len(c.ResetCmd) == 0 {
		return nil
	}
	var out strings.Builder
	rctx, cancel := runContext(ctx, s.Timeout)
	defer cancel()
	sm, err := e.Runner.Run(rctx, port.Request{Dir: s.Dir, Env: s.Env, Out: &out, Argv: c.ResetCmd})
	if err != nil {
		return fmt.Errorf("reset_cmd %v: %w", c.ResetCmd, err)
	}
	if sm.Exit != 0 {
		return fmt.Errorf("reset_cmd %v: exit %d: %s", c.ResetCmd, sm.Exit, strings.TrimSpace(out.String()))
	}
	return nil
}

func lastOutputPath(outDir, name, cpus string, last bool) string {
	if outDir == "" || !last {
		return ""
	}
	return filepath.Join(outDir, name+"-cpus"+strings.ReplaceAll(cpus, ",", "_")+".txt")
}
