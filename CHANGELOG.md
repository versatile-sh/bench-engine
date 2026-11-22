# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

## [0.2.0] - 2026-11-22

### Added

- `experiment`, a Scientist-style library: a control and candidates run side by side in a random order, the control's result is always returned, candidate panics are contained, and every trial is published through a `Publisher` (history rows and a `slog` line per mismatch).
- `bench experiment run`: the same for two commands, with `stdout`, `exit`, `json-set` and `lines-set` comparisons; it returns the control's stdout and exit code.
- `bench experiment report`: mismatch rate with a Wilson interval and the timing of each candidate against the control, with a verdict.
- Instruction-count mode: `-metric instructions`, `cycles`, `branch-misses` on `bench compare` and `bench run`, read with `perf stat`, run through the same statistics and proof rule as time; a missing perf or PMU is an error, never a fallback. History rows keep the counter series.
- `bench doctor`: governor, turbo/boost, SMT, ASLR, CPU 0, `perf_event_paranoid`, perf, load, memory and the coefficient of variation of a pilot run, as warnings in text or JSON; it always exits 0.
- Tukey outliers are flagged, kept and reported next to every result, in text and JSON.
- A verdict needs at least 9 samples per side; below that the result is `insufficient samples`, never a regression or an improvement, and `gate` does not fail on it.
- Threshold policies per metric on `bench gate` (`-policy`, or `policies` in a suite): `static`, `percentage`, `z-score`, `ignore`, with `window` and `min-sample`; the proof rule is the default `statistical` policy.
- `bench changes`: change-point detection over a history series with E-Divisive means and a seeded permutation test, printing each change point with its commit, session and magnitude.
- `bench history -export hyperfine-json` (hyperfine 2.0 schema, checked against a real export) and `-export github-benchmark` (customSmallerIsBetter); `-format markdown` on `compare` and `gate` for GitHub step summaries.
- `bench bisect`: walks the commits between a good and a bad ref in a temporary git worktree, builds and measures each commit it must judge, applies the proof rule against good and finds the first slower commit, with the history as a cache; it states the monotonic assumption of asv.

### Changed

- `bench gate` and `bench compare` print `insufficient samples` instead of a verdict below 9 samples per side.
- The history sources accept `bench bisect`.

## [0.1.0] - 2026-11-22

### Added

- `bench run`: a suite runner reading wall time, CPU time and peak memory of each command from `wait4`, with warm-up, cold runs, `reset_cmd`, `ok_exit`, CPU sets, a cgroup memory cap and a timeout that kills the whole process group.
- `bench compare`: interleaved A/B runs with the ratio of medians, its 95% bootstrap interval, the Mann-Whitney p-value, the Hodges-Lehmann shift, Cliff's delta, a Holm correction across metrics and the minimum detectable effect.
- `bench gate`: fails when the current median is slower than the threshold with the bootstrap interval excluding it and the corrected p-value below alpha; text or JSON report and an exit-code contract.
- `bench history`: an append-only JSON lines history with raw samples and the environment of every run.
- `bench detect`: recall with Wilson intervals and pairwise McNemar from a CSV of (item, tool, detected).
- A measurement lock (flock) and a minimum available memory check before every run.
- JSON logs (slog), a run id on every log line and history row, and a Prometheus text file export.
- The statistics with reference values; the README generator and lint of the Versatile standard.

[Unreleased]: https://github.com/versatile-sh/bench-engine/compare/v0.2.0...HEAD
[0.2.0]: https://github.com/versatile-sh/bench-engine/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/versatile-sh/bench-engine/releases/tag/v0.1.0
