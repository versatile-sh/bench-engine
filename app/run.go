package app

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/suite"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/service"
)

func runCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("run", errOut)
	var mf measureFlags
	mf.bind(fs, env)
	outDir := fs.String("out", "", "directory for the last output of every command")
	metricList := fs.String("metric", "", "hardware counters to record besides the time metrics: instructions, cycles, branch-misses")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() != 1 {
		return errors.New(usage)
	}
	raw, err := os.ReadFile(fs.Arg(0))
	if err != nil {
		return err
	}
	s, err := suite.Parse(raw, filepath.Dir(fs.Arg(0)), env.Lookup)
	if err != nil {
		return fmt.Errorf("%s: %w", fs.Arg(0), err)
	}
	selected, err := sample.Select(*metricList)
	if err != nil {
		return err
	}
	if names := sample.CounterNames(selected); len(names) > 0 {
		s.Counters = names
	}
	ctx := contextOf()
	inv, err := mf.start(ctx, env, "run", s.Name, "bench run")
	if err != nil {
		return err
	}
	defer inv.finish(ctx)
	fmt.Fprintf(out, "run_id\t%s\nsuite\tcommand\ttier\tcpus\trun\twall_s\tuser_s\tsys_s\tmaxrss_kib\texit\n", inv.meta.RunID)
	results, runErr := inv.engine.RunSuite(ctx, s, service.RunOptions{OutDir: *outDir, OnStep: func(st service.Step) {
		sm := st.Sample
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\t%s\t%.3f\t%.2f\t%.2f\t%d\t%d\n", st.Suite, st.Command.Name, st.Command.Tier, st.CPUs, st.Label, sm.Wall.Seconds(), sm.User.Seconds(), sm.Sys.Seconds(), sm.MaxRSSKiB, sm.Exit)
		if st.Dropped {
			fmt.Fprintf(errOut, "%s cpus=%s run=%s: exit %d is not in the accepted set, run dropped\n", st.Command.Name, st.CPUs, st.Label, sm.Exit)
		}
	}})
	for _, r := range results {
		sum := sample.Summarize(r.Warm)
		fmt.Fprintf(errOut, "%-22s cpus=%-5s median=%.3fs min=%.3fs cpu=%.2fs rss=%dMiB runs=%d cold_n=%d failed=%d\n", r.Command.Name, r.CPUs, sum.WallMedian.Seconds(), sum.WallMin.Seconds(), sum.CPUMedian.Seconds(), sum.RSSMedian>>10, sum.Runs, r.ColdN, r.Failed)
		if len(r.Cold) > 0 {
			cs := sample.Summarize(r.Cold)
			fmt.Fprintf(errOut, "%-22s cpus=%-5s cold median=%.3fs min=%.3fs cpu=%.2fs rss=%dMiB n=%d\n", r.Command.Name, r.CPUs, cs.WallMedian.Seconds(), cs.WallMin.Seconds(), cs.CPUMedian.Seconds(), cs.RSSMedian>>10, cs.Runs)
		}
	}
	if mf.history != "" && len(results) > 0 {
		rows := service.SuiteRows(inv.meta, results)
		if err := (historyfile.Store{Path: mf.history}).Append(rows...); err != nil {
			return errors.Join(runErr, err)
		}
		inv.engine.Log.InfoContext(ctx, "history appended", "file", mf.history, "rows", len(rows))
		fmt.Fprintf(errOut, "appended %d rows to %s (session %s)\n", len(rows), mf.history, inv.meta.Session)
	}
	if len(results) > 0 {
		if err := mf.exportMetrics(service.SuiteRows(inv.meta, results)); err != nil {
			return errors.Join(runErr, err)
		}
	}
	return runErr
}
