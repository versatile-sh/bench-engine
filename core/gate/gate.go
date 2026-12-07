// Package gate compares two selections of a history and fails when a metric regressed beyond the threshold with proof.
package gate

import (
	"errors"
	"fmt"
	"slices"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/core/policy"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

// Entry is the evidence for one measured key: the proof rule on every statistical metric both rows carry, the policy
// checks of the others, and Unjudged, the metrics only one side carries (such as instructions where perf was missing).
type Entry struct {
	Key      string           `json:"key"`
	Results  []verdict.Result `json:"results"`
	Checks   []policy.Outcome `json:"checks,omitempty"`
	Unjudged []string         `json:"unjudged,omitempty"`
}

// Report is the decision of a gate: every entry, what had no counterpart, and whether it fails.
type Report struct {
	Baseline string   `json:"baseline"`
	Current  string   `json:"current"`
	Entries  []Entry  `json:"entries"`
	Missing  []string `json:"missing"`
	Fail     bool     `json:"fail"`
}

// Evaluate compares the rows of the current selection with the baseline one, key by key, with one Holm correction across every metric tested.
// A metric with a policy other than statistical in pols is judged by it against the history before the current rows instead.
func Evaluate(rows []schema.Row, baseline, current string, o verdict.Options, pols map[string]policy.Policy) (Report, error) {
	base, cur := history.Latest(rows, baseline), history.Latest(rows, current)
	if len(base) == 0 {
		return Report{}, fmt.Errorf("no history rows match baseline %q", baseline)
	}
	if len(cur) == 0 {
		return Report{}, fmt.Errorf("no history rows match current %q", current)
	}
	rep := Report{Baseline: baseline, Current: current, Missing: []string{}}
	byKey := map[string]schema.Row{}
	for _, b := range base {
		byKey[history.Key(b)] = b
	}
	var flat []verdict.Result
	for _, c := range cur {
		k := history.Key(c)
		b, ok := byKey[k]
		if !ok {
			rep.Missing = append(rep.Missing, k)
			continue
		}
		e := Entry{Key: k}
		for _, m := range sample.All() {
			sa, sb := m.Row(b), m.Row(c)
			if p, ok := pols[m.Name]; ok && p.Kind != policy.Statistical {
				if len(sb) > 0 {
					e.Checks = append(e.Checks, p.Check(m.Name, sb, seriesOf(history.Before(rows, k, current), m)))
				}
				continue
			}
			if len(sa) == 0 || len(sb) == 0 {
				if len(sa) > 0 || len(sb) > 0 {
					e.Unjudged = append(e.Unjudged, fmt.Sprintf("%s (only the %s carries it)", m.Name, map[bool]string{true: "baseline", false: "current"}[len(sa) > 0]))
				}
				continue
			}
			e.Results = append(e.Results, verdict.Evaluate(m.Name, sa, sb, o))
		}
		flat = append(flat, e.Results...)
		rep.Entries = append(rep.Entries, e)
		rep.Fail = rep.Fail || failing(e.Checks)
	}
	if len(flat) == 0 && !anyChecks(rep.Entries) {
		return Report{}, errors.New("baseline and current share no measured key with samples")
	}
	verdict.Decide(flat, o)
	i := 0
	for ei := range rep.Entries {
		for ri := range rep.Entries[ei].Results {
			rep.Entries[ei].Results[ri] = flat[i]
			rep.Fail = rep.Fail || flat[i].Class == verdict.Regression
			i++
		}
	}
	return rep, nil
}

func seriesOf(rows []schema.Row, m sample.Metric) [][]float64 {
	var out [][]float64
	for _, r := range rows {
		if s := m.Row(r); len(s) > 0 {
			out = append(out, s)
		}
	}
	return out
}

func failing(cs []policy.Outcome) bool {
	return slices.ContainsFunc(cs, func(c policy.Outcome) bool { return c.Class == verdict.Regression })
}

func anyChecks(es []Entry) bool {
	return slices.ContainsFunc(es, func(e Entry) bool { return len(e.Checks) > 0 })
}
