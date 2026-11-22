package schema

import "time"

// Outcome is how a candidate compared with the control in one trial.
type Outcome string

// The outcomes of a candidate; the control carries none.
const (
	Matched    Outcome = "matched"
	Mismatched Outcome = "mismatched"
	Ignored    Outcome = "ignored"
)

// Observation is what one branch of a trial did: how long it ran, its error, its cleaned value and, for a candidate, its outcome.
type Observation struct {
	Name     string
	Duration time.Duration
	Err      string
	Cleaned  any
	Outcome  Outcome
}

// Trial is one run of an experiment: the control, the candidates, the order they ran in and the caller's context.
type Trial struct {
	Name       string
	Control    Observation
	Candidates []Observation
	Order      []string
	Context    map[string]any
}

// Counts tallies the outcomes of the candidates of a trial.
func (t Trial) Counts() (matched, mismatched, ignored int) {
	for _, c := range t.Candidates {
		switch c.Outcome {
		case Matched:
			matched++
		case Mismatched:
			mismatched++
		case Ignored:
			ignored++
		}
	}
	return matched, mismatched, ignored
}
