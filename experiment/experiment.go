// Package experiment runs a control and candidates side by side, always returns the control's result and publishes how the candidates compared.
package experiment

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"reflect"
	"sync"
	"time"

	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

// ErrNoControl is returned by Run when no control was set.
var ErrNoControl = errors.New("experiment has no control")

type branch[T any] struct {
	name string
	fn   func(context.Context) (T, error)
}

type settings struct {
	seed      uint64
	sampling  float64
	clock     port.Clock
	publisher port.Publisher
	onError   func(error)
	tags      map[string]any
}

// Option configures an experiment at New.
type Option func(*settings)

// Seed fixes the order of the branches and the sampling draws, for tests.
func Seed(seed uint64) Option { return func(s *settings) { s.seed = seed } }

// Sampling runs the candidates on this percentage of runs, from 0 to 100; the default is 100.
func Sampling(percent float64) Option { return func(s *settings) { s.sampling = percent } }

// Clock supplies the time for the durations, usually time.Now; without it every duration is zero.
func Clock(c port.Clock) Option { return func(s *settings) { s.clock = c } }

// Publish sets where every trial goes.
func Publish(p port.Publisher) Option { return func(s *settings) { s.publisher = p } }

// OnError receives publisher failures and panics; the caller of Run never sees them.
func OnError(f func(error)) Option { return func(s *settings) { s.onError = f } }

// Tags attaches context to every published trial.
func Tags(tags map[string]any) Option { return func(s *settings) { s.tags = tags } }

// Experiment is configured once, then Run is safe from many goroutines.
type Experiment[T any] struct {
	name       string
	set        settings
	control    *branch[T]
	candidates []branch[T]
	compare    func(a, b T) bool
	ignores    []func(control, candidate T) bool
	enabled    func() bool
	clean      func(T) any
	mu         sync.Mutex
	rng        *rand.Rand
}

// New returns an experiment named name; compare defaults to reflect.DeepEqual and every duration to zero until Clock is set.
func New[T any](name string, opts ...Option) *Experiment[T] {
	s := settings{sampling: 100, clock: func() time.Time { return time.Time{} }, seed: rand.Uint64()}
	for _, o := range opts {
		o(&s)
	}
	return &Experiment[T]{
		name: name, set: s,
		compare: func(a, b T) bool { return reflect.DeepEqual(a, b) },
		clean:   func(v T) any { return v },
		rng:     rand.New(rand.NewPCG(s.seed, s.seed^0x9e3779b97f4a7c15)),
	}
}

// Control sets the code whose result Run returns.
func (e *Experiment[T]) Control(fn func(context.Context) (T, error)) *Experiment[T] {
	e.control = &branch[T]{"control", fn}
	return e
}

// Candidate adds code that runs beside the control and is compared with it; its result is never returned.
func (e *Experiment[T]) Candidate(name string, fn func(context.Context) (T, error)) *Experiment[T] {
	e.candidates = append(e.candidates, branch[T]{name, fn})
	return e
}

// Compare replaces the equality of two values.
func (e *Experiment[T]) Compare(fn func(a, b T) bool) *Experiment[T] {
	e.compare = fn
	return e
}

// Ignore marks a mismatch as expected when fn returns true; several may be added.
func (e *Experiment[T]) Ignore(fn func(control, candidate T) bool) *Experiment[T] {
	e.ignores = append(e.ignores, fn)
	return e
}

// Enabled gates the candidates: when fn returns false only the control runs.
func (e *Experiment[T]) Enabled(fn func() bool) *Experiment[T] {
	e.enabled = fn
	return e
}

// Clean turns a value into what is published, such as a summary instead of a large payload.
func (e *Experiment[T]) Clean(fn func(T) any) *Experiment[T] {
	e.clean = fn
	return e
}

// Run returns the control's result and error whatever the candidates do; the control's own panic propagates.
func (e *Experiment[T]) Run(ctx context.Context) (T, error) {
	v, _, err := e.Trial(ctx)
	return v, err
}

// Trial is Run that also returns the trial it published; the trial is empty when the candidates did not run.
func (e *Experiment[T]) Trial(ctx context.Context) (T, schema.Trial, error) {
	if e.control == nil {
		var zero T
		return zero, schema.Trial{}, ErrNoControl
	}
	if !e.active() {
		v, err := e.control.fn(ctx)
		return v, schema.Trial{}, err
	}
	branches := append([]branch[T]{*e.control}, e.candidates...)
	results := make([]result[T], len(branches))
	order := make([]string, len(branches))
	for n, i := range e.permutation(len(branches)) {
		order[n] = branches[i].name
		v, d, err := e.measure(ctx, branches[i], i == 0)
		results[i] = result[T]{v, err, e.observe(branches[i].name, v, d, err)}
	}
	c := results[0]
	t := schema.Trial{Name: e.name, Control: c.obs, Order: order, Context: e.set.tags}
	for _, r := range results[1:] {
		r.obs.Outcome = e.outcome(c.v, c.err, r.v, r.err)
		t.Candidates = append(t.Candidates, r.obs)
	}
	e.publish(ctx, t)
	return c.v, t, c.err
}

type result[T any] struct {
	v   T
	err error
	obs schema.Observation
}

func (e *Experiment[T]) observe(name string, v T, d time.Duration, err error) (o schema.Observation) {
	o = schema.Observation{Name: name, Duration: d}
	defer func() {
		if r := recover(); r != nil {
			o.Cleaned = fmt.Sprintf("clean panic: %v", r)
		}
	}()
	o.Cleaned = e.clean(v)
	if err != nil {
		o.Err = err.Error()
	}
	return o
}

func (e *Experiment[T]) active() bool {
	if len(e.candidates) == 0 || (e.enabled != nil && !e.enabled()) {
		return false
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.rng.Float64()*100 < e.set.sampling
}

func (e *Experiment[T]) permutation(n int) []int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.rng.Perm(n)
}

func (e *Experiment[T]) measure(ctx context.Context, b branch[T], isControl bool) (v T, d time.Duration, err error) {
	start := e.set.clock()
	if isControl {
		v, err = b.fn(ctx)
		return v, e.set.clock().Sub(start), err
	}
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("panic: %v", r)
			d = e.set.clock().Sub(start)
		}
	}()
	v, err = b.fn(ctx)
	return v, e.set.clock().Sub(start), err
}

func (e *Experiment[T]) outcome(cv T, cerr error, v T, err error) (out schema.Outcome) {
	defer func() {
		if recover() != nil {
			out = schema.Mismatched
		}
	}()
	switch {
	case cerr != nil || err != nil:
		if cerr != nil && err != nil && reflect.DeepEqual(cerr, err) {
			return schema.Matched
		}
		return schema.Mismatched
	case e.compare(cv, v):
		return schema.Matched
	}
	for _, ig := range e.ignores {
		if ig(cv, v) {
			return schema.Ignored
		}
	}
	return schema.Mismatched
}

func (e *Experiment[T]) publish(ctx context.Context, t schema.Trial) {
	if e.set.publisher == nil {
		return
	}
	defer func() {
		if r := recover(); r != nil {
			e.fail(fmt.Errorf("publisher panic: %v", r))
		}
	}()
	if err := e.set.publisher.Publish(ctx, t); err != nil {
		e.fail(err)
	}
}

func (e *Experiment[T]) fail(err error) {
	if e.set.onError != nil {
		e.set.onError(err)
	}
}
