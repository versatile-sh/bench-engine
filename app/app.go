// Package app wires the bench command line to the engine: flags, adapters, logs and the exit-code contract.
package app

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/flock"
	"github.com/versatile-sh/bench-engine/hostinfo"
	"github.com/versatile-sh/bench-engine/meminfo"
	"github.com/versatile-sh/bench-engine/perfstat"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/process"
	"github.com/versatile-sh/bench-engine/service"
)

// Version is the bench version recorded in every history row.
const Version = "0.2.0"

// ErrRegression is returned by gate when a regression is proven, so main exits with status 1; every other error exits 2.
var ErrRegression = errors.New("regression proven")

const usage = `usage:
  bench run [-metric instructions,cycles,branch-misses] [-out dir] [-history file] [-session id] [-commit sha] suite.json
  bench compare -a "cmd A" -b "cmd B" [-metric wall,cpu,rss|instructions,cycles,branch-misses] [-runs N] [-warmup W] [-cpus 0-3] [-memory 8G] [-seed S] [-history file] [-format text|json|markdown]
  bench gate -history file -baseline <session|commit> -current <session|commit> [-max-regression 5%] [-alpha 0.05] [-policy metric=spec]... [-suite suite.json] [-format text|json|markdown]
  bench bisect -good ref -bad ref -build "cmd" -run "cmd" [-metric wall] [-repo dir] [-runs 10] [-history file] [-format text|json]
  bench changes -history file -target id [-metric wall] [-min-size 5] [-permutations 499] [-alpha 0.01] [-seed S] [-format text|json]
  bench history -file f [-session s] [-format table|json | -export hyperfine-json|github-benchmark]
  bench detect [file.csv]
  bench doctor [-cpus 0-3] [-cmd "seq 1 300000"] [-runs 10] [-cv-warn 5%] [-no-pilot] [-format text|json]
  bench experiment run -name n -control "cmd" -candidate "cmd" [-compare stdout|exit|json-set|lines-set] [-history file] [-log file] [-seed S] [-- args]
  bench experiment report -history file -name n [-candidate c] [-alpha 0.05] [-format text|json]
measuring commands also take: [-lock path] [-lock-wait 30m] [-min-mem 10G] [-log file]
  [-metrics-file file]
exit status: 0 ok, 1 regression proven, 2 error`

// Env is what the composition root reads from the process; tests replace it.
type Env struct {
	Now    port.Clock
	Lookup func(string) (string, bool)
	Home   string
	Stdin  io.Reader
}

// Main runs bench with the real environment; out receives results, errOut receives diagnostics.
func Main(args []string, out, errOut io.Writer) error {
	home, _ := os.UserHomeDir()
	return Run(Env{Now: time.Now, Lookup: os.LookupEnv, Home: home, Stdin: os.Stdin}, args, out, errOut)
}

// Run dispatches one command line.
func Run(env Env, args []string, out, errOut io.Writer) error {
	if len(args) == 0 {
		return errors.New(usage)
	}
	switch args[0] {
	case "run":
		return runCmd(env, args[1:], out, errOut)
	case "compare":
		return compareCmd(env, args[1:], out, errOut)
	case "gate":
		return gateCmd(env, args[1:], out, errOut)
	case "history":
		return historyCmd(args[1:], out, errOut)
	case "bisect":
		return bisectCmd(env, args[1:], out, errOut)
	case "changes":
		return changesCmd(args[1:], out, errOut)
	case "doctor":
		return doctorCmd(env, args[1:], out, errOut)
	case "experiment":
		return experimentCmd(env, args[1:], out, errOut)
	case "detect":
		return detectCmd(env, args[1:], out, errOut)
	}
	return fmt.Errorf("unknown command %q\n%s", args[0], usage)
}

type measureFlags struct {
	lock     string
	lockWait time.Duration
	minMem   string
	logPath  string
	history  string
	session  string
	commit   string
	seed     uint64
	metrics  string
}

func (m *measureFlags) bind(fs *flag.FlagSet, env Env) {
	fs.StringVar(&m.lock, "lock", filepath.Join(env.Home, ".cache", "bench-engine", "measure.lock"), "lock file that keeps two measurements from overlapping, empty for none")
	fs.DurationVar(&m.lockWait, "lock-wait", 30*time.Minute, "how long to wait for the lock")
	fs.StringVar(&m.minMem, "min-mem", "10G", "minimum available memory before each run, 0 to disable")
	fs.StringVar(&m.logPath, "log", filepath.Join(env.Home, ".cache", "bench-engine", "bench.log.jsonl"), "JSON lines log file, empty for none")
	fs.StringVar(&m.history, "history", "", "history file to append rows to")
	fs.StringVar(&m.session, "session", "", "session id of the rows, default the run id")
	fs.StringVar(&m.commit, "commit", "", "commit of the code under test, default git HEAD of the working directory")
	fs.StringVar(&m.metrics, "metrics-file", "", "write the rows in Prometheus text format to this file")
	fs.Uint64Var(&m.seed, "seed", 1, "seed of the bootstrap")
}

type invocation struct {
	engine  service.Engine
	meta    service.Meta
	release func()
	close   func()
}

func (m measureFlags) start(ctx context.Context, env Env, command, target, source string) (*invocation, error) {
	minKiB, err := parseKiB(m.minMem)
	if err != nil {
		return nil, fmt.Errorf("-min-mem: %w", err)
	}
	runID := history.NewRunID(env.Now())
	log, closeLog, err := openLog(m.logPath, runID, command)
	if err != nil {
		return nil, err
	}
	deps := service.Deps{
		Runner:     process.Runner{Now: env.Now},
		Gauge:      meminfo.Gauge{},
		Counter:    perfstat.Counter{},
		Log:        log,
		RemoveAll:  os.RemoveAll,
		Create:     func(p string) (io.WriteCloser, error) { return os.Create(p) },
		MinFreeKiB: minKiB,
	}
	if m.lock != "" {
		deps.Lock = flock.Locker{Path: m.lock}
	}
	eng := service.New(deps)
	lctx, cancel := context.WithTimeout(ctx, m.lockWait)
	release, err := eng.Hold(lctx)
	cancel()
	if err != nil {
		closeLog()
		return nil, err
	}
	commit := m.commit
	if commit == "" {
		commit = gitHead(ctx)
	}
	session := m.session
	if session == "" {
		session = runID
	}
	hi := hostinfo.Reader{}.Read()
	hi.BenchVersion = Version
	log.InfoContext(ctx, "start", "session", session, "commit", commit, "target", target)
	return &invocation{
		engine: eng, release: release, close: closeLog,
		meta: service.Meta{Date: env.Now().UTC().Format(time.DateOnly), RunID: runID, Session: session, Commit: commit, Target: target, Source: source, Seed: m.seed, Env: hi},
	}, nil
}

func (i *invocation) finish(ctx context.Context) {
	i.engine.Log.InfoContext(ctx, "end")
	i.release()
	i.close()
}

func openLog(path, runID, command string) (*slog.Logger, func(), error) {
	if path == "" {
		return slog.New(slog.DiscardHandler), func() {}, nil
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return nil, nil, err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, err
	}
	return slog.New(slog.NewJSONHandler(f, nil)).With("run_id", runID, "command", command), func() { f.Close() }, nil
}

func gitHead(ctx context.Context) string {
	raw, err := exec.CommandContext(ctx, "git", "rev-parse", "--short=12", "HEAD").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(raw))
}

func parseKiB(s string) (int64, error) {
	s = strings.TrimSpace(strings.ToUpper(s))
	mult := int64(1)
	for suffix, m := range map[string]int64{"K": 1, "M": 1 << 10, "G": 1 << 20, "T": 1 << 30} {
		if v, ok := strings.CutSuffix(s, suffix); ok {
			s, mult = v, m
			break
		}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%q is not a size such as 512M or 10G", s)
	}
	return n * mult, nil
}

func parseFraction(s string) (float64, error) {
	pct := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || v < 0 {
		return 0, fmt.Errorf("%q is not a non-negative fraction or percentage", s)
	}
	if pct {
		v /= 100
	}
	return v, nil
}

func newFlags(name string, errOut io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("bench "+name, flag.ContinueOnError)
	fs.SetOutput(errOut)
	return fs
}
