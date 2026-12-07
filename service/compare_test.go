package service_test

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/core/counters"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
	"github.com/versatile-sh/bench-engine/service"
)

func TestCompareABBAAlternatesAndPairsOnlyRoundsWhereBothRunsAreValid(t *testing.T) {
	r := &script{run: func(n int, req port.Request) (schema.Sample, error) {
		if req.Argv[0] == "a" && n == 8 {
			return schema.Sample{Exit: 3}, nil
		}
		return wall(n), nil
	}}
	cmp, err := service.New(service.Deps{Runner: r}).Compare(t.Context(), schema.Suite{}, [2]schema.Command{cmd("a"), cmd("b")}, service.CompareOptions{Runs: 4, Order: service.OrderABBA})
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, c := range r.calls {
		order = append(order, c[0])
	}
	if got := strings.Join(order, ""); got != "abbaabba" {
		t.Fatalf("order %q", got)
	}
	p := cmp.Paired()
	got := func(xs []schema.Sample) (ms []int) {
		for _, s := range xs {
			ms = append(ms, int(s.Wall/time.Millisecond))
		}
		return ms
	}
	if a, b := got(p[0]), got(p[1]); !slices.Equal(a, []int{1, 4, 5}) || !slices.Equal(b, []int{2, 3, 6}) {
		t.Fatalf("pairs A %v B %v", a, b)
	}
}

func TestCompareRefusesAnUnknownOrder(t *testing.T) {
	r := &script{run: func(int, port.Request) (schema.Sample, error) { return wall(1), nil }}
	if _, err := service.New(service.Deps{Runner: r}).Compare(t.Context(), schema.Suite{}, [2]schema.Command{cmd("a"), cmd("b")}, service.CompareOptions{Runs: 1, Order: "baab"}); err == nil || len(r.calls) != 0 {
		t.Fatalf("err=%v calls=%d", err, len(r.calls))
	}
}

func driftingHost(seed uint64, runs int, drift float64) *script {
	rng := rand.New(rand.NewPCG(seed, 1))
	return &script{run: func(n int, _ port.Request) (schema.Sample, error) {
		slow := 1 + drift*float64(n-1)/float64(2*runs-1)
		return schema.Sample{Wall: time.Duration(1e9 * slow * math.Exp(0.01*rng.NormFloat64()))}, nil
	}}
}

func falseAlarms(t *testing.T, order string) int {
	t.Helper()
	const trials, runs = 300, 15
	o := verdict.Options{Alpha: 0.05, Resamples: 1000}
	alarms := 0
	for seed := range uint64(trials) {
		cmp, err := service.New(service.Deps{Runner: driftingHost(seed, runs, 0.10)}).Compare(t.Context(), schema.Suite{}, [2]schema.Command{cmd("a"), cmd("b")}, service.CompareOptions{Runs: runs, Order: order})
		if err != nil {
			t.Fatal(err)
		}
		p := cmp.Paired()
		o.Seed = seed
		rs := []verdict.Result{verdict.EvaluatePaired("wall_s", sample.Values(p[0], sample.Metrics[0]), sample.Values(p[1], sample.Metrics[0]), o)}
		verdict.Decide(rs, o)
		if rs[0].Class != verdict.NoChange {
			alarms++
		}
	}
	return alarms
}

func TestPairedABBAStaysWithinAlphaOnADriftingHostWhereABABDoesNot(t *testing.T) {
	abba, abab := falseAlarms(t, service.OrderABBA), falseAlarms(t, service.OrderABAB)
	if abba > 15 {
		t.Errorf("ABBA: %d false alarms in 300 A/A comparisons, want at most 15 (alpha 0.05)", abba)
	}
	if abab <= 15 {
		t.Errorf("ABAB: %d false alarms in 300, want above alpha: the drift bias this test guards against is gone from the model", abab)
	}
	t.Logf("A/A on a host drifting 10%% over the run: ABBA %d/300, ABAB %d/300 false alarms", abba, abab)
}

type fakeCounter struct {
	startErr error
	readErr  error
}

type fakeCounting struct{ readErr error }

func (c fakeCounter) Start([]string) (port.Counting, error) {
	if c.startErr != nil {
		return nil, c.startErr
	}
	return fakeCounting{readErr: c.readErr}, nil
}

func (c fakeCounting) Prefix() []string { return []string{"perf", "stat", "--"} }

func (c fakeCounting) Read() (map[string]int64, error) {
	return map[string]int64{"instructions": 1}, c.readErr
}

func (fakeCounting) Close() {}

func TestProbeCountersRunsTrueUnderTheCounterOnceAndReportsWhyItCannotCount(t *testing.T) {
	unavailable := fmt.Errorf("%w: paranoid", counters.ErrUnavailable)
	for name, c := range map[string]struct {
		counter port.Counter
		calls   int
		ok      bool
	}{
		"counts":         {fakeCounter{}, 1, true},
		"no counter":     {nil, 0, false},
		"no perf binary": {fakeCounter{startErr: unavailable}, 0, false},
		"nothing read":   {fakeCounter{readErr: unavailable}, 1, false},
	} {
		r := &script{run: func(int, port.Request) (schema.Sample, error) { return wall(1), nil }}
		err := service.New(service.Deps{Runner: r, Counter: c.counter}).ProbeCounters(t.Context(), []string{"instructions"})
		if (err == nil) != c.ok || (!c.ok && !errors.Is(err, counters.ErrUnavailable)) || len(r.calls) != c.calls {
			t.Errorf("%s: err=%v calls=%v", name, err, r.calls)
		}
		if c.calls == 1 && strings.Join(r.calls[0], " ") != "perf stat -- true" {
			t.Errorf("%s: probe argv %q", name, r.calls[0])
		}
	}
}
