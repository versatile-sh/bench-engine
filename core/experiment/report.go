// Package experiment turns the history rows of an experiment into evidence: a mismatch rate with a Wilson interval and a timing comparison of each candidate against the control.
package experiment

import (
	"errors"
	"fmt"

	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/schema"
)

const (
	source      = "bench experiment"
	controlTool = "control"
)

// Mismatch is the mismatch rate of one candidate: the counts, the rate and its 95% Wilson interval.
type Mismatch struct {
	Runs       int     `json:"runs"`
	Matched    int     `json:"matched"`
	Mismatched int     `json:"mismatched"`
	Ignored    int     `json:"ignored"`
	Rate       float64 `json:"rate"`
	Lo         float64 `json:"wilson95_lo"`
	Hi         float64 `json:"wilson95_hi"`
}

// Candidate is the evidence for one candidate: its mismatches, its timing against the control and the verdict in words.
type Candidate struct {
	Name     string         `json:"name"`
	Mismatch Mismatch       `json:"mismatch"`
	Timing   verdict.Result `json:"timing"`
	Verdict  string         `json:"verdict"`
}

// Report is the evidence for one experiment.
type Report struct {
	Name       string      `json:"name"`
	Controls   int         `json:"control_runs"`
	Candidates []Candidate `json:"candidates"`
}

// Build reads the rows of the named experiment; candidate, when not empty, keeps one candidate.
func Build(rows []schema.Row, name, candidate string, o verdict.Options) (Report, error) {
	var control []float64
	samples := map[string][]float64{}
	counts := map[string]*Mismatch{}
	var names []string
	for _, r := range rows {
		if r.Source != source || r.Target != name || len(r.WallS) != 1 {
			continue
		}
		if r.Tool == controlTool {
			control = append(control, r.WallS[0])
			continue
		}
		if candidate != "" && r.Tool != candidate {
			continue
		}
		m, ok := counts[r.Tool]
		if !ok {
			m = &Mismatch{}
			counts[r.Tool] = m
			names = append(names, r.Tool)
		}
		m.Runs++
		samples[r.Tool] = append(samples[r.Tool], r.WallS[0])
		switch schema.Outcome(r.Outcome) {
		case schema.Matched:
			m.Matched++
		case schema.Mismatched:
			m.Mismatched++
		case schema.Ignored:
			m.Ignored++
		}
	}
	if len(names) == 0 {
		return Report{}, fmt.Errorf("no candidate rows for experiment %q", name)
	}
	rep := Report{Name: name, Controls: len(control)}
	var timings []verdict.Result
	for _, n := range names {
		m := counts[n]
		m.Lo, m.Hi = stats.Wilson(m.Mismatched, m.Runs, stats.Z95)
		m.Rate = float64(m.Mismatched) / float64(m.Runs)
		timings = append(timings, verdict.Evaluate(n, control, samples[n], o))
		rep.Candidates = append(rep.Candidates, Candidate{Name: n, Mismatch: *m})
	}
	if len(control) == 0 {
		return Report{}, errors.New("no control rows: timing cannot be compared")
	}
	verdict.Decide(timings, o)
	for i := range rep.Candidates {
		c := &rep.Candidates[i]
		c.Timing = timings[i]
		c.Verdict = Verdict(c.Name, c.Mismatch, c.Timing)
	}
	return rep, nil
}

// Verdict says in one sentence whether the candidate matches the control and whether it is faster, slower or not significantly different.
func Verdict(name string, m Mismatch, t verdict.Result) string {
	match := fmt.Sprintf("candidate %s matches control: 0 mismatches in %d runs, upper bound %.2f%% at 95%%", name, m.Runs, m.Hi*100)
	if m.Mismatched > 0 {
		match = fmt.Sprintf("candidate %s differs from control: %d mismatches in %d runs, rate %.2f%%, 95%% Wilson interval [%.2f%%, %.2f%%]", name, m.Mismatched, m.Runs, m.Rate*100, m.Lo*100, m.Hi*100)
	}
	return match + "; " + Timing(t)
}

// Timing names the timing class: candidate faster, candidate slower or no significant change.
func Timing(t verdict.Result) string {
	switch t.Class {
	case verdict.Improvement:
		return fmt.Sprintf("candidate faster (ratio %.3fx, 95%% CI [%.3f, %.3f])", t.Ratio, t.Lo, t.Hi)
	case verdict.Regression:
		return fmt.Sprintf("candidate slower (ratio %.3fx, 95%% CI [%.3f, %.3f])", t.Ratio, t.Lo, t.Hi)
	}
	return "no significant change in timing"
}
