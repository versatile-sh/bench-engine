package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/gitrepo"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/service"
)

func bisectCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("bisect", errOut)
	var mf measureFlags
	mf.bind(fs, env)
	good := fs.String("good", "", "ref of a commit that is fast")
	bad := fs.String("bad", "", "ref of a commit that is slow")
	build := fs.String("build", "", "shell command that builds the checked-out commit, run through sh -c in the temporary worktree")
	runCmd := fs.String("run", "", "command to measure, run in the temporary worktree")
	metricList := fs.String("metric", "wall", "metrics judged: wall, cpu, rss, instructions, cycles, branch-misses")
	repoDir := fs.String("repo", ".", "repository to walk")
	target := fs.String("target", "bisect", "target name of the history rows")
	runs := fs.Int("runs", 10, "measured runs per commit, at least 9")
	warmup := fs.Int("warmup", 1, "discarded warm-up runs per commit")
	cpus := fs.String("cpus", "0-3", "taskset CPU list, empty for none")
	memory := fs.String("memory", "8G", "MemoryMax of the scope each run executes in, empty for none")
	maxReg := fs.String("max-regression", "5%", "slowdown tolerated before a commit counts as bad")
	alpha := fs.Float64("alpha", 0.05, "significance level of the proof rule")
	resamples := fs.Int("resamples", 10000, "bootstrap resamples")
	format := fs.String("format", "text", "text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	reg, err := parseFraction(*maxReg)
	if err != nil {
		return err
	}
	metrics, err := sample.Select(*metricList)
	if err != nil {
		return err
	}
	runArgv := strings.Fields(*runCmd)
	if *good == "" || *bad == "" || len(runArgv) == 0 || *resamples < 10000 || (*format != "text" && *format != "json") {
		return errors.New("bisect needs -good, -bad, -run, -resamples >= 10000 and -format text or json")
	}
	var hist port.History
	if mf.history != "" {
		hist = historyfile.Store{Path: mf.history}
	}
	ctx := contextOf()
	inv, err := mf.start(ctx, env, "bisect", *target, "bench bisect")
	if err != nil {
		return err
	}
	defer inv.finish(ctx)
	repo := &gitrepo.Repo{Dir: *repoDir, Env: os.Environ()}
	defer func() { _ = repo.Close(ctx) }()
	o := service.BisectOptions{Run: runArgv, Runs: *runs, Warmup: *warmup, CPUs: *cpus, Memory: *memory, Metrics: metrics, Hist: hist,
		Proof: verdict.Options{MaxRegression: reg, Alpha: *alpha, Resamples: *resamples, Seed: mf.seed}}
	if *build != "" {
		o.Build = []string{"sh", "-c", *build}
	}
	res, err := inv.engine.Bisect(ctx, repo, inv.meta, *good, *bad, o)
	if *format == "json" && err == nil {
		return json.NewEncoder(out).Encode(res)
	}
	printBisect(out, res, o.Proof)
	return err
}

func printBisect(out io.Writer, res service.BisectResult, o verdict.Options) {
	fmt.Fprintf(out, "good %s, bad %s, %d commits between\nproof at each commit: against good, a regression needs the 95%% bootstrap CI of the ratio to exclude %.3f and the Holm-corrected Mann-Whitney p < %g\nassumption: the range is monotonic, once a commit is slower every later one is (asv find's assumption); a regression that comes and goes is not found\n\n", res.Good, res.Bad, res.Commits, o.Threshold(), o.Alpha)
	fmt.Fprintf(out, "%-14s %6s %-8s %-6s %s\n", "commit", "index", "source", "bad", "evidence")
	for _, s := range res.Steps {
		src := "measured"
		if s.Cached {
			src = "history"
		}
		var ev []string
		for _, r := range s.Results {
			ev = append(ev, fmt.Sprintf("%s %.3fx [%.3f, %.3f] %s", r.Name, r.Ratio, r.Lo, r.Hi, r.Class))
		}
		fmt.Fprintf(out, "%-14s %6d %-8s %-6v %s\n", s.Commit, s.Index, src, s.Bad, strings.Join(ev, "; "))
	}
	if res.First != "" {
		fmt.Fprintf(out, "\nfirst bad commit: %s %s\n", res.First, res.Subject)
	}
}
