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
