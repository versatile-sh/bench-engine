package counters_test

import (
	"errors"
	"maps"
	"testing"

	"github.com/versatile-sh/bench-engine/core/counters"
)

func TestEventsCountUserSpaceOnly(t *testing.T) {
	got, err := counters.Events([]string{"instructions", "branch_misses"})
	if err != nil || got != "instructions:u,branch-misses:u" {
		t.Fatalf("Events = %q, %v", got, err)
	}
	if _, err := counters.Events([]string{"wall_s"}); err == nil {
		t.Fatal("a time metric is not a counter")
	}
}

func TestParseReadsRealPerfOutput(t *testing.T) {
	raw := "# started on Sun Nov 22 10:00:00 2026\n\n213782,,instructions:u,1059617,100.00,,\n425865,,cycles:u,1059617,100.00,,\n3036,,branch-misses:u,1059617,100.00,,\n"
	got, err := counters.Parse(raw, []string{"instructions", "cycles", "branch_misses"})
	want := map[string]int64{"instructions": 213782, "cycles": 425865, "branch_misses": 3036}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("Parse = %v, %v, want %v", got, err, want)
	}
}

func TestParseSumsHybridCores(t *testing.T) {
	raw := "100,,cpu_core/instructions/u,1,100.00,,\n40,,cpu_atom/instructions/u,1,100.00,,\n7,,cpu_core/instructions:u/,1,100.00,,\n"
	got, err := counters.Parse(raw, []string{"instructions"})
	if err != nil || got["instructions"] != 147 {
		t.Fatalf("Parse = %v, %v, want 147", got, err)
	}
}

func TestParseFailsLoudlyWhenCountersAreMissing(t *testing.T) {
	for name, raw := range map[string]string{
		"empty":         "",
		"not supported": "<not supported>,,instructions:u,0,100.00,,\n",
		"not counted":   "<not counted>,,instructions:u,0,0.00,,\n",
		"missing event": "5,,cycles:u,1,100.00,,\n",
	} {
		if _, err := counters.Parse(raw, []string{"instructions"}); !errors.Is(err, counters.ErrUnavailable) {
			t.Errorf("%s: err = %v, want ErrUnavailable", name, err)
		}
	}
	if _, err := counters.Parse("x,,instructions:u\n", []string{"instructions"}); err == nil {
		t.Error("a non-numeric value must fail")
	}
}
