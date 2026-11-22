package service_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/gitrepo"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
	"github.com/versatile-sh/bench-engine/service"
)

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func syntheticRepo(t *testing.T, costs ...int) (string, []string) {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	var shas []string
	for i, c := range costs {
		if err := os.WriteFile(filepath.Join(dir, "cost"), []byte(strconv.Itoa(c)), 0o600); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", "cost")
		git(t, dir, "commit", "-q", "--allow-empty", "-m", "commit "+strconv.Itoa(i))
		shas = append(shas, git(t, dir, "rev-parse", "--short=12", "HEAD"))
	}
	return dir, shas
}

func openRepo(t *testing.T, dir string) *gitrepo.Repo {
	t.Helper()
	r := &gitrepo.Repo{Dir: dir, Env: os.Environ()}
	t.Cleanup(func() { _ = r.Close(context.Background()) })
	return r
}

type costRunner struct {
	runs   int
	builds int
	broken string
}

func (c *costRunner) Run(_ context.Context, req port.Request) (schema.Sample, error) {
	if req.Argv[0] == "build" {
		c.builds++
		if raw, _ := os.ReadFile(filepath.Join(req.Dir, "cost")); string(raw) == c.broken {
			return schema.Sample{Exit: 2}, nil
		}
		return schema.Sample{}, nil
	}
	c.runs++
	raw, err := os.ReadFile(filepath.Join(req.Dir, "cost"))
	if err != nil {
		return schema.Sample{}, err
	}
	cost, _ := strconv.Atoi(strings.TrimSpace(string(raw)))
	jitter := 1 + 0.002*float64(c.runs%7)
	return schema.Sample{Wall: time.Duration(float64(cost) * jitter * float64(time.Millisecond))}, nil
}

type memory struct{ rows []schema.Row }

func (m *memory) Append(rows ...schema.Row) error { m.rows = append(m.rows, rows...); return nil }
func (m *memory) Read() ([]schema.Row, error)     { return m.rows, nil }

func bisectOptions(h port.History) service.BisectOptions {
	return service.BisectOptions{
		Build: []string{"build"}, Run: []string{"bench-run"}, Runs: 10, Warmup: 1,
		Metrics: sample.Metrics[:1], Proof: verdict.Options{MaxRegression: 0.05, Alpha: 0.05, Resamples: 10000, Seed: 1}, Hist: h,
	}
}

func meta() service.Meta {
	return service.Meta{Date: "2026-11-22", RunID: "r", Session: "s", Target: "synthetic", Source: "bench bisect", Seed: 1}
}

func TestBisectFindsTheFirstSlowCommitAndCachesWhatItMeasured(t *testing.T) {
	dir, shas := syntheticRepo(t, 10, 10, 10, 10, 30, 30, 30, 30)
	hist := &memory{}
	r := &costRunner{}
	e := service.New(service.Deps{Runner: r})
	repo := openRepo(t, dir)
	res, err := e.Bisect(t.Context(), repo, meta(), shas[0], shas[7], bisectOptions(hist))
	if err != nil {
		t.Fatal(err)
	}
	if res.First != shas[4] || res.FirstIndex != 3 || res.Commits != 7 || res.Subject != "commit 4" {
		t.Fatalf("%+v", res)
	}
	if res.Steps[0].Commit != shas[7] || !res.Steps[0].Bad || r.builds > 5 {
		t.Fatalf("bad is judged first, then log2(7) commits at most: builds=%d steps=%+v", r.builds, res.Steps)
	}
	if err := repo.Close(t.Context()); err != nil {
		t.Fatal(err)
	}
	if list := git(t, dir, "worktree", "list"); strings.Contains(list, "bench-bisect") {
		t.Fatalf("the temporary worktree must be removed once the repo is closed: %s", list)
	}
	runsBefore := r.runs
	again, err := e.Bisect(t.Context(), openRepo(t, dir), meta(), shas[0], shas[7], bisectOptions(hist))
	if err != nil || again.First != res.First || r.runs != runsBefore {
		t.Fatalf("the history must serve every commit: first=%s err=%v runs %d -> %d", again.First, err, runsBefore, r.runs)
	}
	for _, s := range again.Steps {
		if !s.Cached {
			t.Errorf("step %s was measured again", s.Commit)
		}
	}
}

func TestBisectDoesNotReuseRowsOfAnotherRunCommand(t *testing.T) {
	dir, shas := syntheticRepo(t, 10, 10, 30)
	hist := &memory{}
	r := &costRunner{}
	e := service.New(service.Deps{Runner: r})
	if _, err := e.Bisect(t.Context(), openRepo(t, dir), meta(), shas[0], shas[2], bisectOptions(hist)); err != nil {
		t.Fatal(err)
	}
	before := r.runs
	o := bisectOptions(hist)
	o.Run = []string{"bench-run", "--other"}
	if _, err := e.Bisect(t.Context(), openRepo(t, dir), meta(), shas[0], shas[2], o); err != nil || r.runs == before {
		t.Fatalf("a different -run must be measured again: err=%v runs %d -> %d", err, before, r.runs)
	}
}

func TestBisectRefusesWhenBadIsNotProvenSlower(t *testing.T) {
	dir, shas := syntheticRepo(t, 10, 10, 10)
	res, err := service.New(service.Deps{Runner: &costRunner{}}).Bisect(t.Context(), openRepo(t, dir), meta(), shas[0], shas[2], bisectOptions(nil))
	if err == nil || !strings.Contains(err.Error(), "nothing to bisect") || len(res.Steps) != 1 {
		t.Fatalf("err=%v steps=%d", err, len(res.Steps))
	}
}

func TestBisectNeedsEnoughRunsAndReportsABrokenBuild(t *testing.T) {
	dir, shas := syntheticRepo(t, 10, 30, 30)
	e := service.New(service.Deps{Runner: &costRunner{broken: "30"}})
	o := bisectOptions(nil)
	o.Runs = 8
	if _, err := e.Bisect(t.Context(), openRepo(t, dir), meta(), shas[0], shas[2], o); err == nil || !strings.Contains(err.Error(), "at least 9 runs") {
		t.Fatalf("err = %v", err)
	}
	repo := openRepo(t, dir)
	if _, err := e.Bisect(t.Context(), repo, meta(), shas[0], shas[2], bisectOptions(nil)); err == nil || !strings.Contains(err.Error(), "build exited 2") {
		t.Fatalf("err = %v", err)
	}
	if _, err := e.Bisect(t.Context(), openRepo(t, dir), meta(), "nope", shas[2], bisectOptions(nil)); err == nil {
		t.Fatal("an unknown ref must fail")
	}
}
