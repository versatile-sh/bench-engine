// Package publish holds the Publisher adapters of an experiment: history rows, one slog line per mismatch, and a fan-out of both.
package publish

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/hostinfo"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

const (
	// Source is the history source of the rows an experiment writes.
	Source = "bench experiment"
	// ControlTool is the tool name of the control's rows; a candidate's rows carry the candidate's name.
	ControlTool = "control"
)

// Identity says who published: the run, the session and the commit of the code under test, and the machine.
type Identity struct {
	RunID   string
	Session string
	Commit  string
	Env     schema.Env
}

// Local identifies this process: a fresh run id used as the session too, the machine from /proc and /sys, no commit.
func Local(now time.Time) Identity {
	id := history.NewRunID(now)
	return Identity{RunID: id, Session: id, Env: hostinfo.Reader{}.Read()}
}

// History appends one row per branch of every trial to a history, so bench gate, bench history and bench experiment report read them.
type History struct {
	Store port.History
	Who   Identity
	Now   port.Clock
}

// Publish writes the control's row and one row per candidate, carrying the outcome and the duration as the single wall sample.
func (h History) Publish(_ context.Context, t schema.Trial) error {
	rows := []schema.Row{h.row(t, t.Control, ControlTool)}
	for _, c := range t.Candidates {
		r := h.row(t, c, c.Name)
		r.BaselineTool = ControlTool
		r.Outcome = string(c.Outcome)
		rows = append(rows, r)
	}
	return h.Store.Append(rows...)
}

func (h History) row(t schema.Trial, o schema.Observation, tool string) schema.Row {
	s := o.Duration.Seconds()
	return schema.Row{
		Date: h.Now().UTC().Format(time.DateOnly), RunID: h.Who.RunID, Session: h.Who.Session, Commit: h.Who.Commit,
		Tool: tool, Target: t.Name, Mode: "warm", Runs: 1, MedianS: s, MinS: s, CI95: [2]float64{s, s}, WallS: []float64{s},
		Env: h.Who.Env, Source: Source, Note: o.Err,
	}
}

// Slog writes one warning per mismatched candidate with the cleaned values, the durations and the errors; a JSON handler gives JSON lines.
type Slog struct {
	Log *slog.Logger
}

// Publish logs every mismatched candidate of the trial and nothing for matches.
func (s Slog) Publish(ctx context.Context, t schema.Trial) error {
	for _, c := range t.Candidates {
		if c.Outcome != schema.Mismatched {
			continue
		}
		s.Log.WarnContext(ctx, "experiment mismatch",
			"experiment", t.Name, "candidate", c.Name, "order", t.Order, "context", t.Context,
			"control", t.Control.Cleaned, "control_error", t.Control.Err, "control_ms", ms(t.Control),
			"candidate_value", c.Cleaned, "candidate_error", c.Err, "candidate_ms", ms(c))
	}
	return nil
}

func ms(o schema.Observation) float64 { return float64(o.Duration.Microseconds()) / 1000 }

// All publishes to every publisher and returns the joined errors, so one failing sink does not silence the others.
func All(ps ...port.Publisher) port.Publisher { return fanout(ps) }

type fanout []port.Publisher

func (f fanout) Publish(ctx context.Context, t schema.Trial) error {
	var errs []error
	for _, p := range f {
		errs = append(errs, p.Publish(ctx, t))
	}
	return errors.Join(errs...)
}
