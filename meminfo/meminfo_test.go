package meminfo_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/versatile-sh/bench-engine/meminfo"
)

func write(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "meminfo")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestAvailableKiBReadsTheMemAvailableLine(t *testing.T) {
	got, err := meminfo.Gauge{Path: write(t, "MemTotal:   100 kB\nMemAvailable:   4242 kB\n")}.AvailableKiB()
	if err != nil || got != 4242 {
		t.Fatalf("got %d, %v", got, err)
	}
}

func TestAvailableKiBFailsWithoutTheLineOrTheFile(t *testing.T) {
	if _, err := (meminfo.Gauge{Path: write(t, "MemTotal: 1 kB\n")}).AvailableKiB(); err == nil {
		t.Fatal("no error without the line")
	}
	if _, err := (meminfo.Gauge{Path: filepath.Join(t.TempDir(), "absent")}).AvailableKiB(); err == nil {
		t.Fatal("no error without the file")
	}
}

func TestTheRealProcFileIsReadable(t *testing.T) {
	if got, err := (meminfo.Gauge{}).AvailableKiB(); err != nil || got <= 0 {
		t.Fatalf("got %d, %v", got, err)
	}
}
