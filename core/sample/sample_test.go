package sample_test

import (
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/schema"
)

func TestSummarizeTakesMediansAndTheMinimum(t *testing.T) {
	ms := func(n int) time.Duration { return time.Duration(n) * time.Millisecond }
	got := sample.Summarize([]schema.Sample{
		{Wall: ms(30), User: ms(10), MaxRSSKiB: 300},
		{Wall: ms(10), User: ms(30), MaxRSSKiB: 100},
		{Wall: ms(20), User: ms(20), MaxRSSKiB: 200},
		{Wall: ms(40), User: ms(40), MaxRSSKiB: 400},
	})
	want := sample.Summary{Runs: 4, WallMedian: ms(25), WallMin: ms(10), CPUMedian: ms(25), RSSMedian: 250}
	if got != want {
		t.Fatalf("Summarize = %+v, want %+v", got, want)
	}
	if (sample.Summarize(nil) != sample.Summary{}) {
		t.Fatal("Summarize(nil) is not the zero summary")
	}
}

func TestValuesReadsEveryMetric(t *testing.T) {
	s := []schema.Sample{{Wall: time.Second, User: time.Second, Sys: time.Second, MaxRSSKiB: 7}}
	want := []float64{1, 2, 7}
	for i, m := range sample.Metrics {
		if got := sample.Values(s, m)[0]; got != want[i] {
			t.Errorf("%s = %v, want %v", m.Name, got, want[i])
		}
	}
}
