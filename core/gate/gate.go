// Package gate compares two selections of a history and fails when a metric regressed beyond the threshold with proof.
package gate

import (
	"errors"
	"fmt"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

// Entry is the evidence for one measured key: every metric that both rows carry.
type Entry struct {
	Key     string           `json:"key"`
	Results []verdict.Result `json:"results"`
}

// Report is the decision of a gate: every entry, what had no counterpart, and whether it fails.
type Report struct {
	Baseline string   `json:"baseline"`
	Current  string   `json:"current"`
	Entries  []Entry  `json:"entries"`
	Missing  []string `json:"missing"`
	Fail     bool     `json:"fail"`
}

type series struct {
	name string
	pick func(schema.Row) []float64
}

var metrics = []series{
	{"wall_s", func(r schema.Row) []float64 { return r.WallS }},
	{"cpu_s", func(r schema.Row) []float64 { return r.CPUSamplesS }},
	{"maxrss_kib", func(r schema.Row) []float64 { return r.RSSKiB }},
}

// Evaluate compares the rows of the current selection with the baseline one, key by key, with one Holm correction across every metric tested.
func Evaluate(rows []schema.Row, baseline, current string, o verdict.Options) (Report, error) {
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
		for _, m := range metrics {
			sa, sb := m.pick(b), m.pick(c)
			if len(sa) == 0 || len(sb) == 0 {
				continue
			}
			e.Results = append(e.Results, verdict.Evaluate(m.name, sa, sb, o))
		}
		flat = append(flat, e.Results...)
		rep.Entries = append(rep.Entries, e)
	}
	if len(flat) == 0 {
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
