package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strings"

	"github.com/versatile-sh/bench-engine/core/doctor"
	"github.com/versatile-sh/bench-engine/core/sample"
	"github.com/versatile-sh/bench-engine/core/stats"
	"github.com/versatile-sh/bench-engine/hostinfo"
	"github.com/versatile-sh/bench-engine/schema"
)

func doctorCmd(env Env, args []string, out, errOut io.Writer) error {
	fs := newFlags("doctor", errOut)
	var mf measureFlags
	mf.bind(fs, env)
	cpus := fs.String("cpus", "0-3", "taskset CPU list the measurements would use, empty for none")
	cmd := fs.String("cmd", "seq 1 300000", "command of the pilot run")
	runs := fs.Int("runs", 10, "runs of the pilot")
	cvWarn := fs.String("cv-warn", "5%", "coefficient of variation of the pilot above which a warning is raised")
	noPilot := fs.Bool("no-pilot", false, "skip the pilot run")
	format := fs.String("format", "text", "text or json")
	if err := fs.Parse(args); err != nil {
		return err
	}
	cv, err := parseFraction(*cvWarn)
	if err != nil {
		return err
	}
	minKiB, err := parseKiB(mf.minMem)
	if err != nil || *runs < 2 || (*format != "text" && *format != "json") {
		return errors.New("doctor needs a valid -min-mem, -runs >= 2 and -format text or json")
	}
	facts := hostinfo.Reader{}.Facts(*cpus)
	facts.PerfPath, _ = exec.LookPath("perf")
	if !*noPilot {
		pilotRun(env, mf, strings.Fields(*cmd), *cpus, *runs, &facts)
	}
	findings := doctor.Evaluate(facts, doctor.Options{MinMemKiB: minKiB, CVWarn: cv})
	if *format == "json" {
		return json.NewEncoder(out).Encode(struct {
			Facts    doctor.Facts     `json:"facts"`
			Findings []doctor.Finding `json:"findings"`
			Warnings int              `json:"warnings"`
		}{facts, findings, countWarnings(findings)})
	}
	for _, f := range findings {
		fmt.Fprintf(out, "[%s] %s: %s\n", f.Status, f.Name, f.Value)
		if f.Advice != "" {
			fmt.Fprintf(out, "       %s\n", f.Advice)
		}
	}
	fmt.Fprintf(out, "%d warnings; doctor always exits 0\n", countWarnings(findings))
	return nil
}

func countWarnings(fs []doctor.Finding) int {
	n := 0
	for _, f := range fs {
		if f.Status == "warn" {
			n++
		}
	}
	return n
}

func pilotRun(env Env, mf measureFlags, argv []string, cpus string, runs int, facts *doctor.Facts) {
	if len(argv) == 0 {
		facts.PilotError = "empty pilot command"
		return
	}
	ctx := contextOf()
	inv, err := mf.start(ctx, env, "doctor", "doctor", "bench compare")
	if err != nil {
		facts.PilotError = err.Error()
		return
	}
	defer inv.finish(ctx)
	s := schema.Suite{Name: "doctor", Dir: ".", CPUs: cpus, Nice: 19}
	var walls []schema.Sample
	for range runs {
		sm, _, err := inv.engine.Once(ctx, s, argv, cpus, nil)
		if err != nil {
			facts.PilotError = err.Error()
			return
		}
		walls = append(walls, sm)
	}
	facts.PilotRuns = runs
	facts.CV = stats.CV(sample.Values(walls, sample.Metrics[0]))
}
