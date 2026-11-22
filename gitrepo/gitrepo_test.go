package gitrepo_test

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/gitrepo"
)

func hermetic(t *testing.T) {
	t.Helper()
	for _, k := range []string{"GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX"} {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", "/dev/null")
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), "git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@t", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func repo(t *testing.T, costs ...string) (string, []string) {
	t.Helper()
	hermetic(t)
	dir := t.TempDir()
	git(t, dir, "init", "-q", "-b", "main")
	var shas []string
	for i, c := range costs {
		if err := os.WriteFile(filepath.Join(dir, "cost"), []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
		git(t, dir, "add", "cost")
		git(t, dir, "commit", "-q", "-m", "commit "+string(rune('a'+i)))
		shas = append(shas, git(t, dir, "rev-parse", "--short=12", "HEAD"))
	}
	return dir, shas
}

func TestRepoWalksCommitsInATemporaryWorktreeAndRemovesIt(t *testing.T) {
	dir, shas := repo(t, "1", "2", "3", "4")
	r := &gitrepo.Repo{Dir: dir, Env: os.Environ()}
	ctx := context.Background()
	good, err := r.Resolve(ctx, "main~3")
	if err != nil || good != shas[0] {
		t.Fatalf("Resolve = %q, %v, want %q", good, err, shas[0])
	}
	got, err := r.Range(ctx, shas[0], "main")
	if err != nil || strings.Join(got, ",") != strings.Join(shas[1:], ",") {
		t.Fatalf("Range = %v, %v, want %v", got, err, shas[1:])
	}
	if s, err := r.Subject(ctx, shas[2]); err != nil || s != "commit c" {
		t.Fatalf("Subject = %q, %v", s, err)
	}
	wt, err := r.Checkout(ctx, shas[1])
	if err != nil || wt == dir {
		t.Fatalf("Checkout = %q, %v", wt, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(wt, "cost")); string(raw) != "2" {
		t.Fatalf("worktree holds cost %q at the second commit", raw)
	}
	if wt2, err := r.Checkout(ctx, shas[3]); err != nil || wt2 != wt {
		t.Fatalf("the worktree is reused: %q, %v", wt2, err)
	}
	if raw, _ := os.ReadFile(filepath.Join(wt, "cost")); string(raw) != "4" {
		t.Fatalf("worktree holds cost %q at the fourth commit", raw)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("the worktree %s must be gone: %v", wt, err)
	}
	if list := git(t, dir, "worktree", "list"); strings.Count(list, "\n") != 0 {
		t.Fatalf("git still lists the worktree:\n%s", list)
	}
	if err := r.Close(ctx); err != nil {
		t.Fatalf("closing twice: %v", err)
	}
}

func TestRepoReportsBadRefsAndEmptyRanges(t *testing.T) {
	dir, shas := repo(t, "1", "2")
	r := &gitrepo.Repo{Dir: dir, Env: os.Environ()}
	if _, err := r.Resolve(context.Background(), "nope"); err == nil {
		t.Fatal("an unknown ref must be an error")
	}
	if _, err := r.Range(context.Background(), shas[1], shas[0]); err == nil {
		t.Fatal("an empty range must be an error")
	}
	if _, err := r.Checkout(context.Background(), "deadbeef"); err == nil {
		t.Fatal("an unknown commit must be an error")
	}
	if err := r.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}
