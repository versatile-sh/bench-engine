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

// Request is one process to run: its argv in dir, env appended to the inherited environment, and where stdout and stderr go.
type Request struct {
	Dir  string
	Env  []string
	Out  io.Writer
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
