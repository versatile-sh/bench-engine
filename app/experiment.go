package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strings"

	"github.com/versatile-sh/bench-engine/core/experiment"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/port"
	"github.com/versatile-sh/bench-engine/process"
	"github.com/versatile-sh/bench-engine/publish"
	"github.com/versatile-sh/bench-engine/service"
)

// ExitError asks main to exit with the control's own status, without printing anything.
type ExitError struct {
	Code int
}

// Error renders the status.
func (e ExitError) Error() string { return fmt.Sprintf("exit status %d", e.Code) }

func experimentCmd(env Env, args []string, out, errOut io.Writer) error {
	if len(args) > 0 {
		switch args[0] {
		case "run":
			return experimentRun(env, args[1:], out, errOut)
		case "report":
			return experimentReport(args[1:], out, errOut)
		}
	}
	return errors.New(usage)
}

func experimentRun(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("experiment run", errOut)
	name := fs.String("name", "", "experiment name")
	control := fs.String("control", "", "control command; its stdout and exit code are returned")
	candidate := fs.String("candidate", "", "candidate command, run on the same arguments and stdin")
	compare := fs.String("compare", "stdout", "stdout, exit, json-set or lines-set")
	histPath := fs.String("history", "", "history file to append the trial rows to")
	logPath := fs.String("log", "", "JSON lines file for one line per mismatch, empty for stderr")
	dir := fs.String("dir", ".", "directory both commands run in")
	commit := fs.String("commit", "", "commit of the code under test, default git HEAD")
	seed := fs.Uint64("seed", 0, "seed of the run order, default random")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *name == "" {
		return errors.New("experiment run needs -name")
	}
	ctx := contextOf()
	who := publish.Local(env.Now())
	who.Commit = *commit
	if who.Commit == "" {
		who.Commit = gitHead(ctx)
	}
	logOut, closeLog, err := mismatchLog(*logPath, errOut)
	if err != nil {
		return err
	}
	defer closeLog()
	pubs := []port.Publisher{publish.Slog{Log: slog.New(slog.NewJSONHandler(logOut, nil))}}
	if *histPath != "" {
		pubs = append(pubs, publish.History{Store: historyfile.Store{Path: *histPath}, Who: who, Now: env.Now})
	}
	eng := service.New(service.Deps{Runner: process.Runner{Now: env.Now}})
	res, err := eng.RunExperiment(ctx, service.ExperimentSpec{
		Name: *name, Control: strings.Fields(*control), Candidate: strings.Fields(*candidate), Compare: *compare,
		Args: fs.Args(), Stdin: readStdin(env.Stdin), Dir: *dir, Stderr: errOut, Seed: *seed, Now: env.Now, Publisher: publish.All(pubs...),
	})
	if err != nil {
		return err
	}
	if _, err := out.Write(res.Control.Stdout); err != nil {
		return err
	}
	if res.Control.Exit != 0 {
		return ExitError{res.Control.Exit}
	}
	return nil
}

func mismatchLog(path string, fallback io.Writer) (io.Writer, func(), error) {
	if path == "" {
		return fallback, func() {}, nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, nil, err
	}
	return f, func() { f.Close() }, nil
}

func readStdin(r io.Reader) []byte {
	if f, ok := r.(*os.File); ok {
		if st, err := f.Stat(); err != nil || st.Mode()&os.ModeCharDevice != 0 {
			return nil
		}
	}
	if r == nil {
		return nil
	}
	raw, _ := io.ReadAll(r)
	return raw
}

func experimentReport(args []string, out, errOut io.Writer) error {
	fs := newFlags("experiment report", errOut)
	histPath := fs.String("history", "", "history file")
	name := fs.String("name", "", "experiment name")
	candidate := fs.String("candidate", "", "keep only this candidate")
	alpha := fs.Float64("alpha", 0.05, "significance level of the timing test, Holm-corrected across candidates")
	seed := fs.Uint64("seed", 1, "seed of the bootstrap")
	format := fs.String("format", "text", "text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *histPath == "" || *name == "" || (*format != "text" && *format != "json") {
		return errors.New("experiment report needs -history, -name and -format text or json")
	}
	rows, err := historyfile.Store{Path: *histPath}.Read()
	if err != nil {
		return err
	}
	rep, err := experiment.Build(rows, *name, *candidate, verdict.Options{Alpha: *alpha, Seed: *seed})
	if err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(rep)
	}
	printExperiment(out, rep)
	return nil
}

func printExperiment(out io.Writer, rep experiment.Report) {
	fmt.Fprintf(out, "experiment %s: %d control runs\n", rep.Name, rep.Controls)
	for _, c := range rep.Candidates {
		m := c.Mismatch
		fmt.Fprintf(out, "\n%s\n  runs %d: matched %d, mismatched %d, ignored %d; mismatch rate %.2f%%, 95%% Wilson [%.2f%%, %.2f%%]\n  %s\n  %s\n", c.Name, m.Runs, m.Matched, m.Mismatched, m.Ignored, m.Rate*100, m.Lo*100, m.Hi*100, c.Timing.Describe(), c.Verdict)
	}
}
