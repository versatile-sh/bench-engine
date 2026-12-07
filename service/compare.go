package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/versatile-sh/bench-engine/schema"
)

// The orders of the two runs of a round: ABAB runs A first in every round, ABBA alternates AB and BA so drift cancels.
const (
	OrderABAB = "abab"
	OrderABBA = "abba"
)

// CompareOptions set the runs of an A/B comparison; Order is OrderABAB (the default) or OrderABBA.
type CompareOptions struct {
	Runs   int
	Warmup int
	CPUs   string
	Order  string
}

// Run is one measured run of an A/B comparison, in execution order: Index is its round, Side 0 for A and 1 for B, and
// Valid whether its exit was accepted.
type Run struct {
	Index  int
	Side   int
	Tool   string
	Sample schema.Sample
	Valid  bool
}

// Comparison holds every run in order and the valid samples of A and B.
type Comparison struct {
	Runs  []Run
	Valid [2][]schema.Sample
}

// Compare runs A and B interleaved in o.Order, after Warmup rounds, and drops runs with an unaccepted exit.
func (e Engine) Compare(ctx context.Context, s schema.Suite, cmds [2]schema.Command, o CompareOptions) (Comparison, error) {
	var cmp Comparison
	if o.Order != "" && o.Order != OrderABAB && o.Order != OrderABBA {
		return cmp, fmt.Errorf("order %q is neither %s nor %s", o.Order, OrderABAB, OrderABBA)
	}
	for range o.Warmup {
		for _, c := range cmds {
			if _, _, err := e.Once(ctx, s, c.Argv, o.CPUs, nil); err != nil {
				return cmp, fmt.Errorf("warm-up of %s: %w", c.Name, err)
			}
		}
	}
	for run := range o.Runs {
		sides := [2]int{0, 1}
		if o.Order == OrderABBA && run%2 == 1 {
			sides = [2]int{1, 0}
		}
		for _, i := range sides {
			c := cmds[i]
			sm, _, err := e.Once(ctx, s, c.Argv, o.CPUs, nil)
			if err != nil {
				return cmp, fmt.Errorf("run %d of %s: %w", run, c.Name, err)
			}
			ok := c.Accepts(sm.Exit)
			cmp.Runs = append(cmp.Runs, Run{Index: run, Side: i, Tool: c.Name, Sample: sm, Valid: ok})
			if ok {
				cmp.Valid[i] = append(cmp.Valid[i], sm)
			}
		}
	}
	if len(cmp.Valid[0]) == 0 || len(cmp.Valid[1]) == 0 {
		return cmp, errors.New("a command has no valid sample")
	}
	return cmp, nil
}

// Paired returns the samples of the rounds where both runs were valid, A and B aligned by round.
func (c Comparison) Paired() [2][]schema.Sample {
	type round struct {
		s  [2]schema.Sample
		ok [2]bool
	}
	var rounds []round
	for _, r := range c.Runs {
		for len(rounds) <= r.Index {
			rounds = append(rounds, round{})
		}
		if r.Valid {
			rounds[r.Index].s[r.Side], rounds[r.Index].ok[r.Side] = r.Sample, true
		}
	}
	var out [2][]schema.Sample
	for _, r := range rounds {
		if r.ok[0] && r.ok[1] {
			out[0], out[1] = append(out[0], r.s[0]), append(out[1], r.s[1])
		}
	}
	return out
}
