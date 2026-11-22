package service_test

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
	"github.com/versatile-sh/bench-engine/service"
)

type script struct {
	calls [][]string
	run   func(n int, req port.Request) (schema.Sample, error)
}

func (s *script) Run(_ context.Context, req port.Request) (schema.Sample, error) {
	s.calls = append(s.calls, req.Argv)
	return s.run(len(s.calls), req)
}

type gauge struct{ kib int64 }

func (g gauge) AvailableKiB() (int64, error) { return g.kib, nil }

type lock struct{ events *[]string }

func (l lock) Acquire(context.Context) (func() error, error) {
	*l.events = append(*l.events, "acquire")
	return func() error { *l.events = append(*l.events, "release"); return nil }, nil
}

func wall(ms int) schema.Sample { return schema.Sample{Wall: time.Duration(ms) * time.Millisecond} }

func cmd(name string, ok ...int) schema.Command {
	return schema.Command{Name: name, Argv: []string{name}, OkExit: ok}
}

func TestCompareInterleavesAndDropsUnacceptedExits(t *testing.T) {
	r := &script{run: func(n int, req port.Request) (schema.Sample, error) {
		if req.Argv[0] == "b" && n == 6 {
			return schema.Sample{Exit: 7}, nil
		}
		return wall(10 * n), nil
	}}
	e := service.New(service.Deps{Runner: r})
	cmp, err := e.Compare(t.Context(), schema.Suite{}, [2]schema.Command{cmd("a"), cmd("b")}, service.CompareOptions{Runs: 3, Warmup: 1})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, c := range r.calls {
		order = append(order, c[0])
	}
	if got := strings.Join(order, ""); got != "abababab" || len(cmp.Runs) != 6 {
		t.Fatalf("order %q runs %d", got, len(cmp.Runs))
	}
	if len(cmp.Valid[0]) != 3 || len(cmp.Valid[1]) != 2 {
		t.Fatalf("valid %d %d", len(cmp.Valid[0]), len(cmp.Valid[1]))
	}
}

func TestCompareFailsWhenACommandHasNoValidSample(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return schema.Sample{Exit: 9}, nil }}
	if _, err := service.New(service.Deps{Runner: r}).Compare(t.Context(), schema.Suite{}, [2]schema.Command{cmd("a"), cmd("b")}, service.CompareOptions{Runs: 2}); err == nil {
		t.Fatal("no error")
	}
}

func TestTheMemoryCheckRefusesEveryRunBelowTheMinimum(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return wall(1), nil }}
	e := service.New(service.Deps{Runner: r, Gauge: gauge{kib: 5 << 20}, MinFreeKiB: 10 << 20})
	_, _, err := e.Once(t.Context(), schema.Suite{}, []string{"x"}, "", io.Discard)
	if !errors.Is(err, service.ErrLowMemory) || len(r.calls) != 0 {
		t.Fatalf("err=%v calls=%d", err, len(r.calls))
	}
	e = service.New(service.Deps{Runner: r, Gauge: gauge{kib: 11 << 20}, MinFreeKiB: 10 << 20})
	if _, _, err := e.Once(t.Context(), schema.Suite{}, []string{"x"}, "", io.Discard); err != nil {
		t.Fatal(err)
	}
}

func TestHoldTakesAndReleasesTheLock(t *testing.T) {
	var events []string
	e := service.New(service.Deps{Lock: lock{&events}})
	release, err := e.Hold(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	release()
	if strings.Join(events, ",") != "acquire,release" {
		t.Fatalf("%v", events)
	}
}

func TestOnceWrapsTheCommandWithTheSuiteBudget(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return wall(1), nil }}
	s := schema.Suite{Nice: 19}
	if _, _, err := service.New(service.Deps{Runner: r}).Once(t.Context(), s, []string{"x"}, "0-1", nil); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(r.calls[0], " "); got != "taskset -c 0-1 nice -n 19 x" {
		t.Fatalf("%s", got)
	}
}

func TestOnceMarksASuiteTimeout(t *testing.T) {
	r2 := runnerFunc(func(ctx context.Context, _ port.Request) (schema.Sample, error) {
		<-ctx.Done()
		return schema.Sample{Exit: -1}, nil
	})
	sm, timedOut, err := service.New(service.Deps{Runner: r2}).Once(t.Context(), schema.Suite{Timeout: 1}, []string{"x"}, "", nil)
	if err != nil || !timedOut || sm.Exit != -9 {
		t.Fatalf("sm=%+v timedOut=%v err=%v", sm, timedOut, err)
	}
}

type runnerFunc func(context.Context, port.Request) (schema.Sample, error)

func (f runnerFunc) Run(ctx context.Context, req port.Request) (schema.Sample, error) {
	return f(ctx, req)
}

func TestRunSuiteResetsColdRunsWarmsUpAndSkipsAFailingCommand(t *testing.T) {
	var removed []string
	r := &script{run: func(_ int, req port.Request) (schema.Sample, error) {
		if req.Argv[0] == "bad" {
			return schema.Sample{Exit: 5}, nil
		}
		return wall(5), nil
	}}
	e := service.New(service.Deps{Runner: r, RemoveAll: func(p string) error { removed = append(removed, p); return nil }})
	s := schema.Suite{Name: "s", Dir: "/d", Warmup: 1, Runs: 3, Commands: []schema.Command{
		{Name: "good", Argv: []string{"good"}, ColdRuns: 2, Reset: []string{"cache"}},
		{Name: "bad", Argv: []string{"bad"}},
	}}
	var labels []string
	res, err := e.RunSuite(t.Context(), s, service.RunOptions{OnStep: func(st service.Step) {
		if st.Command.Name == "good" {
			labels = append(labels, st.Label)
		}
	}})
	if err == nil || !strings.Contains(err.Error(), "bad") || len(res) != 1 {
		t.Fatalf("res=%d err=%v", len(res), err)
	}
	if strings.Join(labels, ",") != "cold1,cold2,-1,0,1,2" || len(removed) != 2 || removed[0] != "/d/cache" {
		t.Fatalf("labels=%v removed=%v", labels, removed)
	}
	if len(res[0].Warm) != 3 || len(res[0].Cold) != 2 || res[0].ColdN != 2 {
		t.Fatalf("%+v", res[0])
	}
}

func TestResetCommandFailureStopsTheCommand(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return schema.Sample{Exit: 4}, nil }}
	s := schema.Suite{Runs: 1, Commands: []schema.Command{{Name: "c", Argv: []string{"x"}, ResetCmd: []string{"reset"}}}}
	_, err := service.New(service.Deps{Runner: r}).RunSuite(t.Context(), s, service.RunOptions{})
	if err == nil || !strings.Contains(err.Error(), "reset_cmd") {
		t.Fatalf("err = %v", err)
	}
}

func TestRowsCarryTheRawSeriesRatioAndValidate(t *testing.T) {
	cmp := service.Comparison{Valid: [2][]schema.Sample{{wall(100), wall(110), wall(105)}, {wall(200), wall(210), wall(205)}}}
	m := service.Meta{Date: "2026-11-22", RunID: "r", Session: "s", Target: "compare", Source: "bench compare", Seed: 1}
	rows := service.CompareRows(m, [2]string{"A", "B"}, "", cmp)
	if len(rows) != 2 || rows[1].BaselineTool != "A" || rows[1].Ratio < 1.9 || rows[1].Ratio > 2 || rows[0].Runs != 3 {
		t.Fatalf("%+v", rows)
	}
	if _, err := history.Encode(rows...); err != nil {
		t.Fatal(err)
	}
	res := []service.Result{{Command: schema.Command{Name: "c"}, CPUs: "0", Warm: cmp.Valid[0], Cold: cmp.Valid[1], MemBefore: 9, MemAfter: 8}}
	got := service.SuiteRows(m, res)
	if len(got) != 2 || got[1].Mode != "cold" || got[0].Env.MemAvailBefore != 9 {
		t.Fatalf("%+v", got)
	}
}

type counter struct {
	totals map[string]int64
	err    error
	closed *int
}

func (c counter) Start([]string) (port.Counting, error) { return counting(c), nil }

type counting counter

func (c counting) Prefix() []string { return []string{"perf", "stat", "--"} }
func (c counting) Read() (map[string]int64, error) {
	return c.totals, c.err
}
func (c counting) Close() { *c.closed++ }

func TestOnceCountsWithPerfInnermostAndKeepsTheTotals(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return wall(1), nil }}
	closed := 0
	e := service.New(service.Deps{Runner: r, Counter: counter{totals: map[string]int64{"instructions": 99}, closed: &closed}})
	sm, _, err := e.Once(t.Context(), schema.Suite{Nice: 19, Counters: []string{"instructions"}}, []string{"x"}, "0", nil)
	if err != nil || sm.Counters["instructions"] != 99 || closed != 1 {
		t.Fatalf("sm=%+v err=%v closed=%d", sm, err, closed)
	}
	if got := strings.Join(r.calls[0], " "); got != "taskset -c 0 nice -n 19 perf stat -- x" {
		t.Fatalf("perf must sit inside taskset and nice: %s", got)
	}
}

func TestOnceFailsInsteadOfDroppingARunWhenCountersAreUnreadable(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return schema.Sample{Exit: 255}, nil }}
	closed := 0
	e := service.New(service.Deps{Runner: r, Counter: counter{err: errors.New("no PMU"), closed: &closed}})
	if _, _, err := e.Once(t.Context(), schema.Suite{Counters: []string{"cycles"}}, []string{"x"}, "", nil); err == nil || !strings.Contains(err.Error(), "no PMU") {
		t.Fatalf("err = %v", err)
	}
	if _, _, err := service.New(service.Deps{Runner: r}).Once(t.Context(), schema.Suite{Counters: []string{"cycles"}}, []string{"x"}, "", nil); err == nil {
		t.Fatal("counters without a counter must fail")
	}
}

func TestRowsCarryTheCounterSeriesOnlyWhenEverySampleWasCounted(t *testing.T) {
	counted := func(n int64) schema.Sample {
		return schema.Sample{Wall: time.Second, Counters: map[string]int64{"instructions": n}}
	}
	m := service.Meta{Date: "2026-11-22", RunID: "r", Session: "s", Target: "t", Source: "bench run", Seed: 1}
	row := service.Row(m, "x", "", "warm", "", []schema.Sample{counted(10), counted(20)})
	if got := row.Counters["instructions"]; len(got) != 2 || got[1] != 20 || row.Counters["cycles"] != nil {
		t.Fatalf("counters = %v", row.Counters)
	}
	if mixed := service.Row(m, "x", "", "warm", "", []schema.Sample{counted(10), wall(1)}); mixed.Counters != nil {
		t.Fatalf("a partly counted series must not be recorded: %v", mixed.Counters)
	}
}
