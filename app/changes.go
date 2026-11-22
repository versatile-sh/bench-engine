package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/versatile-sh/bench-engine/core/changepoint"
	"github.com/versatile-sh/bench-engine/core/history"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/historyfile"
	"github.com/versatile-sh/bench-engine/schema"
)

type seriesChanges struct {
	Key     string      `json:"key"`
	Points  int         `json:"points"`
	Changes []changeRow `json:"changes"`
}

type changeRow struct {
	changepoint.Change
	Date         string `json:"date"`
	Session      string `json:"session"`
	Commit       string `json:"commit"`
	BeforeCommit string `json:"before_commit"`
}

func changesCmd(args []string, out, errOut io.Writer) error {
	fs := newFlags("changes", errOut)
	file := fs.String("history", "", "history file")
	metricName := fs.String("metric", "wall", "metric of the series: wall, cpu, rss, instructions, cycles, branch-misses")
	target := fs.String("target", "", "target of the rows to read")
	minSize := fs.Int("min-size", 5, "shortest segment between two change points")
	perms := fs.Int("permutations", 499, "permutations of the significance test")
	alpha := fs.Float64("alpha", 0.01, "significance level of a change point")
	seed := fs.Uint64("seed", 1, "seed of the permutations")
	format := fs.String("format", "text", "text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	ms, err := sample.Select(*metricName)
	if err != nil || len(ms) != 1 || *file == "" || *target == "" || (*format != "text" && *format != "json") {
		return errors.New("changes needs -history, -target, one -metric and -format text or json")
	}
	rows, err := historyfile.Store{Path: *file}.Read()
	if err != nil {
		return err
	}
	groups := groupByKey(rows, *target, ms[0])
	if len(groups) == 0 {
		return fmt.Errorf("no history rows of target %q carry %s", *target, ms[0].Name)
	}
	o := changepoint.Options{MinSize: *minSize, Permutations: *perms, Alpha: *alpha, Seed: *seed}
	var rep []seriesChanges
	for _, g := range groups {
		sc, err := detectSeries(g, ms[0], o)
		if err != nil {
			return fmt.Errorf("%s: %w", g[0].key, err)
		}
		rep = append(rep, sc)
	}
	if *format == "json" {
		return json.NewEncoder(out).Encode(rep)
	}
	printChanges(out, *target, ms[0], o, rep)
	return nil
}

type point struct {
	key   string
	row   schema.Row
	value float64
}

func groupByKey(rows []schema.Row, target string, m sample.Metric) [][]point {
	var order []string
	by := map[string][]point{}
	for _, r := range rows {
		if r.Target != target || len(m.Row(r)) == 0 {
			continue
		}
		k := history.Key(r)
		if _, ok := by[k]; !ok {
			order = append(order, k)
		}
		by[k] = append(by[k], point{k, r, stats.Median(m.Row(r))})
	}
	out := make([][]point, len(order))
	for i, k := range order {
		out[i] = by[k]
	}
	return out
}

func detectSeries(g []point, m sample.Metric, o changepoint.Options) (seriesChanges, error) {
	xs := make([]float64, len(g))
	for i, p := range g {
		xs[i] = p.value
	}
	pts, err := changepoint.Detect(xs, o)
	if err != nil {
		return seriesChanges{}, err
	}
	sc := seriesChanges{Key: g[0].key, Points: len(g), Changes: []changeRow{}}
	for _, c := range changepoint.Describe(xs, pts) {
		r := g[c.Index].row
		sc.Changes = append(sc.Changes, changeRow{Change: c, Date: r.Date, Session: r.Session, Commit: r.Commit, BeforeCommit: g[c.Index-1].row.Commit})
	}
	return sc, nil
}

func printChanges(out io.Writer, target string, m sample.Metric, o changepoint.Options, rep []seriesChanges) {
	fmt.Fprintf(out, "target %s, metric %s: E-Divisive means, permutation test with %d permutations, alpha %g, segments of at least %d, seed %d\n", target, m.Name, o.Permutations, o.Alpha, o.MinSize, o.Seed)
	for _, sc := range rep {
		fmt.Fprintf(out, "\n%s (%d points)\n", sc.Key, sc.Points)
		if len(sc.Changes) == 0 {
			fmt.Fprintln(out, "  no change point")
		}
		for _, c := range sc.Changes {
			word := "slower"
			if c.Ratio < 1 {
				word = "faster"
			}
			fmt.Fprintf(out, "  change at point %d: %s, session %s, commit %s (after %s): median %.6g to %.6g, %+.1f%% %s, p %.3f\n", c.Index, c.Date, c.Session, c.Commit, c.BeforeCommit, c.Change.Before, c.After, (c.Ratio-1)*100, word, c.P)
		}
	}
}
