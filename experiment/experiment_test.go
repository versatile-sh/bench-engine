package experiment_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/experiment"
	"github.com/versatile-sh/bench-engine/schema"
)

type sink struct {
	mu     sync.Mutex
	trials []schema.Trial
	err    error
}

func (s *sink) Publish(_ context.Context, t schema.Trial) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.trials = append(s.trials, t)
	return s.err
}

func val(v int, err error) func(context.Context) (int, error) {
	return func(context.Context) (int, error) { return v, err }
}

func TestRunReturnsTheControlWhateverTheCandidateDoes(t *testing.T) {
	boom := errors.New("control failed")
	for name, cand := range map[string]func(context.Context) (int, error){
		"differs": val(2, nil), "errors": val(0, errors.New("x")), "panics": func(context.Context) (int, error) { panic("bad") },
	} {
		t.Run(name, func(t *testing.T) {
			got, err := experiment.New[int]("e").Control(val(1, boom)).Candidate("c", cand).Run(t.Context())
			if got != 1 || !errors.Is(err, boom) {
				t.Fatalf("got %d, %v", got, err)
			}
		})
	}
}

func TestCandidatePanicIsRecordedAsMismatch(t *testing.T) {
	s := &sink{}
	x := experiment.New[int]("e", experiment.Publish(s)).Control(val(1, nil)).
		Candidate("c", func(context.Context) (int, error) { panic("bad") })
	if _, err := x.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	c := s.trials[0].Candidates[0]
	if c.Outcome != schema.Mismatched || c.Err != "panic: bad" {
		t.Fatalf("%+v", c)
	}
}

func TestSeededOrderIsDeterministicAndRandomised(t *testing.T) {
	orders := func(seed uint64) [][]string {
		s := &sink{}
		x := experiment.New[int]("e", experiment.Seed(seed), experiment.Publish(s)).Control(val(1, nil)).Candidate("a", val(1, nil)).Candidate("b", val(1, nil))
		for range 20 {
			if _, err := x.Run(t.Context()); err != nil {
				t.Fatal(err)
			}
		}
		var out [][]string
		for _, tr := range s.trials {
			out = append(out, tr.Order)
		}
		return out
	}
	a, b := orders(7), orders(7)
	if !slices.EqualFunc(a, b, slices.Equal) {
		t.Fatal("same seed gave different orders")
	}
	distinct := map[string]bool{}
	for _, o := range a {
		distinct[o[0]+o[1]+o[2]] = true
	}
	if len(distinct) < 3 {
		t.Fatalf("order barely varies: %v", distinct)
	}
}

func TestCompareIgnoreAndErrorSemantics(t *testing.T) {
	cases := []struct {
		name string
		x    func() *experiment.Experiment[int]
		want schema.Outcome
	}{
		{"equal", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(1, nil))
		}, schema.Matched},
		{"different", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(2, nil))
		}, schema.Mismatched},
		{"custom compare", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(11, nil)).Compare(func(a, b int) bool { return a == b%10 })
		}, schema.Matched},
		{"ignored", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(2, nil)).Ignore(func(c, d int) bool { return d == 2 })
		}, schema.Ignored},
		{"ignore does not hide a match nor another mismatch", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(3, nil)).Ignore(func(c, d int) bool { return d == 2 })
		}, schema.Mismatched},
		{"same error", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(0, errors.New("x"))).Candidate("c", val(5, errors.New("x")))
		}, schema.Matched},
		{"different error", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(0, errors.New("x"))).Candidate("c", val(0, errors.New("y")))
		}, schema.Mismatched},
		{"panicking compare", func() *experiment.Experiment[int] {
			return experiment.New[int]("e").Control(val(1, nil)).Candidate("c", val(1, nil)).Compare(func(a, b int) bool { panic("cmp") })
		}, schema.Mismatched},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, tr, _ := c.x().Trial(t.Context())
			if len(tr.Candidates) != 1 || tr.Candidates[0].Outcome != c.want {
				t.Fatalf("%+v", tr.Candidates)
			}
		})
	}
}

func TestGatesKeepCandidatesOut(t *testing.T) {
	ran := false
	cand := func(context.Context) (int, error) { ran = true; return 1, nil }
	off := experiment.New[int]("e").Control(val(1, nil)).Candidate("c", cand).Enabled(func() bool { return false })
	zero := experiment.New[int]("e", experiment.Sampling(0)).Control(val(1, nil)).Candidate("c", cand)
	for _, x := range []*experiment.Experiment[int]{off, zero} {
		if v, err := x.Run(t.Context()); v != 1 || err != nil || ran {
			t.Fatalf("v=%d err=%v ran=%v", v, err, ran)
		}
	}
}

func TestSamplingRunsAboutThatShare(t *testing.T) {
	s := &sink{}
	x := experiment.New[int]("e", experiment.Seed(3), experiment.Sampling(50), experiment.Publish(s)).Control(val(1, nil)).Candidate("c", val(1, nil))
	for range 1000 {
		if _, err := x.Run(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if n := len(s.trials); n < 420 || n > 580 {
		t.Fatalf("%d of 1000 runs sampled at 50%%", n)
	}
}

func TestNoControlIsAnError(t *testing.T) {
	if _, err := experiment.New[int]("e").Run(t.Context()); !errors.Is(err, experiment.ErrNoControl) {
		t.Fatal(err)
	}
}

func TestPublisherFailureAndPanicNeverReachTheCaller(t *testing.T) {
	var seen []error
	for _, p := range []*sink{{err: errors.New("disk full")}, nil} {
		opts := []experiment.Option{experiment.OnError(func(e error) { seen = append(seen, e) })}
		if p != nil {
			opts = append(opts, experiment.Publish(p))
		} else {
			opts = append(opts, experiment.Publish((*sink)(nil)))
		}
		v, err := experiment.New[int]("e", opts...).Control(val(1, nil)).Candidate("c", val(1, nil)).Run(t.Context())
		if v != 1 || err != nil {
			t.Fatalf("%d %v", v, err)
		}
	}
	if len(seen) != 2 {
		t.Fatalf("%v", seen)
	}
}

func TestDurationsComeFromTheClockAndCleanShapesTheValue(t *testing.T) {
	var now time.Time
	tick := func() time.Time { now = now.Add(time.Second); return now }
	s := &sink{}
	x := experiment.New[int]("e", experiment.Clock(tick), experiment.Publish(s), experiment.Tags(map[string]any{"k": "v"})).
		Control(val(1, nil)).Candidate("c", val(2, nil)).Clean(func(v int) any { return v * 10 })
	if _, err := x.Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	tr := s.trials[0]
	if tr.Control.Duration != time.Second || tr.Candidates[0].Duration != time.Second || tr.Control.Cleaned != 10 || tr.Candidates[0].Cleaned != 20 || tr.Context["k"] != "v" {
		t.Fatalf("%+v", tr)
	}
}

func TestConcurrentRunsAreSafe(t *testing.T) {
	s := &sink{}
	x := experiment.New[int]("e", experiment.Publish(s)).Control(val(1, nil)).Candidate("c", val(1, nil))
	var wg sync.WaitGroup
	for range 50 {
		wg.Go(func() {
			if v, err := x.Run(t.Context()); v != 1 || err != nil {
				t.Error(v, err)
			}
		})
	}
	wg.Wait()
	if len(s.trials) != 50 {
		t.Fatal(len(s.trials))
	}
}
