package perfstat_test

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/versatile-sh/bench-engine/perfstat"
)

func TestStartWrapsTheCommandAndReadsTheFile(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "perf")
	if err := os.WriteFile(bin, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	c, err := perfstat.Counter{Bin: bin, TempDir: t.TempDir()}.Start([]string{"instructions"})
	if err != nil {
		t.Fatal(err)
	}
	p := c.Prefix()
	if p[0] != bin || !slices.Contains(p, "instructions:u") || p[len(p)-1] != "--" {
		t.Fatalf("prefix = %v", p)
	}
	if _, err := c.Read(); err == nil {
		t.Fatal("an empty counter file must be an error")
	}
	if err := os.WriteFile(p[slices.Index(p, "-o")+1], []byte("42,,instructions:u,1,100.00,,\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if got, err := c.Read(); err != nil || got["instructions"] != 42 {
		t.Fatalf("Read = %v, %v", got, err)
	}
	c.Close()
}

func TestStartFailsWithoutPerf(t *testing.T) {
	if _, err := (perfstat.Counter{Bin: filepath.Join(t.TempDir(), "missing")}).Start([]string{"cycles"}); err == nil {
		t.Fatal("a missing perf must be an error, not a fallback")
	}
}
