// Package flock serialises measurements across processes with an advisory file lock, so two benchmarks never overlap.
package flock

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
	"time"
)

const defaultPoll = 100 * time.Millisecond

// Locker implements port.Locker on flock(2) of the file at Path, polling every Poll (100 ms when zero).
type Locker struct {
	Path string
	Poll time.Duration
}

// Acquire blocks until the lock is free or ctx ends; the release function unlocks and closes the file.
func (l Locker) Acquire(ctx context.Context) (func() error, error) {
	if err := os.MkdirAll(filepath.Dir(l.Path), 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(l.Path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	poll := l.Poll
	if poll <= 0 {
		poll = defaultPoll
	}
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if err == nil {
			return func() error { return f.Close() }, nil
		}
		if err != syscall.EWOULDBLOCK {
			f.Close()
			return nil, err
		}
		select {
		case <-ctx.Done():
			f.Close()
			return nil, fmt.Errorf("waiting for the measurement lock %s: %w", l.Path, ctx.Err())
		case <-time.After(poll):
		}
	}
}
