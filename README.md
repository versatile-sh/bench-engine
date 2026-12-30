<p align="center">
  <picture>
    <source media="(max-width: 600px) and (prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-phone-dark.svg">
    <source media="(max-width: 600px)" srcset="docs/assets/banner-hero-phone-light.svg">
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/banner-hero-dark.svg">
    <img src="docs/assets/banner-hero-light.svg" alt="bench-engine: Benchmarks you can prove. Measure commands, compare with confidence intervals, gate regressions." width="100%">
  </picture>
</p>

<p align="center">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-informational" alt="License: MIT"></a>
  <img src="https://img.shields.io/badge/go-1.27-informational" alt="Go 1.27">
</p>

<p align="center">
  <b><a href="#quick-start">Quick start</a></b> &nbsp;·&nbsp;
  <a href="#how-it-works">How it works</a> &nbsp;·&nbsp;
  <a href="docs/methodology.md">Methodology</a> &nbsp;·&nbsp;
  <a href="docs/integration.md">Integration</a> &nbsp;·&nbsp;
  <a href="docs/experiments.md">Experiments</a>
</p>

bench-engine is a Go library and one command, `bench`. It runs any command of your project, reads wall time, CPU time and peak memory from the kernel, compares two versions with confidence intervals, keeps an append-only history and fails a build only when a regression is proven. It is for teams that want "faster" and "slower" to mean something.

<a id="what-it-is"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-what-it-is-dark.svg">
  <img src="docs/assets/section-what-it-is-light.svg" alt="What it is" width="100%">
</picture>

| Command | Does |
|---|---|
| `bench run` | Runs a suite file: warm-up, cold runs, CPU pinning, a memory cap, a timeout; prints every run and appends history rows |
| `bench compare` | Interleaves two commands (ABBA by default) and reports the ratio, its bootstrap interval, the paired Wilcoxon signed-rank (or Mann-Whitney) p-value, effect sizes and a Holm correction |
| `bench gate` | Compares two sessions or commits of a history and exits 1 only on a proven regression |
| `bench history` | Prints the history as a table or JSON |
| `bench experiment` | Runs a control and a candidate side by side on the same input, returns the control's output, records mismatches and timing, and reports the mismatch rate with a Wilson interval |
| `bench detect` | Recall with Wilson intervals and pairwise McNemar from a CSV of (item, tool, detected) |

A change is called an improvement or a regression only when the 95% interval of the ratio excludes the threshold and the corrected p-value is below alpha. Otherwise the answer is "no significant change", with the smallest effect the sample could have detected. It does not profile code and does not run in CI by itself: you call it, locally or in your check.

<a id="how-it-works"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-how-it-works-dark.svg">
  <img src="docs/assets/section-how-it-works-light.svg" alt="How it works" width="100%">
</picture>

<p align="center">
  <picture>
    <source media="(max-width: 600px) and (prefers-color-scheme: dark)" srcset="docs/assets/diagram-system-phone-dark.svg">
    <source media="(max-width: 600px)" srcset="docs/assets/diagram-system-phone-light.svg">
    <source media="(prefers-color-scheme: dark)" srcset="docs/assets/diagram-system-dark.svg">
    <img src="docs/assets/diagram-system-light.svg" alt="How bench-engine works. bench run, bench compare and bench bisect each take one file lock, so two measurements never overlap, and check available memory before every run. The runner starts each command in its own process group and reads wall time, CPU time and peak memory. core/verdict computes the ratio, its bootstrap interval and a Holm-corrected p-value. Rows with the raw samples can be appended to a history file, and bench gate reads it and exits 1 only on a proven regression. bench experiment takes no lock." width="100%">
  </picture>
</p>

1. `bench run`, `bench compare` and `bench bisect` take the file lock `measure.lock` (default under `~/.cache/bench-engine/`) for the whole invocation, and each run needs 10 GB of available memory or fails.
2. The Runner starts each command in its own process group, wrapped by the cgroup cap, CPU list and niceness you chose; a timeout kills the whole group.
3. The Verdict turns the samples into a ratio, its interval and a corrected p-value.
4. A history file keeps the raw samples, the environment and a run id, and `bench gate` reads it.

Details: [ARCHITECTURE.md](ARCHITECTURE.md), [docs/methodology.md](docs/methodology.md).

<a id="quick-start"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-quick-start-dark.svg">
  <img src="docs/assets/section-quick-start-light.svg" alt="Quick start" width="100%">
</picture>

Requires Go 1.27 or later.

```sh
go install github.com/versatile-sh/bench-engine/cmd/bench@latest
bench compare -runs 10 -cpus "" -memory "" -a "sleep 0.05" -b "sleep 0.06"
```

The output ends with one verdict line per metric, for example `wall_s: regression: ratio 1.2x, 95% CI [...], p ..., Holm p ..., shift ..., Cliff's delta ...`.

<a id="usage"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-usage-dark.svg">
  <img src="docs/assets/section-usage-light.svg" alt="Usage" width="100%">
</picture>

```sh
bench run -history bench/history.jsonl -session main bench/suite.json
bench run -history bench/history.jsonl -session pr-1 bench/suite.json
bench gate -history bench/history.jsonl -baseline main -current pr-1 -max-regression 5%
bench gate -history bench/history.jsonl -baseline main -current pr-1 -policy instructions=static:2.1e9 -policy wall=z-score:3,window=30,min-sample=10
bench changes -history bench/history.jsonl -metric wall -target suite-name
bench history -file bench/history.jsonl -export hyperfine-json
bench history -file bench/history.jsonl -session pr-1 -export github-benchmark
bench gate -history bench/history.jsonl -baseline main -current pr-1 -format markdown >> "$GITHUB_STEP_SUMMARY"
bench bisect -good v1.0.0 -bad HEAD -build "go build -o app ." -run "./app"
bench detect results.csv
bench compare -metric instructions -a "./old" -b "./new"
bench doctor -cpus 4-7
bench experiment run -name lint -control "vlint" -candidate "gvlint" -compare lines-set -history bench/experiments.jsonl -- ./...
bench experiment report -history bench/experiments.jsonl -name lint
```

The same experiment from Go, and when to prefer it over `bench compare`: [docs/experiments.md](docs/experiments.md).

Exit status: 0 ok, 1 regression proven, 2 error. How a project adopts it: [docs/integration.md](docs/integration.md).

<a id="configuration"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-configuration-dark.svg">
  <img src="docs/assets/section-configuration-light.svg" alt="Configuration" width="100%">
</picture>

| Flag | Default | What it does |
|---|---|---|
| `-lock` | `~/.cache/bench-engine/measure.lock` | Lock file; empty disables it |
| `-lock-wait` | `30m` | How long to wait for the lock |
| `-min-mem` | `10G` | Minimum available memory before each run; `0` disables |
| `-log` | `~/.cache/bench-engine/bench.log.jsonl` | JSON lines log; empty disables it |
| `-history` | none | History file to append rows to |
| `-metrics-file` | none | Prometheus text file of the rows |
| `-max-regression`, `-alpha` | `5%`, `0.05` | The proof thresholds of `gate` |
| `-policy`, `-suite` | none | Per-metric policies of `gate`: `static`, `percentage`, `z-score`, `ignore`, `window`, `min-sample`; the proof rule stays the default |

`-metric` of `compare` and `run` picks the metrics: `wall`, `cpu`, `rss`, and the hardware counters `instructions`, `cycles`, `branch-misses` read through `perf stat` (see [docs/methodology.md](docs/methodology.md)); there is no silent fallback to time when `perf` or the PMU is missing: `compare` probes once and fails, or with `-counters auto` judges wall and CPU time and says so. `-order abba|abab` and `-test paired|unpaired` pick the order of each round and the test.

A suite file names a directory, an environment, a CPU list or several (`cpu_sets`), a niceness, `memory_max`, `timeout_s`, `counters`, the warm-up and run counts and the commands; a command may set `ok_exit`, `cold_runs` with `reset` paths or a `reset_cmd`. `${VAR}` is expanded from the environment and an unset one is an error.

<a id="development-and-tests"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-development-and-tests-dark.svg">
  <img src="docs/assets/section-development-and-tests-light.svg" alt="Development and tests" width="100%">
</picture>

```sh
mise install && lefthook install
mise run check
go test -race ./...
```

The statistics have reference values (hand computations and published vectors); the process runner is tested against real children, including a grandchild that must not outlive a timeout. Requirements and code rules: [CONTRIBUTING.md](CONTRIBUTING.md).

<a id="security"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-security-dark.svg">
  <img src="docs/assets/section-security-light.svg" alt="Security" width="100%">
</picture>

`bench` runs the commands of the suite you give it: treat a suite file like a script. It makes no network calls. To report a vulnerability, see [SECURITY.md](SECURITY.md).

<a id="contributing"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-contributing-dark.svg">
  <img src="docs/assets/section-contributing-light.svg" alt="Contributing" width="100%">
</picture>

See [CONTRIBUTING.md](CONTRIBUTING.md). How it is built: [ARCHITECTURE.md](ARCHITECTURE.md). Changes: [CHANGELOG.md](CHANGELOG.md).

<a id="license"></a>

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/section-license-dark.svg">
  <img src="docs/assets/section-license-light.svg" alt="License" width="100%">
</picture>

MIT. The runner and the statistics are extracted from go-versatile, also MIT; see [NOTICE](NOTICE). See [LICENSE](LICENSE).
