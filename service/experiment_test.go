package service_test

import (
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/process"
	"github.com/versatile-sh/bench-engine/service"
)

func TestRunExperimentReturnsTypedOutcome(t *testing.T) {
	eng := service.New(service.Deps{Runner: process.Runner{Now: time.Now}})
	for compare, want := range map[string][3]int{"stdout": {0, 1, 0}, "exit": {1, 0, 0}} {
		res, err := eng.RunExperiment(t.Context(), service.ExperimentSpec{
			Name: "n", Control: []string{"echo", "one"}, Candidate: []string{"echo", "two"}, Compare: compare, Seed: 1, Now: time.Now,
		})
		if err != nil || string(res.Control.Stdout) != "one\n" || [3]int{res.Matched, res.Mismatched, res.Ignored} != want || res.Trial.Candidates[0].Duration <= 0 {
			t.Fatalf("%s: %v %+v", compare, err, res)
		}
	}
}
