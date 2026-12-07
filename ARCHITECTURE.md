# Architecture

bench-engine is a Go library and one command, `bench`. It depends on no other engine and has no network code.

## Layout

| Folder | Role | May import |
|---|---|---|
| `schema/` | Data every layer shares: `Sample`, `Suite`, `Command`, `Row`, `Env`, `Trial` | the standard library |
| `port/` | What the service needs from outside: `Clock`, `Runner`, `Locker`, `Gauge`, `History`, `Publisher`, `Counter`, `Repo` | `schema` |
| `core/stats` | Medians, bootstrap, Mann-Whitney, Wilcoxon signed-rank, Hodges-Lehmann, Cliff, Holm, Wilson, McNemar, minimum detectable effect. Pure | the standard library |
| `core/suite` | Suite parsing with `${VAR}` expansion, the cgroup/taskset/nice wrap | `schema` |
| `core/sample` | The metrics (wall, CPU, peak RSS) and the summary of samples | `schema` |
| `core/verdict` | Ratio, interval, p-value, effect sizes, Holm correction and the proof rule | `core/stats` |
| `core/calibrate` | Detection rate and false positives of the verdict on synthetic series with a known effect and a noise model. Pure | `core/verdict` |
| `core/history` | Row validation, JSON lines encoding, selection by session or commit | `schema` |
| `core/gate` | Baseline against current over a history | `core/*` |
| `core/counters` | Mapping of the hardware-counter metrics to perf events and the parser of `perf stat -x,` | the standard library |
| `core/policy` | Threshold policies (static, percentage, z-score, window, min-sample, ignore) | `core/stats`, `core/verdict` |
| `core/changepoint` | E-Divisive means with a seeded permutation test | `core/stats` |
| `core/bisect` | Binary search over a monotonic range | the standard library |
| `core/doctor` | Judgement of the machine settings | `core/suite` |
| `core/export` | hyperfine JSON, github-action-benchmark JSON and Markdown tables | `core/*` |
| `core/experiment` | Mismatch rate and timing evidence from history rows, the stdout comparison modes. Pure | `core/*`, `schema` |
| `core/detect` | Recall and McNemar from a CSV | `core/stats` |
| `core/metrics` | Prometheus text rendering of rows | `schema` |
| `experiment/` | The public library: a control and candidates side by side, random order, panics contained, trials published | `port`, `schema` |
| `publish/` | The `Publisher` adapters: history rows, a `slog` line per mismatch, fan-out | `port`, `core`, `schema`, `hostinfo` |
| `service/` | Suites, A/B comparison, command-line experiments and row building, under the lock and the memory check | `core`, `experiment`, `port`, `schema` |
| `process/` `flock/` `meminfo/` `hostinfo/` `historyfile/` `perfstat/` `gitrepo/` | The adapters: os/exec with rusage, flock(2), `/proc/meminfo`, `/proc` and `/sys`, the history file, perf stat, the git command line | `port`, `core`, `schema` |
| `app/` | The command line, the composition root, logs, the exit-code contract | everything |
| `cmd/bench/` | `main` | `app` |

The `layout` rule of go-lint forbids a folder called `adapters`, so each adapter is named for what it does.

## One measurement

```text
app: parse flags, open the log, take the lock (flock)
service: for each run: check available memory -> wrap argv (systemd-run, taskset, nice) -> Runner.Run
process: own process group, rusage after wait4, group kill on timeout
service: samples -> history rows (raw series, medians, bootstrap CI, environment)
core/verdict: ratio + CI + Mann-Whitney (or paired Wilcoxon signed-rank) + effect sizes -> Holm across tests -> improvement | regression | no significant change
app: print, append to the history, write the metrics file, exit 0, 1 or 2
```

## One experiment

```text
experiment: shuffle control and candidates, run each (candidate panics recovered), time each
experiment: compare -> matched | ignored | mismatched, build the Trial
publish: history rows (one per branch) and a slog line per mismatch; failures go to OnError
caller: receives the control's value and error, nothing else
core/experiment: rows -> mismatch rate (Wilson) + timing (bootstrap, Mann-Whitney) -> verdict
```

## Decisions

- The history row keeps the raw samples, because the gate needs a Mann-Whitney test and a bootstrap, which a median and an interval cannot give.
- The lock is held for the whole invocation, not per run, so two invocations never interleave their runs.
- The memory check fails the run instead of waiting: a machine short of memory gives numbers nobody should trust.
- Counters, policies, change points, exports and the bisect search take series, rows or a judge function, not a process, so they work on samples from any source.
- perf stat is the innermost wrapper and writes to a private file, so the counts exclude `systemd-run`, `taskset` and `nice`; a counter that cannot be read is an error, never a fallback to time.
- Bisect measures in a temporary worktree and uses the history as its cache.
- An experiment takes no lock and no memory check: it runs inside ordinary work (a pre-commit hook, a request) and its timings are a by-product, not a measurement.
- There is no dependency on plugkit, another engine or an event bus; see [docs/integration.md](docs/integration.md).
