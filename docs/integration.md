# Integration

bench-engine is standalone. It depends on no other engine, no plugkit and no event bus. It runs a project's suite (any commands: tests, builds, linters, of any engine or app), measures wall time, CPU, peak memory and exit, compares with the statistics of [methodology.md](methodology.md), keeps a history and gates regressions. Other tools reach it through three surfaces: the Go library, the CLI with a JSON report and an exit-code contract, and the files it writes.

## Adopting it in a project

1. A suites folder, for example `bench/suite.json`:

```json
{
  "name": "myapp",
  "dir": "..",
  "cpus": "0-3",
  "memory_max": "8G",
  "nice": 19,
  "warmup": 1,
  "runs": 10,
  "commands": [
    {"name": "unit-tests", "argv": ["go", "test", "-count=1", "./..."]},
    {"name": "build", "argv": ["go", "build", "./..."], "cold_runs": 3, "reset_cmd": ["go", "clean", "-cache"]}
  ]
}
```

2. Record a baseline on the main branch and a measurement on the branch, into one history file kept in the repository (`bench/history.jsonl`, append-only):

```sh
bench run -history bench/history.jsonl -session main-2026-11-22 bench/suite.json
bench run -history bench/history.jsonl -session pr-123 bench/suite.json
```

3. Gate in the check:

```toml
[tasks.bench-gate]
run = "bench gate -history bench/history.jsonl -baseline main-2026-11-22 -current pr-123 -max-regression 5%"
```

Add it to the `check` task (`{ task = "bench-gate" }`) or to the pre-push hook. `-baseline` and `-current` take a session id, a run id or a commit (a prefix of at least seven characters).

## The exit-code contract

| Status | Meaning |
|---|---|
| 0 | Success: for `gate`, no regression is proven (this includes "no significant change") |
| 1 | `gate` only: a regression is proven |
| 2 | Any error: bad flags, unreadable file, low memory, a command with no valid sample |

## The JSON report

`bench gate -format json` and `bench compare -format json` print one JSON document; `bench history -format json` and `bench detect -format json` print history rows and the detection report. Numbers that cannot be computed are `null`. A gate report:

```json
{"baseline":"main","current":"pr-1","fail":true,"missing":[],
 "entries":[{"key":"unit-tests|myapp|warm|0-3","results":[
  {"name":"wall_s","n_a":10,"n_b":10,"median_a":1.05,"median_b":1.35,"ratio":1.28,
   "ci95_lo":1.21,"ci95_hi":1.36,"p":0.0001,"p_holm":0.0006,
   "hodges_lehmann_shift":0.3,"cliffs_delta":1,"min_detectable_effect":0.04,
   "verdict":"regression"}]}]}
```

`verdict` is one of `improvement`, `regression`, `no significant change`.

## The files bench writes

| File | Content |
|---|---|
| History (`-history`) | One JSON line per tool, target and mode: run id, session, commit, raw samples, medians, bootstrap interval, environment |
| Log (`-log`, default `~/.cache/bench-engine/bench.log.jsonl`) | slog JSON lines; every line carries the run id |
| Metrics (`-metrics-file`) | Prometheus text format for the node exporter textfile collector |
| Raw runs (`compare -out`) | A TSV of every run in order |

## The Go library

The packages under `core/` are pure and importable (`core/stats`, `core/verdict`, `core/gate`, `core/history`, `core/detect`), and `service` runs suites against the ports of `port/`. A program supplies `port.Runner`, `port.Locker` and `port.Gauge` (or uses `process`, `flock` and `meminfo`) and calls `service.New(...).RunSuite` or `Compare`. The module is `github.com/versatile-sh/bench-engine`; before 1.0.0 the library surface may change in a minor version.

## Possible later additions (not built)

- A read-only HTTP/JSON endpoint over a history file, in the way adaptable-app reads the agents-engine adapter as plain JSON.
- Per-phase timing when a suite defines phases, so a regression names the phase.
- Go profile capture (`-cpuprofile`, `-memprofile` passthrough) with a pprof top-N diff between baseline and current.
- `bench bisect -good <commit> -bad <commit> -- <build+run cmd>`, walking commits with the same proof rule to find the first significant regression.
- An OTLP metrics and trace export behind a flag, only if it adds no heavy dependency; the Prometheus file is the local export today.

## Other Versatile engines

metering-engine, workflow-engine and test-engine could read this JSON output later (a scheduled run of `bench run`, a verdict stored beside an experiment), without any code in either side now: the exit-code contract and the JSON report are the whole interface, and bench-engine keeps no knowledge of them.
