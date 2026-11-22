package process_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/process"
	"github.com/versatile-sh/bench-engine/schema"
)

const childEnv = "BENCH_PROCESS_CHILD"

func TestMain(m *testing.M) {
	if mode := os.Getenv(childEnv); mode != "" {
		child(mode)
	}
	os.Exit(m.Run())
}

func child(mode string) {
	switch mode {
	case "alloc":
		buf := make([]byte, 64<<20)
		for i := range buf {
			buf[i] = byte(i)
		}
		fmt.Println("allocated", len(buf))
		os.Exit(0)
	case "spawn":
		c := exec.Command("sleep", "60")
		if err := c.Start(); err != nil {
			os.Exit(98)
		}
		os.WriteFile(os.Getenv(childEnv+"_PID"), []byte(strconv.Itoa(c.Process.Pid)), 0o600)
		time.Sleep(time.Minute)
		os.Exit(0)
	case "fail":
		fmt.Println("failing")
		os.Exit(3)
	}
	os.Exit(99)
}

func TestRunReportsOutputExitCPUAndPeakMemory(t *testing.T) {
	var out bytes.Buffer
	s, err := run(t.Context(), t.TempDir(), []string{childEnv + "=alloc"}, &out, os.Args[0])
	if err != nil {
		t.Fatal(err)
	}
	if s.Exit != 0 || !strings.Contains(out.String(), "allocated") {
		t.Fatalf("exit=%d out=%q", s.Exit, out.String())
	}
	if s.MaxRSSKiB < 64<<10 {
		t.Fatalf("peak RSS %d KiB is below the 64 MiB the child touched", s.MaxRSSKiB)
	}
	if s.Wall <= 0 || s.User+s.Sys <= 0 {
		t.Fatalf("wall=%v cpu=%v", s.Wall, s.User+s.Sys)
	}
}

func TestRunReturnsTheExitCodeOfAFailingCommand(t *testing.T) {
	s, err := run(t.Context(), t.TempDir(), []string{childEnv + "=fail"}, &bytes.Buffer{}, os.Args[0])
	if err != nil || s.Exit != 3 {
		t.Fatalf("exit=%d err=%v, want 3 and no error", s.Exit, err)
	}
}

func TestRunFailsWhenTheCommandCannotStart(t *testing.T) {
	if _, err := run(t.Context(), t.TempDir(), nil, &bytes.Buffer{}, filepath.Join(t.TempDir(), "absent")); err == nil {
		t.Fatal("no error for a missing binary")
	}
	if _, err := run(t.Context(), t.TempDir(), nil, &bytes.Buffer{}); err == nil {
		t.Fatal("no error for an empty command")
	}
}

func alive(pid int) bool {
	raw, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	_, rest, _ := strings.Cut(string(raw), ") ")
	return !strings.HasPrefix(rest, "Z")
}

func TestRunKillsTheWholeProcessGroupOnTimeout(t *testing.T) {
	pidFile := filepath.Join(t.TempDir(), "pid")
	ctx, cancel := context.WithTimeout(t.Context(), 1500*time.Millisecond)
	defer cancel()
	if _, err := run(ctx, t.TempDir(), []string{childEnv + "=spawn", childEnv + "_PID=" + pidFile}, &bytes.Buffer{}, os.Args[0]); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the child never started its grandchild: %v", err)
	}
	pid, err := strconv.Atoi(string(raw))
	if err != nil {
		t.Fatal(err)
	}
	for range 40 {
		if !alive(pid) {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Fatalf("grandchild %d outlived the timeout", pid)
}

func run(ctx context.Context, dir string, env []string, out *bytes.Buffer, argv ...string) (schema.Sample, error) {
	return process.Runner{Now: time.Now}.Run(ctx, port.Request{Dir: dir, Env: env, Out: out, Argv: argv})
}
