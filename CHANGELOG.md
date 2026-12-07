# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

### Added

- `core/calibrate`: the verdict's detection rate per effect size and its A/A false-positive rate on seeded synthetic series (lognormal jitter, a shared per-round host factor, drift); tests pin the minimum detectable effect and keep A/A false positives under alpha across three Holm-corrected metrics; `-calibrate.trials=N` prints the full table.
- `stats.WilcoxonSignedRankP`, `stats.PairedMinDetectableEffect`, `verdict.EvaluatePaired` and `Result.Method` (`method` in JSON).
- `bench compare -test paired|unpaired`, `-order abba|abab` and `-counters require|auto`; `Engine.ProbeCounters` and `Comparison.Paired`; `perfstat` wraps a missing perf binary in `counters.ErrUnavailable`.
- `bench gate` lists a metric only one side carries as not judged (`unjudged` in JSON).

### Changed

- `bench compare` runs rounds in ABBA order and judges them with the paired Wilcoxon signed-rank test by default; `-order abab -test unpaired` restores the earlier behaviour.
- `bench compare` with counters probes `perf` once before measuring, so a machine that cannot count fails before any run.
- The bootstrap sorts its resamples in place: the same intervals for the same seed, about 4x faster at 10,000 resamples.

### Fixed

- The fake `perf` of the app tests read nanoseconds with a leading zero as octal and failed about one run in ten.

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
