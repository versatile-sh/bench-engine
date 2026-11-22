# Architecture

bench-engine is a Go library and one command, `bench`. It depends on no other engine and has no network code.

## Layout

| Folder | Role | May import |
|---|---|---|
| `schema/` | Data every layer shares: `Sample`, `Suite`, `Command`, `Row`, `Env` | the standard library |
| `port/` | What the service needs from outside: `Clock`, `Runner`, `Locker`, `Gauge`, `History` | `schema` |
| `core/stats` | Medians, bootstrap, Mann-Whitney, Hodges-Lehmann, Cliff, Holm, Wilson, McNemar, minimum detectable effect. Pure | the standard library |
| `core/suite` | Suite parsing with `${VAR}` expansion, the cgroup/taskset/nice wrap | `schema` |
| `core/sample` | The metrics (wall, CPU, peak RSS) and the summary of samples | `schema` |
| `core/verdict` | Ratio, interval, p-value, effect sizes, Holm correction and the proof rule | `core/stats` |
| `core/history` | Row validation, JSON lines encoding, selection by session or commit | `schema` |
| `core/gate` | Baseline against current over a history | `core/*` |
| `core/detect` | Recall and McNemar from a CSV | `core/stats` |
| `core/metrics` | Prometheus text rendering of rows | `schema` |
| `service/` | Suites, A/B comparison and row building, under the lock and the memory check | `core`, `port`, `schema` |
| `process/` `flock/` `meminfo/` `hostinfo/` `historyfile/` | The adapters: os/exec with rusage, flock(2), `/proc/meminfo`, `/proc` and `/sys`, the history file | `port`, `core`, `schema` |
| `app/` | The command line, the composition root, logs, the exit-code contract | everything |
| `cmd/bench/` | `main` | `app` |

The `layout` rule of go-lint forbids a folder called `adapters`, so each adapter is named for what it does.

## One measurement

```text
app: parse flags, open the log, take the lock (flock)
service: for each run: check available memory -> wrap argv (systemd-run, taskset, nice) -> Runner.Run
process: own process group, rusage after wait4, group kill on timeout
service: samples -> history rows (raw series, medians, bootstrap CI, environment)
core/verdict: ratio + CI + Mann-Whitney + effect sizes -> Holm across tests -> improvement | regression | no significant change
app: print, append to the history, write the metrics file, exit 0, 1 or 2
```

## Decisions

- The history row keeps the raw samples, because the gate needs a Mann-Whitney test and a bootstrap, which a median and an interval cannot give.
- The lock is held for the whole invocation, not per run, so two invocations never interleave their runs.
- The memory check fails the run instead of waiting: a machine short of memory gives numbers nobody should trust.
- There is no dependency on plugkit, another engine or an event bus; see [docs/integration.md](docs/integration.md).
