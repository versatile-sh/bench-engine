// Package port declares what the benchmark service needs from the outside: a clock, a process runner, a lock, a memory gauge and a history store.
package port

import (
	"context"
	"io"
	"time"

	"github.com/versatile-sh/bench-engine/schema"
)

// Clock returns the current time; the composition root passes time.Now, tests pass a fake.
type Clock func() time.Time

// Request is one process to run: its argv in dir, env appended to the inherited environment, its stdin and where stdout and stderr go (Err defaults to Out).
type Request struct {
	Dir  string
	Env  []string
	In   io.Reader
	Out  io.Writer
	Err  io.Writer
	Argv []string
}

// Runner runs a command and reads what the kernel accounted for it.
type Runner interface {
	Run(ctx context.Context, req Request) (schema.Sample, error)
}

// Locker serialises measurements: Acquire blocks until no other measurement holds the lock, then returns its release.
type Locker interface {
	Acquire(ctx context.Context) (release func() error, err error)
}

// Gauge reads the memory the machine can still hand out, in KiB.
type Gauge interface {
	AvailableKiB() (int64, error)
}

// History is an append-only store of rows.
type History interface {
	Append(rows ...schema.Row) error
	Read() ([]schema.Row, error)
}

// Counter prepares hardware counting for a run: Start returns the counting of the given metrics or an error when the machine cannot count.
type Counter interface {
	Start(metrics []string) (Counting, error)
}

// Counting is one counted run: Prefix goes in front of the command, Read returns the totals after it ended and Close removes what Start made.
type Counting interface {
	Prefix() []string
	Read() (map[string]int64, error)
	Close()
}

// Repo is the source repository of a bisection: it names commits and checks them out in a temporary worktree it removes on Close.
type Repo interface {
	Resolve(ctx context.Context, ref string) (string, error)
	Range(ctx context.Context, good, bad string) ([]string, error)
	Subject(ctx context.Context, commit string) (string, error)
	Checkout(ctx context.Context, commit string) (dir string, err error)
	Close(ctx context.Context) error
}
