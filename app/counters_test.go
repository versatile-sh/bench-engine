package app_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const fakePerf = `#!/bin/sh
out=$6
shift 7
n=100000
case "$*" in *" b") n=200000;; esac
printf '%s,,instructions:u,1,100.00,,\n' "$((n + $(date +%N) % 50))" > "$out"
exec "$@"
`

func withFakePerf(t *testing.T, body string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "perf"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func TestCompareInstructionsUsesTheSameProofAndRecordsTheSeries(t *testing.T) {
	withFakePerf(t, fakePerf)
	hist := filepath.Join(t.TempDir(), "h.jsonl")
	out, errOut, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "10", "-cpus", "", "-memory", "", "-metric", "instructions", "-a", "true a", "-b", "true b", "-history", hist)
	if err != nil {
		t.Fatalf("%v\n%s", err, errOut)
	}
	if !strings.Contains(out, "instructions") || strings.Contains(out, "wall_s") || !strings.Contains(out, "Holm") {
		t.Fatalf("output:\n%s", out)
	}
	raw, _ := os.ReadFile(hist)
	if !strings.Contains(string(raw), `"counters":{"instructions":[`) {
		t.Fatalf("history lacks the counter series:\n%s", raw)
	}
}

func TestCompareInstructionsFailsClearlyWhenPerfCannotCount(t *testing.T) {
	withFakePerf(t, "#!/bin/sh\nexit 255\n")
	_, _, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-min-mem", "0", "-runs", "2", "-cpus", "", "-memory", "", "-metric", "instructions", "-a", "true", "-b", "true")
	if err == nil || !strings.Contains(err.Error(), "hardware counters unavailable") {
		t.Fatalf("err = %v", err)
	}
}

func TestCompareRejectsAnUnknownMetric(t *testing.T) {
	if _, _, err := run(t, env(t, ""), "compare", "-lock", "", "-log", "", "-a", "true", "-b", "true", "-metric", "joules"); err == nil {
		t.Fatal("an unknown metric must be rejected")
	}
}
