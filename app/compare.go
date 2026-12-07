package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"strings"

	"github.com/versatile-sh/bench-engine/core/counters"
	"github.com/versatile-sh/bench-engine/core/export"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/verdict"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/schema"
	"github.com/versatile-sh/bench-engine/service"
)

func contextOf() context.Context { return context.Background() }

func compareCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("compare", errOut)
	var mf measureFlags
	mf.bind(fs, env)
	runs := fs.Int("runs", 10, "measured runs of each command")
	warmup := fs.Int("warmup", 1, "discarded warm-up runs of each command")
	cpus := fs.String("cpus", "0-3", "taskset CPU list, empty for none")
	memory := fs.String("memory", "8G", "MemoryMax of the scope each run executes in, empty for none")
	resamples := fs.Int("resamples", 10000, "bootstrap resamples")
	maxReg := fs.String("max-regression", "0", "slowdown of B tolerated before it counts as a regression, such as 5%")
	alpha := fs.Float64("alpha", 0.05, "significance level, Holm-corrected across the metrics")
	okExit := fs.String("ok-exit", "0,1", "comma-separated exit codes that count as a valid run")
	cmdA := fs.String("a", "", "command A, the reference")
	cmdB := fs.String("b", "", "command B, the candidate")
	dir := fs.String("dir", ".", "directory both commands run in")
	tsv := fs.String("out", "", "file for the raw runs as TSV")
	format := fs.String("format", "text", "text, json or markdown")
	metricList := fs.String("metric", "", "comma-separated metrics to test: wall, cpu, rss, instructions, cycles, branch-misses; default wall,cpu,rss")
	order := fs.String("order", service.OrderABBA, "order of the two runs of each round: abba alternates AB and BA so drift cancels, abab runs A first")
	test := fs.String("test", "paired", "paired: Wilcoxon signed-rank on the rounds where both runs were valid; unpaired: Mann-Whitney on all valid runs")
	counterMode := fs.String("counters", "require", "when the machine cannot count instructions: require fails, auto drops the counter metrics, says so and judges wall and CPU time")
	if err := fs.Parse(args); err != nil {
		return err
	}
	argvA, argvB := strings.Fields(*cmdA), strings.Fields(*cmdB)
	reg, err := parseFraction(*maxReg)
	if err != nil {
		return err
	}
	if len(argvA) == 0 || len(argvB) == 0 || *runs < 1 || *resamples < 10000 || !validFormat(*format) {
		return errors.New("compare needs -a and -b commands, -runs >= 1, -resamples >= 10000 and -format text, json or markdown")
	}
	if (*test != "paired" && *test != "unpaired") || (*counterMode != "require" && *counterMode != "auto") || (*order != service.OrderABBA && *order != service.OrderABAB) {
		return errors.New("compare needs -test paired or unpaired, -counters require or auto and -order abba or abab")
	}
	ok, err := parseExits(*okExit)
	if err != nil {
		return err
	}
	selected, err := sample.Select(*metricList)
	if err != nil {
		return err
	}
	ctx := contextOf()
	inv, err := mf.start(ctx, env, "compare", "compare", "bench compare")
	if err != nil {
		return err
	}
	defer inv.finish(ctx)
	selected, unavailable, err := probeCounters(ctx, inv.engine, selected, *counterMode)
	if err != nil {
		return err
	}
	s := schema.Suite{Name: "compare", Dir: *dir, CPUs: *cpus, Memory: *memory, Nice: 19, Counters: sample.CounterNames(selected)}
	cmds := [2]schema.Command{{Name: "A", Argv: argvA, OkExit: ok}, {Name: "B", Argv: argvB, OkExit: ok}}
	cmp, err := inv.engine.Compare(ctx, s, cmds, service.CompareOptions{Runs: *runs, Warmup: *warmup, CPUs: *cpus, Order: *order})
	if *tsv != "" {
		if werr := os.WriteFile(*tsv, []byte(rawTSV(cmp)), 0o600); werr != nil {
			return werr
		}
	}
	if err != nil {
		return err
	}
	o := verdict.Options{MaxRegression: reg, Alpha: *alpha, Resamples: *resamples, Seed: mf.seed}
	results := evaluate(cmp, selected, o, *test == "paired")
	inv.engine.Log.InfoContext(ctx, "verdict", "results", results)
	if mf.history != "" {
		inv.meta.Note = fmt.Sprintf("A: %s | B: %s", *cmdA, *cmdB)
		if err := (historyfile.Store{Path: mf.history}).Append(service.CompareRows(inv.meta, [2]string{"A", "B"}, *cpus, cmp)...); err != nil {
			return err
		}
	}
	rows := service.CompareRows(inv.meta, [2]string{"A", "B"}, *cpus, cmp)
	if err := mf.exportMetrics(rows); err != nil {
		return err
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(struct {
			RunID       string           `json:"run_id"`
			A           string           `json:"a"`
			B           string           `json:"b"`
			Runs        [2]int           `json:"runs"`
			Order       string           `json:"order"`
			Test        string           `json:"test"`
			Unavailable string           `json:"counters_unavailable,omitempty"`
			Results     []verdict.Result `json:"results"`
		}{inv.meta.RunID, *cmdA, *cmdB, [2]int{len(cmp.Valid[0]), len(cmp.Valid[1])}, *order, *test, unavailable, results})
	}
	if *format == "markdown" {
		if unavailable != "" {
			fmt.Fprintf(out, "%s\n\n", degradedNote(unavailable))
		}
		fmt.Fprintf(out, "**bench compare**: A `%s`, B `%s`, runs A=%d B=%d, proof: the 95%% CI of B/A must exclude %.3f and the Holm p must be below %g\n\n%s", *cmdA, *cmdB, len(cmp.Valid[0]), len(cmp.Valid[1]), o.Threshold(), o.Alpha, export.Results(results))
		return nil
	}
	if unavailable != "" {
		fmt.Fprintln(out, degradedNote(unavailable))
	}
	printCompare(out, *cmdA, *cmdB, cmp, results, o, compareSetup{cpus: *cpus, warmup: *warmup, order: *order, paired: *test == "paired"})
	return nil
}

func probeCounters(ctx context.Context, e service.Engine, selected []sample.Metric, mode string) ([]sample.Metric, string, error) {
	names := sample.CounterNames(selected)
	if len(names) == 0 {
		return selected, "", nil
	}
	err := e.ProbeCounters(ctx, names)
	if err == nil {
		return selected, "", nil
	}
	if mode != "auto" || !errors.Is(err, counters.ErrUnavailable) {
		return nil, "", fmt.Errorf("%w; run bench doctor, or pass -counters auto to judge wall and CPU time instead", err)
	}
	kept := slices.DeleteFunc(slices.Clone(selected), func(m sample.Metric) bool { return m.Counter })
	for _, m := range sample.Metrics[:2] {
		if !slices.ContainsFunc(kept, func(k sample.Metric) bool { return k.Name == m.Name }) {
			kept = append(kept, m)
		}
	}
	e.Log.WarnContext(ctx, "counters unavailable", "metrics", names, "error", err.Error())
	return kept, fmt.Sprintf("%s: %v", strings.Join(names, ", "), err), nil
}

func degradedNote(reason string) string {
	return "instruction counts unavailable, none were measured or estimated (" + reason + "); the verdict rests on wall and CPU time"
}

func evaluate(cmp service.Comparison, selected []sample.Metric, o verdict.Options, paired bool) []verdict.Result {
	var rs []verdict.Result
	pairs := cmp.Paired()
	for _, m := range selected {
		if paired {
			rs = append(rs, verdict.EvaluatePaired(m.Name, sample.Values(pairs[0], m), sample.Values(pairs[1], m), o))
			continue
		}
		rs = append(rs, verdict.Evaluate(m.Name, sample.Values(cmp.Valid[0], m), sample.Values(cmp.Valid[1], m), o))
	}
	verdict.Decide(rs, o)
	return rs
}

type compareSetup struct {
	cpus   string
	warmup int
	order  string
	paired bool
}

func printCompare(out io.Writer, a, b string, cmp service.Comparison, rs []verdict.Result, o verdict.Options, cs compareSetup) {
	fmt.Fprintf(out, "A (reference): %s\nB (candidate): %s\nruns: A=%d B=%d, interleaved %s, warm-up %d, cpus %q, seed %d, resamples %d\n", a, b, len(cmp.Valid[0]), len(cmp.Valid[1]), strings.ToUpper(cs.order), cs.warmup, cs.cpus, o.Seed, o.Resamples)
	test := "Mann-Whitney p of all valid runs"
	if cs.paired {
		test = fmt.Sprintf("Wilcoxon signed-rank p of the %d rounds where both runs were valid", len(cmp.Paired()[0]))
	}
	fmt.Fprintf(out, "proof: a change counts only when the 95%% bootstrap CI of B/A excludes %.3f and the Holm-corrected %s < %g; otherwise the answer is no significant change\n\n", o.Threshold(), test, o.Alpha)
	fmt.Fprintf(out, "%-11s %12s %12s %9s %22s %9s %9s\n", "metric", "A median", "B median", "B/A", "95% CI", "p", "Holm p")
	for _, r := range rs {
		fmt.Fprintf(out, "%-11s %12.4g %12.4g %9.3f %22s %9s %9s\n", r.Name, r.MedianA, r.MedianB, r.Ratio, fmt.Sprintf("[%.3f, %.3f]", r.Lo, r.Hi), pText(r.P), pText(r.PAdj))
	}
	fmt.Fprintf(out, "\nHolm-Bonferroni correction across %d metrics. Regression means B is worse than A.\n", len(rs))
	for _, r := range rs {
		fmt.Fprintln(out, r.Describe())
	}
}

func pText(p float64) string {
	if p < 0.001 {
		return "< 0.001"
	}
	return fmt.Sprintf("%.3f", p)
}

func rawTSV(cmp service.Comparison) string {
	var sb strings.Builder
	sb.WriteString("run\ttool\twall_s\tuser_s\tsys_s\tcpu_s\tmaxrss_kib\texit\n")
	for _, r := range cmp.Runs {
		sm := r.Sample
		fmt.Fprintf(&sb, "%d\t%s\t%.3f\t%.2f\t%.2f\t%.3f\t%d\t%d\n", r.Index, r.Tool, sm.Wall.Seconds(), sm.User.Seconds(), sm.Sys.Seconds(), (sm.User + sm.Sys).Seconds(), sm.MaxRSSKiB, sm.Exit)
	}
	return sb.String()
}

func parseExits(list string) ([]int, error) {
	var out []int
	for _, f := range strings.Split(list, ",") {
		n, err := strconv.Atoi(strings.TrimSpace(f))
		if err != nil {
			return nil, fmt.Errorf("-ok-exit %q: %w", list, err)
		}
		out = append(out, n)
	}
	return out, nil
}
