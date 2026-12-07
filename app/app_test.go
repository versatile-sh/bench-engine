package app_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/app"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/schema"
)

func env(t *testing.T, stdin string) app.Env {
	t.Helper()
	return app.Env{Now: time.Now, Lookup: os.LookupEnv, Home: t.TempDir(), Stdin: strings.NewReader(stdin)}
}

func run(t *testing.T, e app.Env, args ...string) (string, string, error) {
	t.Helper()
	var out, errOut bytes.Buffer
	err := app.Run(e, args, &out, &errOut)
	return out.String(), errOut.String(), err
}

func suiteFile(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "suite.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRunAppendsHistoryRowsWithEnvironmentAndRunID(t *testing.T) {
	e := env(t, "")
	hist := filepath.Join(t.TempDir(), "h.jsonl")
	suite := suiteFile(t, `{"name":"s","dir":".","warmup":1,"runs":4,"commands":[{"name":"c","version":"1","cold_runs":2,"reset_cmd":["true"],"argv":["true"]}]}`)
	lock := filepath.Join(t.TempDir(), "m.lock")
	out, errOut, err := run(t, e, "run", "-lock", lock, "-min-mem", "1M", "-history", hist, "-session", "s1", "-commit", "abc1234", suite)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	for _, want := range []string{"run_id\t", "\tcold1\t", "\tcold2\t", "\t-1\t", "\t3\t"} {
		if !strings.Contains(out, want) {
			t.Fatalf("missing %q:\n%s", want, out)
		}
	}
	rows, err := historyfile.Store{Path: hist}.Read()
	if err != nil || len(rows) != 2 {
		t.Fatalf("rows=%d err=%v", len(rows), err)
	}
	warm, cold := rows[0], rows[1]
	if warm.Mode != "warm" || warm.Runs != 4 || len(warm.WallS) != 4 || cold.Mode != "cold" || cold.Runs != 2 {
		t.Fatalf("%+v %+v", warm, cold)
	}
	if warm.Session != "s1" || warm.Commit != "abc1234" || warm.RunID == "" || warm.ToolVersion != "1" || warm.Env.GoVersion == "" || warm.Env.MemAvailBefore <= 0 || warm.Env.BenchVersion != app.Version {
		t.Fatalf("metadata: %+v", warm)
	}
	logRaw, err := os.ReadFile(filepath.Join(e.Home, ".cache", "bench-engine", "bench.log.jsonl"))
	if err != nil || !strings.Contains(string(logRaw), warm.RunID) || !strings.Contains(string(logRaw), `"msg":"sample"`) {
		t.Fatalf("log: %v\n%s", err, logRaw)
	}
}

func TestMemoryCheckRefusesToMeasureWhenTheMinimumIsAbsurd(t *testing.T) {
	suite := suiteFile(t, `{"name":"s","dir":".","runs":1,"commands":[{"name":"c","argv":["true"]}]}`)
	_, _, err := run(t, env(t, ""), "run", "-lock", "", "-log", "", "-min-mem", "900T", suite)
	if err == nil || !strings.Contains(err.Error(), "available memory is below") {
		t.Fatalf("err = %v", err)
	}
}

func TestCompareReportsProofForEveryMetricAndAppendsHistory(t *testing.T) {
	hist := filepath.Join(t.TempDir(), "h.jsonl")
	tsv := filepath.Join(t.TempDir(), "raw.tsv")
	out, errOut, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "10", "-cpus", "", "-memory", "", "-a", "sleep 0.1", "-b", "true", "-history", hist, "-out", tsv)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	for _, want := range []string{"wall_s", "cpu_s", "maxrss_kib", "improvement", "Holm", "no significant change"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	raw, _ := os.ReadFile(tsv)
	var order []string
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n")[1:] {
		order = append(order, strings.Split(line, "\t")[1])
	}
	if strings.Join(order, "") != "ABBAABBAABBAABBAABBA" {
		t.Errorf("order %v", order)
	}
	rows, err := historyfile.Store{Path: hist}.Read()
	if err != nil || len(rows) != 2 || rows[1].BaselineTool != "A" || rows[1].Ratio >= 1 {
		t.Fatalf("rows=%+v err=%v", rows, err)
	}
}

func TestCompareJSONIsAReportOtherToolsCanRead(t *testing.T) {
	out, errOut, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "5", "-cpus", "", "-memory", "", "-a", "true", "-b", "true", "-format", "json")
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	var rep struct {
		RunID   string `json:"run_id"`
		Results []struct{ Name, Verdict string }
	}
	if err := json.Unmarshal([]byte(out), &rep); err != nil || len(rep.Results) != 3 || rep.RunID == "" {
		t.Fatalf("%v\n%s", err, out)
	}
}

func TestCompareRejectsBadInvocations(t *testing.T) {
	for _, args := range [][]string{
		{"compare", "-b", "true"},
		{"compare", "-a", "true", "-b", "true", "-runs", "0"},
		{"compare", "-a", "true", "-b", "true", "-resamples", "100"},
		{"compare", "-a", "true", "-b", "true", "-ok-exit", "x"},
		{"compare", "-a", "true", "-b", "true", "-max-regression", "-1"},
		{"compare", "-a", "true", "-b", "true", "-min-mem", "lots"},
		{"nope"},
		{},
	} {
		if _, _, err := run(t, env(t, ""), args...); err == nil {
			t.Errorf("%v: no error", args)
		}
	}
}

func historyWith(t *testing.T, baseWall, curWall float64) string {
	t.Helper()
	series := func(base float64) []float64 {
		out := make([]float64, 10)
		for i := range out {
			out[i] = base + 0.01*float64(i)
		}
		return out
	}
	row := func(session string, wall float64) schema.Row {
		return schema.Row{Date: "2026-11-22", RunID: session + "-id", Session: session, Commit: session + "0000000", Tool: "t", Target: "x", Mode: "warm", Runs: 10, MedianS: wall, WallS: series(wall), Source: "bench run"}
	}
	p := filepath.Join(t.TempDir(), "h.jsonl")
	if err := (historyfile.Store{Path: p}).Append(row("base", baseWall), row("cur", curWall)); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestGateFailsWithStatusContractOnAProvenRegression(t *testing.T) {
	out, _, err := run(t, env(t, ""), "gate", "-history", historyWith(t, 1, 1.3), "-baseline", "base", "-current", "cur")
	if !errors.Is(err, app.ErrRegression) || !strings.Contains(out, "decision: FAIL") || !strings.Contains(out, "regression") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestGatePassesAndSaysNoSignificantChange(t *testing.T) {
	out, _, err := run(t, env(t, ""), "gate", "-history", historyWith(t, 1, 1.0), "-baseline", "base", "-current", "cur0000000")
	if err != nil || !strings.Contains(out, "decision: PASS") || !strings.Contains(out, "no significant change") {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestGateJSONCarriesTheDecisionAndErrorsAreNotRegressions(t *testing.T) {
	out, _, err := run(t, env(t, ""), "gate", "-history", historyWith(t, 1, 1.3), "-baseline", "base", "-current", "cur", "-format", "json")
	var rep struct{ Fail bool }
	if !errors.Is(err, app.ErrRegression) || json.Unmarshal([]byte(out), &rep) != nil || !rep.Fail {
		t.Fatalf("err=%v\n%s", err, out)
	}
	for _, args := range [][]string{
		{"gate", "-history", "/absent", "-baseline", "a", "-current", "b"},
		{"gate", "-history", historyWith(t, 1, 1), "-baseline", "zz", "-current", "cur"},
		{"gate", "-history", historyWith(t, 1, 1), "-baseline", "base"},
		{"gate", "-history", historyWith(t, 1, 1), "-baseline", "base", "-current", "cur", "-max-regression", "x"},
	} {
		if _, _, err := run(t, env(t, ""), args...); err == nil || errors.Is(err, app.ErrRegression) {
			t.Errorf("%v: err = %v", args, err)
		}
	}
}

func TestHistoryPrintsATableAndJSONLines(t *testing.T) {
	p := historyWith(t, 1, 1)
	out, _, err := run(t, env(t, ""), "history", "-file", p)
	if err != nil || !strings.Contains(out, "median_s") || strings.Count(out, "\n") != 3 {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, _, err = run(t, env(t, ""), "history", "-file", p, "-format", "json")
	if err != nil || strings.Count(out, "\n") != 2 {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestDetectReadsStdinAndAFile(t *testing.T) {
	csv := "item,tool,detected\n1,x,true\n2,x,true\n3,x,true\n4,x,false\n1,y,true\n2,y,false\n3,y,false\n4,y,false\n"
	out, _, err := run(t, env(t, csv), "detect")
	if err != nil || !strings.Contains(out, "75.0%") || !strings.Contains(out, "McNemar x vs y: only x 2, only y 0, p = 0.5000 (exact)") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	p := filepath.Join(t.TempDir(), "d.csv")
	if err := os.WriteFile(p, []byte(csv), 0o600); err != nil {
		t.Fatal(err)
	}
	if out, _, err = run(t, env(t, ""), "detect", "-format", "json", p); err != nil || !strings.Contains(out, `"recall":0.75`) {
		t.Fatalf("err=%v\n%s", err, out)
	}
}

func TestCompareAndRunWriteAPrometheusTextFile(t *testing.T) {
	prom := filepath.Join(t.TempDir(), "m.prom")
	_, errOut, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "5", "-cpus", "", "-memory", "", "-a", "true", "-b", "true", "-metrics-file", prom)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	if m, _ := os.ReadFile(prom); !strings.Contains(string(m), `bench_wall_median_seconds{tool="B"`) {
		t.Fatalf("%s", m)
	}
	suite := suiteFile(t, `{"name":"s","dir":".","runs":2,"commands":[{"name":"c","argv":["true"]}]}`)
	if _, _, err := run(t, env(t, ""), "run", "-lock", "", "-log", "", "-min-mem", "0", "-metrics-file", prom, suite); err != nil {
		t.Fatal(err)
	}
	if m, _ := os.ReadFile(prom); !strings.Contains(string(m), `tool="c"`) {
		t.Fatalf("%s", m)
	}
}

func TestDoctorAlwaysExitsZeroAndReportsFindings(t *testing.T) {
	out, errOut, err := run(t, env(t, ""), "doctor", "-lock", "", "-log", "", "-runs", "3", "-cpus", "", "-cv-warn", "100000%")
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	for _, want := range []string{"governor", "ASLR", "CPU 0", "perf_event_paranoid", "load average", "available memory", "pilot run", "doctor always exits 0"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

func TestDoctorJSONAndAFailingPilotAreWarningsNotErrors(t *testing.T) {
	out, _, err := run(t, env(t, ""), "doctor", "-lock", "", "-log", "", "-cpus", "", "-cmd", "definitely-not-a-command-x", "-format", "json")
	var rep struct {
		Findings []struct{ Name, Status string }
		Warnings int
	}
	if err != nil || json.Unmarshal([]byte(out), &rep) != nil || rep.Warnings < 1 {
		t.Fatalf("%v\n%s", err, out)
	}
	if _, _, err := run(t, env(t, ""), "doctor", "-no-pilot", "-runs", "1"); err == nil {
		t.Fatal("bad flags still fail")
	}
}

func TestGateAppliesPoliciesFromFlagsAndFromTheSuite(t *testing.T) {
	h := historyWith(t, 1, 1.3)
	out, _, err := run(t, env(t, ""), "gate", "-history", h, "-baseline", "base", "-current", "cur", "-policy", "wall=ignore", "-policy", "cpu=ignore", "-policy", "rss=ignore")
	if err != nil || !strings.Contains(out, "ignored") || !strings.Contains(out, "decision: PASS") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	s := suiteFile(t, `{"name":"s","runs":1,"commands":[{"name":"c","argv":["true"]}],"policies":{"wall_s":"static:0.5"}}`)
	out, _, err = run(t, env(t, ""), "gate", "-history", h, "-baseline", "base", "-current", "cur", "-suite", s, "-policy", "cpu_s=ignore", "-policy", "rss=ignore")
	if !errors.Is(err, app.ErrRegression) || !strings.Contains(out, "policy static:0.5") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	for _, bad := range []string{"wall", "joules=ignore", "wall=fast", "wall,cpu=ignore"} {
		if _, _, err := run(t, env(t, ""), "gate", "-history", h, "-baseline", "base", "-current", "cur", "-policy", bad); err == nil {
			t.Errorf("-policy %q accepted", bad)
		}
	}
	badSuite := suiteFile(t, `{"name":"s","runs":1,"commands":[{"name":"c","argv":["true"]}],"policies":{"wall_s":"static"}}`)
	if _, _, err := run(t, env(t, ""), "gate", "-history", h, "-baseline", "base", "-current", "cur", "-suite", badSuite); err == nil {
		t.Error("a bad suite policy must be rejected")
	}
}

func stepHistory(t *testing.T) string {
	t.Helper()
	var rows []schema.Row
	for i := range 40 {
		level := 1.0
		if i >= 25 {
			level = 1.5
		}
		jitter := float64(i*7%5) / 100
		w := []float64{level + jitter, level + jitter + 0.01, level + jitter - 0.01}
		rows = append(rows, schema.Row{
			Date: "2026-11-22", RunID: "r", Session: "s" + string(rune('A'+i/26)) + string(rune('a'+i%26)), Commit: "c0000" + string(rune('a'+i%26)) + string(rune('0'+i/26)), Tool: "t", Target: "x", Mode: "warm",
			Runs: 3, MedianS: level, WallS: w, Source: "bench run",
		})
	}
	p := filepath.Join(t.TempDir(), "h.jsonl")
	if err := (historyfile.Store{Path: p}).Append(rows...); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestChangesPrintsTheChangePointWithItsCommitAndMagnitude(t *testing.T) {
	out, _, err := run(t, env(t, ""), "changes", "-history", stepHistory(t), "-metric", "wall", "-target", "x")
	if err != nil || !strings.Contains(out, "change at point 25") || !strings.Contains(out, "slower") || !strings.Contains(out, "commit c0000z0") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	js, _, err := run(t, env(t, ""), "changes", "-history", stepHistory(t), "-target", "x", "-format", "json")
	var rep []struct {
		Points  int
		Changes []struct{ Index int }
	}
	if err != nil || json.Unmarshal([]byte(js), &rep) != nil || len(rep) != 1 || rep[0].Points != 40 || len(rep[0].Changes) != 1 || rep[0].Changes[0].Index != 25 {
		t.Fatalf("err=%v\n%s", err, js)
	}
	for _, args := range [][]string{{"changes", "-history", stepHistory(t)}, {"changes", "-history", stepHistory(t), "-target", "nope"}, {"changes", "-history", stepHistory(t), "-target", "x", "-metric", "instructions"}} {
		if _, _, err := run(t, env(t, ""), args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestHistoryExportsForOtherTools(t *testing.T) {
	p := historyWith(t, 1, 1.3)
	out, _, err := run(t, env(t, ""), "history", "-file", p, "-export", "hyperfine-json")
	var hf struct {
		SchemaVersion int `json:"schema_version"`
		Results       []struct{ Command string }
	}
	if err != nil || json.Unmarshal([]byte(out), &hf) != nil || hf.SchemaVersion != 2 || len(hf.Results) != 2 {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, _, err = run(t, env(t, ""), "history", "-file", p, "-export", "github-benchmark", "-session", "cur")
	var gb []struct{ Name, Unit string }
	if err != nil || json.Unmarshal([]byte(out), &gb) != nil || len(gb) == 0 || gb[0].Unit != "s" || !strings.Contains(gb[0].Name, "wall_s") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	for _, args := range [][]string{{"history", "-file", p, "-export", "csv"}, {"history", "-file", p, "-export", "hyperfine-json", "-session", "nope"}} {
		if _, _, err := run(t, env(t, ""), args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}

func TestMarkdownFormatForGateAndCompare(t *testing.T) {
	out, _, err := run(t, env(t, ""), "gate", "-history", historyWith(t, 1, 1.3), "-baseline", "base", "-current", "cur", "-format", "markdown")
	if !errors.Is(err, app.ErrRegression) || !strings.Contains(out, "**bench gate: FAIL") || !strings.Contains(out, "| metric |") || !strings.Contains(out, "| wall_s |") {
		t.Fatalf("err=%v\n%s", err, out)
	}
	out, errOut, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "10", "-cpus", "", "-memory", "", "-a", "true", "-b", "true", "-format", "markdown")
	if err != nil || !strings.Contains(out, "**bench compare**") || !strings.Contains(out, "| wall_s |") {
		t.Fatalf("err=%v\n%s\n%s", err, out, errOut)
	}
}
