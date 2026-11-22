// Package service runs benchmark suites and A/B comparisons under the measurement lock and the free-memory check.
package service

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"time"

	"github.com/versatile-sh/bench-engine/core/suite"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

// ErrLowMemory is returned when less than the configured memory is available before a run.
var ErrLowMemory = errors.New("available memory is below the minimum")

// Deps are the outside world of an Engine; Log defaults to a discarding logger.
type Deps struct {
	Runner     port.Runner
	Lock       port.Locker
	Gauge      port.Gauge
	Log        *slog.Logger
	RemoveAll  func(path string) error
	Create     func(path string) (io.WriteCloser, error)
	MinFreeKiB int64
}

// Engine measures commands.
type Engine struct {
	Deps
}

// New returns an Engine over deps.
func New(d Deps) Engine {
	if d.Log == nil {
		d.Log = slog.New(slog.DiscardHandler)
	}
	return Engine{d}
}

// Hold takes the measurement lock, waiting for any other measurement to finish; call the release when the whole measurement is done.
func (e Engine) Hold(ctx context.Context) (func(), error) {
	if e.Lock == nil {
		return func() {}, nil
	}
	e.Log.InfoContext(ctx, "lock wait")
	release, err := e.Lock.Acquire(ctx)
	if err != nil {
		return nil, err
	}
	e.Log.InfoContext(ctx, "lock held")
	return func() {
		if err := release(); err != nil {
			e.Log.ErrorContext(ctx, "lock release", "error", err.Error())
		}
	}, nil
}

// Available reads the available memory in KiB, 0 when no gauge is configured.
func (e Engine) Available(ctx context.Context) int64 {
	if e.Gauge == nil {
		return 0
	}
	kib, err := e.Gauge.AvailableKiB()
	if err != nil {
		e.Log.WarnContext(ctx, "memory gauge", "error", err.Error())
		return 0
	}
	return kib
}

func (e Engine) checkMemory(ctx context.Context) error {
	if e.MinFreeKiB <= 0 || e.Gauge == nil {
		return nil
	}
	kib, err := e.Gauge.AvailableKiB()
	if err != nil {
		return fmt.Errorf("memory gauge: %w", err)
	}
	if kib < e.MinFreeKiB {
		e.Log.ErrorContext(ctx, "memory check failed", "available_kib", kib, "minimum_kib", e.MinFreeKiB)
		return fmt.Errorf("%w: %d MiB available, %d MiB required", ErrLowMemory, kib>>10, e.MinFreeKiB>>10)
	}
	return nil
}

// Once runs argv wrapped for cpus under the suite budget, after the memory check; a run stopped by the suite timeout has Exit -9 and timedOut true.
func (e Engine) Once(ctx context.Context, s schema.Suite, argv []string, cpus string, sink io.Writer) (sm schema.Sample, timedOut bool, err error) {
	if err := e.checkMemory(ctx); err != nil {
		return schema.Sample{}, false, err
	}
	rctx, cancel := runContext(ctx, s.Timeout)
	defer cancel()
	sm, err = e.Runner.Run(rctx, port.Request{Dir: s.Dir, Env: suite.Env(s, cpus), Out: sink, Argv: suite.Wrap(s, cpus, argv)})
	if err != nil {
		return sm, false, err
	}
	if timedOut = s.Timeout > 0 && rctx.Err() != nil && ctx.Err() == nil; timedOut {
		sm.Exit = -9
	}
	e.Log.InfoContext(ctx, "sample", "cpus", cpus, "wall_s", sm.Wall.Seconds(), "cpu_s", (sm.User + sm.Sys).Seconds(), "maxrss_kib", sm.MaxRSSKiB, "exit", sm.Exit, "timed_out", timedOut)
	return sm, timedOut, nil
}

func runContext(ctx context.Context, timeoutS int) (context.Context, context.CancelFunc) {
	if timeoutS > 0 {
		return context.WithTimeout(ctx, time.Duration(timeoutS)*time.Second)
	}
	return context.WithCancel(ctx)
}
