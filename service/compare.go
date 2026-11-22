package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/versatile-sh/bench-engine/schema"
)

// CompareOptions set the runs of an A/B comparison.
type CompareOptions struct {
	Runs   int
	Warmup int
	CPUs   string
}

// Run is one measured run of an A/B comparison, in execution order.
type Run struct {
	Index  int
	Tool   string
	Sample schema.Sample
}

// Comparison holds every run in order and the valid samples of A and B.
type Comparison struct {
	Runs  []Run
	Valid [2][]schema.Sample
}

// Compare runs A and B interleaved (ABAB), after Warmup rounds, and drops runs with an unaccepted exit.
func (e Engine) Compare(ctx context.Context, s schema.Suite, cmds [2]schema.Command, o CompareOptions) (Comparison, error) {
	var cmp Comparison
	for range o.Warmup {
		for _, c := range cmds {
			if _, _, err := e.Once(ctx, s, c.Argv, o.CPUs, nil); err != nil {
				return cmp, fmt.Errorf("warm-up of %s: %w", c.Name, err)
			}
		}
	}
	for run := range o.Runs {
		for i, c := range cmds {
			sm, _, err := e.Once(ctx, s, c.Argv, o.CPUs, nil)
			if err != nil {
				return cmp, fmt.Errorf("run %d of %s: %w", run, c.Name, err)
			}
			cmp.Runs = append(cmp.Runs, Run{Index: run, Tool: c.Name, Sample: sm})
			if c.Accepts(sm.Exit) {
				cmp.Valid[i] = append(cmp.Valid[i], sm)
			}
		}
	}
	if len(cmp.Valid[0]) == 0 || len(cmp.Valid[1]) == 0 {
		return cmp, errors.New("a command has no valid sample")
	}
	return cmp, nil
}
