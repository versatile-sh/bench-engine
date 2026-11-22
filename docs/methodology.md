# Methodology

How bench measures and what its statements mean. Nothing here is a guarantee about your machine; it is the procedure and its assumptions.

## Measurement

- Each run is a child process started in its own process group. Wall time is read from the injected clock around the run. User and system CPU and the peak resident set of the largest process come from `wait4` (rusage), so they include the children the command waited for.
- A timeout kills the whole group with SIGKILL, so no grandchild outlives the run.
- A command line is wrapped, outermost first, by `systemd-run --user --scope -p MemoryMax=... -p MemorySwapMax=0` (when `memory_max` is set), `taskset -c <cpus>` and `nice -n <n>`. Every child inherits the budget. `GOMAXPROCS` and `RAYON_NUM_THREADS` are set to the CPU count.
- Exit codes: `ok_exit` lists the accepted ones, default 0 and 1. A run with another exit is dropped and counted, never averaged in. A signal death reports -1 and is never valid. A timeout reports -9 and fails the command.
- Warm-up runs are discarded. `cold_runs` runs `reset` (paths deleted) or `reset_cmd` before each cold run and keeps them apart as `cold` rows. With paths but no `cold_runs`, the first warm-up is the one cold run.
- `bench compare` interleaves A and B (ABAB) after the warm-up, so a slow drift of the machine hits both alike.
- One lock (`flock` on `~/.cache/bench-engine/measure.lock` by default) is held for the whole invocation, and available memory must be at least `-min-mem` (default 10G) before every run, or the run fails with a clear error.
- Every history row records the environment: CPU model, kernel, scaling governor when readable, load average, available memory before and after, Go version, bench version, the commit and a run id.

## Statistics

For each metric (wall time, CPU time, peak memory; lower is better), A is the reference and B the candidate.

| Quantity | Method |
|---|---|
| Ratio | median(B) / median(A) |
| Interval | percentile bootstrap of the ratio of medians: both samples resampled with replacement 10,000 times from a seeded PCG, 95% level. The same input and seed give the same interval |
| p-value | two-sided Mann-Whitney U. Exact (enumerating the null distribution) when there are no ties and both samples have at most 25 values; otherwise the normal approximation with tie and continuity correction |
| Shift | Hodges-Lehmann: the median of every difference b - a, in the unit of the metric |
| Effect size | Cliff's delta, P(b > a) - P(b < a), in [-1, 1] |
| Multiple tests | Holm-Bonferroni across every metric and target tested in one run; the adjusted p is what the verdict uses and what is printed next to the raw one |
| Minimum detectable effect | 1.2533 * (1.96 + 0.84) * sigma/median * sqrt(1/n1 + 1/n2), with sigma = 1.4826 * MAD of the reference sample: a rough two-sided 5% test with 80% power under a normal approximation |

## The proof rule

A change is called a **regression** only when all hold: the ratio exceeds `1 + max-regression`, the lower end of the 95% interval exceeds it too, and the Holm-adjusted p is below alpha. An **improvement** is the mirror: the ratio and the upper end of the interval are below `1 / (1 + max-regression)` and the adjusted p is below alpha. Everything else is **no significant change**, and the output says so, adding the smallest effect the sample could detect, so "no change" is not read as "no difference".

`bench gate` applies the rule to the rows of two sessions or commits of a history and exits 1 only on a proven regression.

## Detection quality

`bench detect` reads (item, tool, detected). Recall is detected/items with a 95% Wilson interval. Two tools are compared with McNemar's test on the items both saw: the exact binomial test when the discordant pairs number fewer than 25, the continuity-corrected chi-square otherwise.

## Assumptions and limits

- Samples are treated as independent draws. Runs on one machine are autocorrelated (thermal state, cache); interleaving and warm-up reduce it, not remove it.
- The bootstrap of a median needs enough runs: with fewer than about 8 per side the interval is coarse and the minimum detectable effect is large. The output prints it.
- Mann-Whitney tests a shift of the whole distribution, not of the median alone; the bootstrap interval is on the median ratio.
- Holm controls the family-wise error across the tests of one run, not across runs repeated until a result appears.
- Peak memory is the largest single process, not the sum of a process tree.
- A governor other than `performance`, a loaded machine or a swapping one invalidates a comparison; the row records them so you can tell.
- The CPU-pinning and cgroup wrap need `taskset` and a user systemd; leave `cpus` and `memory_max` empty where they do not exist.

## Not built yet

Per-phase timing when a suite defines phases, Go profile capture with a pprof top-N diff, `bench bisect` (walking commits with the same rule to find the first significant regression), and an OTLP export. Their design is in [integration.md](integration.md).
