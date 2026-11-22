package suite_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/core/suite"
	"github.com/versatile-sh/bench-engine/schema"
)

func TestParseExpandsTheEnvironmentAndResolvesDir(t *testing.T) {
	body := `{"name":"s","dir":"corpus","cpus":"0-3","nice":19,"warmup":1,"runs":5,"commands":[{"name":"a","argv":["${TOOL}","x"]}]}`
	s, err := suite.Parse([]byte(body), "/base", func(string) (string, bool) { return "/opt/tool", true })
	if err != nil {
		t.Fatal(err)
	}
	if s.Dir != filepath.Join("/base", "corpus") || s.Commands[0].Argv[0] != "/opt/tool" {
		t.Fatalf("dir=%s argv=%v", s.Dir, s.Commands[0].Argv)
	}
	if got, want := suite.Wrap(s, "0-3", []string{"tool"}), []string{"taskset", "-c", "0-3", "nice", "-n", "19", "tool"}; !slices.Equal(got, want) {
		t.Fatalf("Wrap = %v, want %v", got, want)
	}
	s.Memory = "8G"
	if got := suite.Wrap(s, "0", []string{"tool"}); got[0] != "systemd-run" || !slices.Contains(got, "MemoryMax=8G") || got[len(got)-1] != "tool" {
		t.Fatalf("Wrap with memory = %v", got)
	}
	if got := s.Sets(); !slices.Equal(got, []string{"0-3"}) {
		t.Fatalf("Sets = %v", got)
	}
}

func TestParseFailsOnAnUnsetVariable(t *testing.T) {
	_, err := suite.Parse([]byte(`{"name":"s","dir":"${A}","runs":1,"commands":[{"name":"a","argv":["${B}"]}]}`), ".", func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "A") || !strings.Contains(err.Error(), "B") {
		t.Fatalf("err = %v, want both unset names", err)
	}
}

func TestParseStaysValidWhenAValueHoldsQuotes(t *testing.T) {
	s, err := suite.Parse([]byte(`{"name":"s","dir":".","runs":1,"commands":[{"name":"a","argv":["${Q}"]}]}`), ".", func(string) (string, bool) { return `a"b`, true })
	if err != nil || s.Commands[0].Argv[0] != `a"b` {
		t.Fatalf("argv=%v err=%v", s.Commands, err)
	}
}

func TestParseRejectsAnEmptySuiteAndBadJSON(t *testing.T) {
	for _, body := range []string{`{"name":"s","runs":0}`, `{`} {
		if _, err := suite.Parse([]byte(body), ".", os.LookupEnv); err == nil {
			t.Fatalf("no error for %s", body)
		}
	}
}

func TestThreadsCountsATasksetList(t *testing.T) {
	for in, want := range map[string]int{"0": 1, "0-1": 2, "0-3": 4, "0,2,4-5": 4, "": 0, "x": 0} {
		if got := suite.Threads(in); got != want {
			t.Errorf("Threads(%q) = %d, want %d", in, got, want)
		}
	}
}

func TestEnvAddsThreadCountsOnlyForAPinnedRun(t *testing.T) {
	s := schema.Suite{Env: []string{"A=1"}}
	if got := suite.Env(s, "0-3"); !slices.Contains(got, "GOMAXPROCS=4") || got[0] != "A=1" {
		t.Fatalf("Env = %v", got)
	}
	if got := suite.Env(s, ""); !slices.Equal(got, []string{"A=1"}) {
		t.Fatalf("Env unpinned = %v", got)
	}
}

func TestAcceptsDefaultsToZeroAndOne(t *testing.T) {
	c := schema.Command{}
	if !c.Accepts(0) || !c.Accepts(1) || c.Accepts(2) || c.Accepts(-1) {
		t.Fatal("default exits wrong")
	}
	if c = (schema.Command{OkExit: []int{3}}); !c.Accepts(3) || c.Accepts(0) {
		t.Fatal("ok_exit ignored")
	}
}

func TestContainsReadsTasksetLists(t *testing.T) {
	for _, c := range []struct {
		list string
		n    int
		want bool
	}{{"0-3", 0, true}, {"4-7,12-15", 0, false}, {"4-7,12-15", 13, true}, {"2", 2, true}, {"2", 3, false}, {"", 0, true}, {"x", 0, false}} {
		if got := suite.Contains(c.list, c.n); got != c.want {
			t.Errorf("Contains(%q, %d) = %v", c.list, c.n, got)
		}
	}
}
