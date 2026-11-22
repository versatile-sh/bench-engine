// Package gitrepo implements port.Repo on the git command line, walking commits in a temporary worktree of the repository.
package gitrepo

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

const abbrev = "--abbrev=12"

// Repo is the repository at Dir, run with the environment Env; the first Checkout creates the temporary worktree.
type Repo struct {
	Dir  string
	Env  []string
	tmp  string
	made bool
}

func (r *Repo) git(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = scrubbed(r.Env)
	var out, errOut bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errOut
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(errOut.String()))
	}
	return strings.TrimSpace(out.String()), nil
}

func scrubbed(env []string) []string {
	var out []string
	for _, kv := range env {
		switch name, _, _ := strings.Cut(kv, "="); name {
		case "GIT_DIR", "GIT_INDEX_FILE", "GIT_WORK_TREE", "GIT_COMMON_DIR", "GIT_PREFIX", "GIT_OBJECT_DIRECTORY", "GIT_ALTERNATE_OBJECT_DIRECTORIES":
		default:
			out = append(out, kv)
		}
	}
	return out
}

// Resolve returns the 12-character commit of a ref.
func (r *Repo) Resolve(ctx context.Context, ref string) (string, error) {
	if strings.HasPrefix(ref, "-") {
		return "", fmt.Errorf("ref %q looks like an option", ref)
	}
	return r.git(ctx, r.Dir, "rev-parse", "--verify", "--short=12", ref+"^{commit}")
}

// Range lists the commits reachable from bad and not from good, oldest first, in git's topological order.
func (r *Repo) Range(ctx context.Context, good, bad string) ([]string, error) {
	out, err := r.git(ctx, r.Dir, "rev-list", "--reverse", "--topo-order", "--abbrev-commit", abbrev, good+".."+bad)
	if err != nil || out == "" {
		return nil, errors.Join(err, errors.New("no commits between good and bad"))
	}
	return strings.Split(out, "\n"), nil
}

// Subject returns the first line of a commit message.
func (r *Repo) Subject(ctx context.Context, commit string) (string, error) {
	return r.git(ctx, r.Dir, "log", "-1", "--format=%s", commit)
}

// Checkout puts the temporary worktree on commit, creating it the first time, and returns its directory.
func (r *Repo) Checkout(ctx context.Context, commit string) (string, error) {
	if !r.made {
		dir, err := os.MkdirTemp("", "bench-bisect-*")
		if err != nil {
			return "", err
		}
		if _, err := r.git(ctx, r.Dir, "worktree", "add", "--detach", "--force", dir, commit); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		r.tmp, r.made = dir, true
		return dir, nil
	}
	_, err := r.git(ctx, r.tmp, "checkout", "--detach", "--force", commit)
	return r.tmp, err
}

// Close removes the temporary worktree, also after a cancelled context.
func (r *Repo) Close(ctx context.Context) error {
	if r.tmp == "" {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	_, err := r.git(ctx, r.Dir, "worktree", "remove", "--force", r.tmp)
	if rmErr := os.RemoveAll(r.tmp); rmErr != nil && err == nil {
		err = rmErr
	}
	_, pruneErr := r.git(ctx, r.Dir, "worktree", "prune")
	r.tmp, r.made = "", false
	return errors.Join(err, pruneErr)
}
