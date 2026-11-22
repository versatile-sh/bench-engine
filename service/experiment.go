package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/versatile-sh/bench-engine/core/experiment"
	exp "github.com/versatile-sh/bench-engine/experiment"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

const cleanedStdoutMax = 2048

// ExperimentSpec is one command-line experiment: two argv run on the same arguments and stdin, compared with a mode of experiment.Modes.
type ExperimentSpec struct {
	Name      string
	Control   []string
	Candidate []string
	Compare   string
	Args      []string
	Stdin     []byte
	Dir       string
	Stderr    io.Writer
	Seed      uint64
	Now       port.Clock
	Publisher port.Publisher
}

// Output is what a command printed on stdout and how it exited.
type Output struct {
	Stdout []byte
	Exit   int
}

// ExperimentOutcome is the typed result of one command-line experiment: the control's output to hand back and the trial with its outcomes, counts and durations.
type ExperimentOutcome struct {
	Control    Output
	Trial      schema.Trial
	Matched    int
	Mismatched int
	Ignored    int
}

// RunExperiment runs both commands in a random order, publishes the trial and returns the control's output whatever the candidate did.
func (e Engine) RunExperiment(ctx context.Context, s ExperimentSpec) (ExperimentOutcome, error) {
	same, err := experiment.Equal(s.Compare)
	if err != nil {
		return ExperimentOutcome{}, err
	}
	if len(s.Control) == 0 || len(s.Candidate) == 0 {
		return ExperimentOutcome{}, errors.New("experiment needs a control and a candidate command")
	}
	opts := []exp.Option{exp.Clock(s.Now), exp.Publish(s.Publisher), exp.OnError(func(err error) { e.Log.ErrorContext(ctx, "experiment publish", "error", err.Error()) })}
	if s.Seed != 0 {
		opts = append(opts, exp.Seed(s.Seed))
	}
	x := exp.New[Output](s.Name, opts...).
		Control(e.command(s, s.Control, s.Stderr)).
		Candidate("candidate", e.command(s, s.Candidate, io.Discard)).
		Compare(func(a, b Output) bool { return a.Exit == b.Exit && same(a.Stdout, b.Stdout) }).
		Clean(func(o Output) any {
			return map[string]any{"exit": o.Exit, "stdout": string(o.Stdout[:min(len(o.Stdout), cleanedStdoutMax)])}
		})
	out, trial, err := x.Trial(ctx)
	r := ExperimentOutcome{Control: out, Trial: trial}
	r.Matched, r.Mismatched, r.Ignored = trial.Counts()
	return r, err
}

func (e Engine) command(s ExperimentSpec, argv []string, stderr io.Writer) func(context.Context) (Output, error) {
	if stderr == nil {
		stderr = io.Discard
	}
	return func(ctx context.Context) (Output, error) {
		var out bytes.Buffer
		sm, err := e.Runner.Run(ctx, port.Request{
			Dir: s.Dir, In: bytes.NewReader(s.Stdin), Out: &out, Err: stderr,
			Argv: append(append([]string{}, argv...), s.Args...),
		})
		if err != nil {
			return Output{}, fmt.Errorf("%s: %w", argv[0], err)
		}
		return Output{Stdout: out.Bytes(), Exit: sm.Exit}, nil
	}
}
