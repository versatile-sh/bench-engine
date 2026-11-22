# Changelog

All notable changes are listed here. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and versions follow [Semantic Versioning](https://semver.org).

## [Unreleased]

### Added

- `experiment`, a Scientist-style library: a control and candidates run side by side in a random order, the control's result is always returned, candidate panics are contained, and every trial is published through a `Publisher` (history rows and a `slog` line per mismatch).
- `bench experiment run`: the same for two commands, with `stdout`, `exit`, `json-set` and `lines-set` comparisons; it returns the control's stdout and exit code.
- `bench experiment report`: mismatch rate with a Wilson interval and the timing of each candidate against the control, with a verdict.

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

[Unreleased]: https://github.com/versatile-sh/bench-engine/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/versatile-sh/bench-engine/releases/tag/v0.1.0
