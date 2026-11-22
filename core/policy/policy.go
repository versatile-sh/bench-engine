// Package policy holds the threshold policies of a metric, in Bencher's vocabulary: statistical (the proof rule), static, percentage, z-score
// and ignore, with a window of history points and a minimum sample. A policy is one spec string such as "zscore:3,window=30,min-sample=10".
package policy

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/core/verdict"
)

// Kind names how a metric is judged.
type Kind string

// The kinds: Statistical is the default proof rule; the others compare the current median with a limit or with the history.
const (
	Statistical Kind = "statistical"
	Static      Kind = "static"
	Percentage  Kind = "percentage"
	ZScore      Kind = "z-score"
	Ignore      Kind = "ignore"
)

// Policy is a kind, its limit and two modifiers: Window keeps the last N history points (0 for all) and MinSample is the fewest points
// (or, for static, samples) needed before the policy judges anything.
type Policy struct {
	Kind      Kind
	Limit     float64
	Window    int
	MinSample int
}

// Outcome is the evidence of one policy on one metric: the current median, the limit it was held to and the history points used.
type Outcome struct {
	Name   string        `json:"name"`
	Policy string        `json:"policy"`
	Class  verdict.Class `json:"verdict"`
	Value  float64       `json:"value"`
	Limit  float64       `json:"limit"`
	Points int           `json:"points"`
	Detail string        `json:"detail"`
}

// Parse reads "kind[:limit][,window=N][,min-sample=N]"; the limit is a number, with a trailing % for percentage.
func Parse(spec string) (Policy, error) {
	head, mods, _ := strings.Cut(strings.TrimSpace(spec), ",")
	kind, limit, hasLimit := strings.Cut(head, ":")
	p := Policy{Kind: Kind(strings.ReplaceAll(kind, "zscore", "z-score"))}
	switch p.Kind {
	case Statistical, Ignore:
		if hasLimit {
			return Policy{}, fmt.Errorf("policy %q takes no limit", kind)
		}
	case Static, Percentage, ZScore:
		v, err := parseLimit(limit, p.Kind)
		if err != nil || !hasLimit {
			return Policy{}, fmt.Errorf("policy %q needs a positive limit, got %q", kind, limit)
		}
		p.Limit = v
	default:
		return Policy{}, fmt.Errorf("unknown policy %q, want statistical, static, percentage, z-score or ignore", kind)
	}
	for _, mod := range strings.FieldsFunc(mods, func(r rune) bool { return r == ',' }) {
		k, v, _ := strings.Cut(mod, "=")
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || (k != "window" && k != "min-sample") {
			return Policy{}, fmt.Errorf("modifier %q is not window=N or min-sample=N with N >= 1", mod)
		}
		if k == "window" {
			p.Window = n
		} else {
			p.MinSample = n
		}
	}
	return p, nil
}

func parseLimit(s string, k Kind) (float64, error) {
	pct := strings.HasSuffix(s, "%")
	v, err := strconv.ParseFloat(strings.TrimSuffix(s, "%"), 64)
	if err != nil || v <= 0 || math.IsInf(v, 0) {
		return 0, fmt.Errorf("bad limit %q", s)
	}
	if pct && k == Percentage {
		v /= 100
	}
	return v, nil
}

// String renders the policy as the spec Parse reads back.
func (p Policy) String() string {
	s := string(p.Kind)
	switch p.Kind {
	case Static, ZScore:
		s += ":" + strconv.FormatFloat(p.Limit, 'g', -1, 64)
	case Percentage:
		s += ":" + strconv.FormatFloat(p.Limit*100, 'g', -1, 64) + "%"
	}
	if p.Window > 0 {
		s += ",window=" + strconv.Itoa(p.Window)
	}
	if p.MinSample > 0 {
		s += ",min-sample=" + strconv.Itoa(p.MinSample)
	}
	return s
}

// Check judges the median of current against the policy; history holds the series of the earlier points, oldest first.
// It never decides for Statistical, which is the proof rule of package verdict. Lower is better.
func (p Policy) Check(name string, current []float64, history [][]float64) Outcome {
	o := Outcome{Name: name, Policy: p.String(), Value: stats.Median(current), Limit: p.Limit, Class: verdict.NoChange}
	if p.Kind == Ignore {
		o.Class, o.Detail = verdict.Ignored, "recorded, never judged"
		return o
	}
	if p.Kind == Static {
		return p.checkStatic(o, len(current))
	}
	if p.Window > 0 && len(history) > p.Window {
		history = history[len(history)-p.Window:]
	}
	medians := make([]float64, len(history))
	for i, h := range history {
		medians[i] = stats.Median(h)
	}
	o.Points = len(medians)
	need := max(p.MinSample, 1)
	if p.Kind == ZScore {
		need = max(p.MinSample, 2)
	}
	if o.Points < need {
		o.Class, o.Detail = verdict.Insufficient, fmt.Sprintf("%d history points, %d needed", o.Points, need)
		return o
	}
	mean := mean(medians)
	if p.Kind == Percentage {
		return p.checkPercentage(o, mean)
	}
	return p.checkZ(o, mean, stdev(medians, mean))
}

func (p Policy) checkStatic(o Outcome, n int) Outcome {
	if n < max(p.MinSample, 1) {
		o.Class, o.Detail = verdict.Insufficient, fmt.Sprintf("%d samples, %d needed", n, max(p.MinSample, 1))
		return o
	}
	if o.Value > p.Limit {
		o.Class = verdict.Regression
	}
	o.Detail = fmt.Sprintf("median %.6g against the limit %.6g", o.Value, p.Limit)
	return o
}

func (p Policy) checkPercentage(o Outcome, mean float64) Outcome {
	switch {
	case o.Value > mean*(1+p.Limit):
		o.Class = verdict.Regression
	case o.Value < mean*(1-p.Limit):
		o.Class = verdict.Improvement
	}
	o.Detail = fmt.Sprintf("median %.6g against the history mean %.6g, %+.1f%%, limit %.1f%%", o.Value, mean, (o.Value/mean-1)*100, p.Limit*100)
	return o
}

func (p Policy) checkZ(o Outcome, mean, sd float64) Outcome {
	z := 0.0
	if d := o.Value - mean; sd > 0 {
		z = d / sd
	} else if d != 0 {
		z = math.Copysign(math.Inf(1), d)
	}
	switch {
	case z > p.Limit:
		o.Class = verdict.Regression
	case z < -p.Limit:
		o.Class = verdict.Improvement
	}
	o.Detail = fmt.Sprintf("median %.6g, history mean %.6g, sd %.6g, z %.2f, limit %.2f", o.Value, mean, sd, z, p.Limit)
	return o
}

func mean(xs []float64) float64 {
	var s float64
	for _, x := range xs {
		s += x
	}
	return s / float64(len(xs))
}

func stdev(xs []float64, m float64) float64 {
	var ss float64
	for _, x := range xs {
		ss += (x - m) * (x - m)
	}
	return math.Sqrt(ss / float64(len(xs)-1))
}
