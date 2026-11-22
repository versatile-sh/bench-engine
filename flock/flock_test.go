package flock_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/flock"
)

func TestASecondAcquireWaitsForTheRelease(t *testing.T) {
	l := flock.Locker{Path: filepath.Join(t.TempDir(), "sub", "m.lock"), Poll: 5 * time.Millisecond}
	release, err := l.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	got := make(chan error, 1)
	go func() {
		r, err := l.Acquire(t.Context())
		if err == nil {
			err = r()
		}
		got <- err
	}()
	select {
	case <-got:
		t.Fatal("the second acquire did not wait")
	case <-time.After(100 * time.Millisecond):
	}
	if err := release(); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-got:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("the second acquire never got the lock")
	}
}

func TestAcquireGivesUpWhenTheContextEnds(t *testing.T) {
	l := flock.Locker{Path: filepath.Join(t.TempDir(), "m.lock"), Poll: 5 * time.Millisecond}
	release, err := l.Acquire(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	ctx, cancel := context.WithTimeout(t.Context(), 50*time.Millisecond)
	defer cancel()
	if _, err := l.Acquire(ctx); err == nil {
		t.Fatal("no error after the deadline")
	}
}
