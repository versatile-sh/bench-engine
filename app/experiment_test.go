package app_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/versatile-sh/bench-engine/app"
	"github.com/versatile-sh/bench-engine/historyfile"
)

func TestExperimentRunReturnsControlOutputPublishesAndReports(t *testing.T) {
	dir := t.TempDir()
	hist, logf := filepath.Join(dir, "h.jsonl"), filepath.Join(dir, "m.jsonl")
	ctl := script(t, "cat; printf 'b\\na\\n'; exit 1")
	same := script(t, "cat; printf 'a\\nb\\n'; exit 1")
	diff := script(t, "echo different; exit 1")
	runOne := func(candidate, mode string) (string, error) {
		out, errOut, err := run(t, env(t, "in\n"), "experiment", "run", "-name", "lint", "-history", hist, "-log", logf, "-compare", mode,
			"-control", ctl, "-candidate", candidate, "--", "arg1")
		if errOut != "" {
			t.Fatalf("stderr: %s", errOut)
		}
		return out, err
	}
	for range 3 {
		out, err := runOne(same, "lines-set")
		var ee app.ExitError
		if !errors.As(err, &ee) || ee.Code != 1 || out != "in\nb\na\n" {
			t.Fatalf("out=%q err=%v", out, err)
		}
	}
	out, err := runOne(diff, "lines-set")
	if out != "in\nb\na\n" || err == nil {
		t.Fatalf("control output must win: %q %v", out, err)
	}
	rows, err := historyfile.Store{Path: hist}.Read()
	if err != nil || len(rows) != 8 {
		t.Fatalf("%v %d", err, len(rows))
	}
	rep, _, err := run(t, env(t, ""), "experiment", "report", "-history", hist, "-name", "lint")
	if err != nil || !strings.Contains(rep, "matched 3, mismatched 1, ignored 0") || !strings.Contains(rep, "candidate candidate differs from control: 1 mismatches in 4 runs") {
		t.Fatalf("%v\n%s", err, rep)
	}
	js, _, err := run(t, env(t, ""), "experiment", "report", "-history", hist, "-name", "lint", "-format", "json")
	if err != nil || !strings.Contains(js, `"mismatched":1`) {
		t.Fatalf("%v\n%s", err, js)
	}
}

func TestExperimentRunLogsMismatchAsJSONLine(t *testing.T) {
	logf := filepath.Join(t.TempDir(), "m.jsonl")
	_, _, err := run(t, env(t, ""), "experiment", "run", "-name", "n", "-log", logf, "-control", "echo one", "-candidate", "echo two")
	if err != nil {
		t.Fatal(err)
	}
	raw := readFile(t, logf)
	if !strings.Contains(raw, `"msg":"experiment mismatch"`) || !strings.Contains(raw, `"candidate_value":{"exit":0,"stdout":"two\n"}`) {
		t.Fatal(raw)
	}
}

func TestExperimentRunRejectsBadInput(t *testing.T) {
	for _, args := range [][]string{
		{"experiment", "run", "-control", "true", "-candidate", "true"},
		{"experiment", "run", "-name", "n", "-control", "true"},
		{"experiment", "run", "-name", "n", "-control", "true", "-candidate", "true", "-compare", "x"},
		{"experiment", "report", "-name", "n"},
		{"experiment"},
	} {
		if _, _, err := run(t, env(t, ""), args...); err == nil {
			t.Errorf("%v must fail", args)
		}
	}
}

func readFile(t *testing.T, path string) string {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func script(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "cmd.sh")
	if err := os.WriteFile(p, []byte("#!/bin/sh\n"+body+"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	return p
}
