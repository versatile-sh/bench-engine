package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"text/tabwriter"

	"github.com/versatile-sh/bench-engine/core/detect"
	"github.com/versatile-sh/bench-engine/core/export"
	"github.com/versatile-sh/bench-engine/core/gate"
	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/schema"
)

func gateCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("gate", errOut)
	file := fs.String("history", "", "history file")
	baseline := fs.String("baseline", "", "session, run id or commit of the reference rows")
	current := fs.String("current", "", "session, run id or commit of the rows under test")
	maxReg := fs.String("max-regression", "5%", "slowdown tolerated before a regression counts")
	alpha := fs.Float64("alpha", 0.05, "significance level, Holm-corrected across every metric tested")
	seed := fs.Uint64("seed", 1, "seed of the bootstrap")
	resamples := fs.Int("resamples", 10000, "bootstrap resamples")
	format := fs.String("format", "text", "text, json or markdown")
	suiteFile := fs.String("suite", "", "suite file whose policies apply")
	var flagPolicies []string
	fs.Func("policy", "metric=spec, repeatable: statistical, static:N, percentage:N%, z-score:N, ignore, with ,window=N and ,min-sample=N", func(v string) error {
		flagPolicies = append(flagPolicies, v)
		return nil
	})
	if err := fs.Parse(args); err != nil {
		return err
	}
	pols, err := loadPolicies(env, *suiteFile, flagPolicies)
	if err != nil {
		return err
	}
	reg, err := parseFraction(*maxReg)
	if err != nil {
		return err
	}
	if *file == "" || *baseline == "" || *current == "" || *resamples < 10000 || !validFormat(*format) {
		return errors.New("gate needs -history, -baseline, -current, -resamples >= 10000 and -format text, json or markdown")
	}
	rows, err := historyfile.Store{Path: *file}.Read()
	if err != nil {
		return err
	}
	o := verdict.Options{MaxRegression: reg, Alpha: *alpha, Resamples: *resamples, Seed: *seed}
	rep, err := gate.Evaluate(rows, *baseline, *current, o, pols)
	if err != nil {
		return err
	}
	switch *format {
	case "json":
		if err := json.NewEncoder(out).Encode(rep); err != nil {
			return err
		}
	case "markdown":
		fmt.Fprint(out, export.Gate(rep))
	default:
		printGate(out, rep, o)
	}
	if rep.Fail {
		return ErrRegression
	}
	return nil
}

func printGate(out io.Writer, rep gate.Report, o verdict.Options) {
	tests := 0
	for _, e := range rep.Entries {
		tests += len(e.Results)
	}
	fmt.Fprintf(out, "baseline %s, current %s\nproof: where no policy applies, regression when B/A > %.3f, the 95%% bootstrap CI excludes it and the Holm-corrected Mann-Whitney p < %g (%d tests corrected together); otherwise no significant change\n", rep.Baseline, rep.Current, o.Threshold(), o.Alpha, tests)
	for _, e := range rep.Entries {
		fmt.Fprintf(out, "\n%s\n", e.Key)
		for _, r := range e.Results {
			fmt.Fprintf(out, "  %s\n", r.Describe())
		}
		for _, c := range e.Checks {
			fmt.Fprintf(out, "  %s: %s: policy %s: %s\n", c.Name, c.Class, c.Policy, c.Detail)
		}
		for _, u := range e.Unjudged {
			fmt.Fprintf(out, "  not judged, one side has no samples: %s\n", u)
		}
	}
	for _, k := range rep.Missing {
		fmt.Fprintf(out, "\nnot compared, no baseline row: %s\n", k)
	}
	if rep.Fail {
		fmt.Fprintln(out, "\ndecision: FAIL, a regression is proven")
		return
	}
	fmt.Fprintln(out, "\ndecision: PASS, no regression is proven")
}

func historyCmd(args []string, out, errOut io.Writer) error {
	fs := newFlags("history", errOut)
	file := fs.String("file", "", "history file")
	format := fs.String("format", "table", "table or json")
	exportAs := fs.String("export", "", "hyperfine-json or github-benchmark instead of the table")
	session := fs.String("session", "", "only the latest rows of this session, run id or commit")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *file == "" || (*format != "table" && *format != "json") || (*exportAs != "" && *exportAs != "hyperfine-json" && *exportAs != "github-benchmark") {
		return errors.New("history needs -file, -format table or json and -export hyperfine-json or github-benchmark")
	}
	rows, err := historyfile.Store{Path: *file}.Read()
	if err != nil {
		return err
	}
	if *session != "" {
		if rows = history.Latest(rows, *session); len(rows) == 0 {
			return fmt.Errorf("no history rows match %q", *session)
		}
	}
	if *exportAs != "" {
		return exportRows(out, rows, *exportAs)
	}
	if *format == "json" {
		enc := json.NewEncoder(out)
		for _, r := range rows {
			if err := enc.Encode(r); err != nil {
				return err
			}
		}
		return nil
	}
	tw := tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
	fmt.Fprintln(tw, "date\tsession\tcommit\ttool\ttarget\tmode\truns\tmedian_s\tci95\tratio")
	for _, r := range rows {
		ratio := ""
		if r.Ratio != 0 {
			ratio = fmt.Sprintf("%.3f vs %s", r.Ratio, r.BaselineTool)
		}
		fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\t%d\t%.4f\t[%.4f, %.4f]\t%s\n", r.Date, r.Session, r.Commit, r.Tool, r.Target, r.Mode, r.Runs, r.MedianS, r.CI95[0], r.CI95[1], ratio)
	}
	return tw.Flush()
}

func exportRows(out io.Writer, rows []schema.Row, as string) error {
	var raw []byte
	var err error
	if as == "hyperfine-json" {
		raw, err = export.Hyperfine(rows, "bench-engine "+Version)
	} else {
		raw, err = export.GithubBenchmark(rows)
	}
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "%s\n", raw)
	return err
}

func validFormat(f string) bool { return f == "text" || f == "json" || f == "markdown" }

func detectCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("detect", errOut)
	format := fs.String("format", "text", "text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	in := env.Stdin
	if fs.NArg() > 0 {
		f, err := os.Open(fs.Arg(0))
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	rep, err := detect.Analyze(in)
	if err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(rep)
	}
	fmt.Fprintf(out, "%-16s %6s %9s %8s %18s\n", "tool", "items", "detected", "recall", "95% Wilson CI")
	for _, t := range rep.Tools {
		fmt.Fprintf(out, "%-16s %6d %9d %7.1f%% %18s\n", t.Tool, t.Items, t.Detected, t.Recall*100, fmt.Sprintf("[%.1f%%, %.1f%%]", t.Lo*100, t.Hi*100))
	}
	for _, p := range rep.Pairs {
		method := "chi-square"
		if p.McNemar.Exact {
			method = "exact"
		}
		fmt.Fprintf(out, "McNemar %s vs %s: only %s %d, only %s %d, p = %.4f (%s)\n", p.A, p.B, p.A, p.OnlyA, p.B, p.OnlyB, p.McNemar.P, method)
	}
	return nil
}
