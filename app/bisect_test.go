package app_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func TestBisectFindsTheCommitThatMadeTheCommandSlower(t *testing.T) {
	for _, k := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	dir := t.TempDir()
	gitIn(t, dir, "init", "-q", "-b", "main")
	if err := os.WriteFile(filepath.Join(dir, "run.sh"), []byte("sleep $(cat cost)\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var shas []string
	for _, cost := range []string{"0.05", "0.05", "0.05", "0.25", "0.25"} {
		if err := os.WriteFile(filepath.Join(dir, "cost"), []byte(cost), 0o600); err != nil {
			t.Fatal(err)
		}
		gitIn(t, dir, "add", ".")
		gitIn(t, dir, "commit", "-q", "--allow-empty", "-m", "cost "+cost)
		shas = append(shas, gitIn(t, dir, "rev-parse", "--short=12", "HEAD"))
	}
	hist := filepath.Join(t.TempDir(), "h.jsonl")
	args := []string{"bisect", "-lock", "", "-log", "", "-min-mem", "0", "-cpus", "", "-memory", "", "-repo", dir, "-good", shas[0], "-bad", shas[4], "-build", "true", "-run", "sh run.sh", "-history", hist, "-max-regression", "100%"}
	out, errOut, err := run(t, env(t, ""), args...)
	if err != nil || !strings.Contains(out, "first bad commit: "+shas[3]+" cost 0.25") || !strings.Contains(out, "monotonic") {
		t.Fatalf("err=%v\n%s\n%s", err, out, errOut)
	}
	out, _, err = run(t, env(t, ""), append(args, "-format", "json")...)
	var res struct {
		First string
		Steps []struct{ Cached bool }
	}
	if err != nil || json.Unmarshal([]byte(out), &res) != nil || res.First != shas[3] || len(res.Steps) == 0 {
		t.Fatalf("err=%v\n%s", err, out)
	}
	for _, s := range res.Steps {
		if !s.Cached {
			t.Fatalf("the second pass must be served by the history: %s", out)
		}
	}
	if list := gitIn(t, dir, "worktree", "list"); strings.Contains(list, "bench-bisect") {
		t.Fatalf("the temporary worktree must be gone:\n%s", list)
	}
}

func TestBisectRejectsBadInvocations(t *testing.T) {
	for _, args := range [][]string{
		{"bisect", "-bad", "x", "-run", "true"},
		{"bisect", "-good", "x", "-run", "true"},
		{"bisect", "-good", "x", "-bad", "y"},
		{"bisect", "-good", "x", "-bad", "y", "-run", "true", "-metric", "joules"},
		{"bisect", "-good", "x", "-bad", "y", "-run", "true", "-max-regression", "x"},
	} {
		if _, _, err := run(t, env(t, ""), args...); err == nil {
			t.Errorf("%v accepted", args)
		}
	}
}
