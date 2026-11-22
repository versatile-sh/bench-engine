// Package process runs a command in its own process group and reads its rusage; on timeout the whole group is killed.
package process

import (
	"context"
	"errors"
	"os/exec"
	"syscall"
	"time"

	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/schema"
)

const killGrace = 2 * time.Second

// Runner implements port.Runner on os/exec, timed with Now.
type Runner struct {
	Now port.Clock
}

// Run executes req.Argv in req.Dir until ctx ends, then kills its whole process group.
func (r Runner) Run(ctx context.Context, req port.Request) (schema.Sample, error) {
	if len(req.Argv) == 0 {
		return schema.Sample{}, errors.New("empty command")
	}
	cmd := exec.CommandContext(ctx, req.Argv[0], req.Argv[1:]...)
	cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = req.Dir, req.In, req.Out, req.Out
	if req.Err != nil {
		cmd.Stderr = req.Err
	}
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	cmd.WaitDelay = killGrace
	cmd.Env = append(cmd.Environ(), req.Env...)
	start := r.Now()
	err := cmd.Run()
	wall := r.Now().Sub(start)
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		return schema.Sample{}, err
	}
	ru, ok := cmd.ProcessState.SysUsage().(*syscall.Rusage)
	if !ok {
		return schema.Sample{}, errors.New("no rusage on this platform")
	}
	return schema.Sample{
		Wall:      wall,
		User:      time.Duration(ru.Utime.Nano()),
		Sys:       time.Duration(ru.Stime.Nano()),
		MaxRSSKiB: ru.Maxrss,
		Exit:      cmd.ProcessState.ExitCode(),
	}, nil
}
