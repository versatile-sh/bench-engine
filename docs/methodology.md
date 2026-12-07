# Methodology

How bench measures and what its statements mean. Nothing here is a guarantee about your machine; it is the procedure and its assumptions.

## Measurement

- Each run is a child process started in its own process group. Wall time is read from the injected clock around the run. User and system CPU and the peak resident set of the largest process come from `wait4` (rusage), so they include the children the command waited for.
- A timeout kills the whole group with SIGKILL, so no grandchild outlives the run.
- A command line is wrapped, outermost first, by `systemd-run --user --scope -p MemoryMax=... -p MemorySwapMax=0` (when `memory_max` is set), `taskset -c <cpus>` and `nice -n <n>`. Every child inherits the budget. `GOMAXPROCS` and `RAYON_NUM_THREADS` are set to the CPU count.
- Exit codes: `ok_exit` lists the accepted ones, default 0 and 1. A run with another exit is dropped and counted, never averaged in. A signal death reports -1 and is never valid. A timeout reports -9 and fails the command.
- Warm-up runs are discarded. `cold_runs` runs `reset` (paths deleted) or `reset_cmd` before each cold run and keeps them apart as `cold` rows. With paths but no `cold_runs`, the first warm-up is the one cold run.
- `bench compare` interleaves A and B after the warm-up in rounds. The default order, `-order abba`, alternates AB and BA, so a slow drift of the machine (thermal, a neighbour ramping up) cancels across rounds instead of always landing on B; `-order abab` runs A first in every round.
- One lock (`flock` on `~/.cache/bench-engine/measure.lock` by default) is held for the whole invocation, and available memory must be at least `-min-mem` (default 10G) before every run, or the run fails with a clear error.
- Every history row records the environment: CPU model, kernel, scaling governor when readable, load average, available memory before and after, Go version, bench version, the commit and a run id.

## Statistics

For each metric (wall time, CPU time, peak memory; lower is better), A is the reference and B the candidate.

| Quantity | Method |
|---|---|
| Ratio | median(B) / median(A) |
| Interval | percentile bootstrap of the ratio of medians: both samples resampled with replacement 10,000 times from a seeded PCG, 95% level. The same input and seed give the same interval |
| p-value | two-sided Mann-Whitney U. Exact (enumerating the null distribution) when there are no ties and both samples have at most 25 values; otherwise the normal approximation with tie and continuity correction |
| Paired p-value | `bench compare` default (`-test paired`): the rounds where both runs were valid, two-sided Wilcoxon signed-rank of b - a; zeros dropped; exact without ties up to 25 rounds, else normal with tie and continuity correction. The ratio is the median per-round ratio b/a and its interval resamples rounds. `-test unpaired` uses Mann-Whitney on all valid runs |
| Shift | Hodges-Lehmann: the median of every difference b - a, in the unit of the metric |
| Effect size | Cliff's delta, P(b > a) - P(b < a), in [-1, 1] |
| Multiple tests | Holm-Bonferroni across every metric and target tested in one run; the adjusted p is what the verdict uses and what is printed next to the raw one |
| Minimum detectable effect | 1.2533 * (1.96 + 0.84) * sigma/median * sqrt(1/n1 + 1/n2), with sigma = 1.4826 * MAD of the reference sample: a rough two-sided 5% test with 80% power under a normal approximation |

## Threshold policies

The proof rule is the default policy of every metric, called `statistical`. `bench gate` can hold a metric to another policy, in Bencher's vocabulary, with `-policy metric=spec` (repeatable) or the `policies` map of a suite file read with `-suite`; a flag overrides the suite. A spec is `kind[:limit][,window=N][,min-sample=N]`:

| Spec | Judges | Regression when |
|---|---|---|
| `statistical` | the proof rule against the baseline session | the rule above |
| `static:L` | the median of the current samples | median > L (the unit of the metric); exact, so suited to instruction counts and sizes |
| `percentage:P%` | the median against the mean of the history points | median > mean * (1 + P/100); an improvement below mean * (1 - P/100) |
| `z-score:Z` | the median against the mean and the sample standard deviation of the history points | z > Z; an improvement below -Z; a flat history makes any rise infinite sigmas |
| `ignore` | nothing: the metric is recorded and reported, never judged | never |
| `window=N` | modifier: only the last N history points feed the policy (default all) | |
| `min-sample=N` | modifier: the fewest history points (samples, for `static`) before the policy judges; below it the answer is `insufficient samples` | |

The history points of a key are the rows of the same tool, target, mode and CPU set that precede the last current row in the file, each reduced to the median of its raw samples. `percentage` needs one point and `z-score` two, more with `min-sample`. A policy replaces the proof rule for its metric only, is outside the Holm family, and the nine-sample floor does not apply to it: a static limit on an instruction count is a legitimate verdict on one sample. Policies apply to `gate`; `compare` always uses the proof rule. Names accept the aliases of `-metric` (`wall`, `cpu`, `rss`, `instructions`, `cycles`, `branch-misses`). The same spec string is the intended form of a per-metric expectation wherever a runner declares one.

## Change points

`bench changes -history f -metric wall -target <id>` reads the rows of a target in file order, one series per key (tool, mode, CPU set), each point the median of the row's raw samples of the metric, and looks for the places where the level changes, instead of comparing only the last run with the previous one. The method is E-Divisive means (Matteson and James, 2014; applied to performance history at MongoDB, Daly et al., ICPE 2020). For a split before index tau, with m values on the left and k on the right, the statistic is Q = m*k/(m+k) * (2/(mk) * sum|x-y| - sum|x-x'|/C(m,2) - sum|y-y'|/C(k,2)); the best tau is the one with the largest Q. Significance is a permutation test: the segment is shuffled `-permutations` times (default 499) with a seeded generator, and p = (1 + the shuffles whose best Q is at least the observed one) / (permutations + 1). A split with p at most `-alpha` (default 0.01) is a change point and both halves are searched again; segments shorter than `-min-size` (default 5) are never produced. The same series and seed give the same change points.

Each change point prints its date, session and commit (the first row of the new level, and the commit before it), the medians of the two segments next to it and their ratio as the magnitude. Limits: the cost is O(permutations * n^2), so a series is capped at 2,000 points; rows from different machines or settings in one series look like changes (filter them by target and key); the test controls false alarms per series at about `-alpha`, not across many series; a change point says where the level moved, not which commit caused it, which needs `bench bisect` or a read of the commits around it. Thresholds stay the safety net for a regression that arrives in one step.

## Exports

`bench history -file f -export hyperfine-json` writes the JSON of hyperfine 2.0 (`schema_version` 2: `results[]` with `command`, `measurements[]` and `summary`), checked against a real `hyperfine --export-json` of hyperfine 2.0.0 (crates.io package built from commit `b33755fe1fca8bcc1f182c773ca3ab040bfe517d`, `src/export/json.rs`); a copy of that output is the test fixture, and a test requires every key bench writes to exist in it. Hyperfine 2 renamed the keys of 1.x (`times`, `mean`, `user`, `system` at the result level are gone): each measurement is an object of metrics (`time_wall_clock`, `time_cpu`, `memory_peak_resident` in bytes, `instructions`, `cpu_cycles`, `branch_misses`) and the summary has `count`, `mean`, `stddev` (null for one run), `median`, `min`, `max` per metric. The history keeps CPU time as one total and keeps no exit codes, so `time_user`, `time_system` and `exit_code` are left out, never invented. `command` is `tool / target / mode`.

`-export github-benchmark` writes the `customSmallerIsBetter` array of github-action-benchmark: `name` (`tool / target / mode / metric`), `unit`, `value` (the median), `range` (`± stddev`) and `extra` (runs, commit, session). `-session` limits both to the latest rows of a session, run id or commit.

`-format markdown` on `compare` and `gate` writes a table of the same evidence (ratio, interval, Holm p, verdict) and the policy checks, for `$GITHUB_STEP_SUMMARY`.

## Bisecting

`bench bisect -good <ref> -bad <ref> -build "<cmd>" -run "<cmd>" [-metric wall]` finds the first commit of the range that is proven slower than good. It resolves both refs with git, lists the commits reachable from bad and not from good (oldest first, `git rev-list --reverse --topo-order`, merges flattened), and checks each commit out in a temporary worktree of the repository, never in your working copy; the worktree is removed when the command ends, also on error. At a commit it runs `-build` through `sh -c`, then `-warmup` and `-runs` runs of `-run` (split on spaces, pinned and capped like `compare`), and applies the proof rule of the comparison against the samples of good: a commit is bad when a selected metric is a proven regression (the ratio over `1 + max-regression`, the bootstrap interval excluding it, the Holm-corrected p below alpha). Good is measured first, then bad (which must itself be a proven regression, or there is nothing to bisect), then a binary search judges about log2(n) commits in between.

The assumption is asv's: the range is monotonic, so once a commit is slower every later one is. A regression that appears and is fixed, or two regressions, can send the search to a wrong commit; the table lists every judged commit with its evidence so you can see it. Commits are measured one after the other, not interleaved, so a drift of the machine hits them unevenly: run `bench doctor` first and keep the machine quiet. A run must exit 0 to count; a build that fails stops the search with the build output, and fewer than 9 valid runs at a commit stops it too (the 9-sample floor).

With `-history`, every measured commit is appended as a row (tool `bisect`, the commit, the target and a note with the run command, metrics and run count) and reused on the next search that has the same commit, target, run command and metrics, so repeating or extending a bisection measures only what is new.

## Outliers

Every result reports the values outside the Tukey fences of each sample: mild beyond 1.5 and severe beyond 3 interquartile ranges from the quartiles (linear interpolation, as Criterion.rs does). They are flagged and kept: the median, the bootstrap and the rank test are already robust to them, and dropping a slow run is a decision the reader should make.

## The proof rule

A change is called a **regression** only when all hold: the ratio exceeds `1 + max-regression`, the lower end of the 95% interval exceeds it too, and the Holm-adjusted p is below alpha. An **improvement** is the mirror: the ratio and the upper end of the interval are below `1 / (1 + max-regression)` and the adjusted p is below alpha. **Fewer than 9 samples on either side** is **insufficient samples**: no verdict, never a regression or an improvement, and the result stays out of the Holm family. The floor is the one Google Benchmark states for its Mann-Whitney comparison. Everything else is **no significant change**, and the output says so, adding the smallest effect the sample could detect, so "no change" is not read as "no difference".

`bench gate` applies the rule to the rows of two sessions or commits of a history and exits 1 only on a proven regression.

## Instruction counts

`-metric instructions` (also `cycles`, `branch-misses`; a comma list mixes them with `wall`, `cpu`, `rss`) wraps each run as `perf stat -x, -e instructions:u -o <file> -- <cmd>`, innermost, inside `systemd-run`, `taskset` and `nice`, so only the command and its children are counted, in user space. The totals enter the same pipeline as time: raw series per run, median ratio, bootstrap interval, Mann-Whitney, Holm across the selected metrics, the same proof rule. `bench run -metric` and the suite field `counters` record them for a history.

Why it resists noise: the instructions retired by a deterministic program depend on the code path, not on frequency scaling, turbo, cache warmth or a neighbour taking the CPU, which is what makes wall time noisy. Tools that gate on it (iai and Gungraun through Cachegrind and Callgrind, CodSpeed's CPU simulation) run a benchmark once for this reason; bench counts with the hardware PMU, so it keeps the speed of the real run and the same repeated-run statistics.

Limits:

- It does not see time spent waiting: disk, network, sleeps, lock contention. An I/O-bound command can get slower with no change in instructions. Gate it on wall time as well.
- Counts vary slightly across CPU models and microcode, and with the kernel, libc and dynamic loader. Compare only on one machine and one image.
- Multithreaded commands and anything that spins or retries are not deterministic in instructions either.
- It needs `perf` and a PMU the machine exposes to the process. `perf_event_paranoid` must be 2 or lower for counting your own processes in user space. Many VMs and CI runners expose no PMU.
- There is no silent fallback. `bench compare` counts `true` under `perf` once before any measurement. When `perf` is missing, writes no counters or reports `<not supported>` or `<not counted>`, it fails there with an error naming the cause (`-counters require`, the default). With `-counters auto` it drops the counter metrics, judges wall and CPU time (paired by default) and says so in the text, markdown and JSON (`counters_unavailable`); no count is measured or estimated. `bench doctor` shows the settings.
- `bench gate` names a metric only one side of the comparison carries, such as instructions recorded on a machine with `perf` and missing on one without, as not judged, instead of dropping it silently.
- The wall time recorded beside the counters includes the start of `perf`.

## Calibration

`core/calibrate` runs the verdict itself (`verdict.Evaluate` or `EvaluatePaired`, then `Decide`) on synthetic series with a known slowdown and lognormal noise: per-run jitter (CV), a per-round host factor shared by both runs (shared VM) and a linear drift. Its tests pin the detection rate of chosen cells and check that A/A comparisons (no effect) across three metrics under one Holm correction call a change at most alpha of the time; they are seeded and deterministic. `go test ./core/calibrate -run Sweep -v -calibrate.trials=400` prints the whole table at production resamples. At 400 trials, 10,000 resamples:

| Method, host | CV | n | 1% | 2% | 5% | 10% |
|---|---|---|---|---|---|---|
| unpaired, iid | 1% | 9 / 15 | 0.37 / 0.56 | 0.92 / 0.99 | 1.00 / 1.00 | 1.00 / 1.00 |
| unpaired, iid | 3% | 9 / 15 | 0.04 / 0.06 | 0.16 / 0.24 | 0.77 / 0.93 | 1.00 / 1.00 |
| unpaired, iid | 8% | 9 / 15 | 0.01 / 0.03 | 0.02 / 0.05 | 0.13 / 0.21 | 0.50 / 0.72 |
| paired ABBA, iid | 1% | 9 / 15 | 0.31 / 0.56 | 0.85 / 0.98 | 1.00 / 1.00 | 1.00 / 1.00 |
| paired ABBA, iid | 3% | 9 / 15 | 0.04 / 0.09 | 0.12 / 0.25 | 0.69 / 0.93 | 0.99 / 1.00 |
| unpaired, shared VM | 1% | 9 / 15 | 0.00 / 0.00 | 0.02 / 0.02 | 0.25 / 0.54 | 0.94 / 1.00 |
| unpaired, shared VM | 3% | 9 / 15 | 0.01 / 0.00 | 0.02 / 0.03 | 0.21 / 0.37 | 0.86 / 0.97 |
| paired ABBA, shared VM | 1% | 9 / 15 | 0.30 / 0.55 | 0.85 / 0.99 | 1.00 / 1.00 | 1.00 / 1.00 |
| paired ABBA, shared VM | 3% | 9 / 15 | 0.04 / 0.09 | 0.13 / 0.25 | 0.69 / 0.93 | 0.99 / 1.00 |

Shared VM is a 5% per-round host factor and a 3% drift over the run. Read it as: on a quiet host the paired test costs a little power at n = 9; on a shared host the unpaired test loses most of it and the paired one keeps it. With 8% jitter, nothing under 10% is detected reliably at n = 15: run more rounds or count instructions. A/A false positives over 3,000 to 6,000 trials, three metrics under Holm: unpaired 0.037 (n = 9) and 0.038 (n = 15), paired ABBA 0.028 to 0.040, all under alpha 0.05; heavily tied (quantized) series stay far under it.

## Machine preflight

`bench doctor` reads the settings that add noise and prints one line each, `ok`, `warn` or `info` (could not be read), with the advice for a warning: the scaling governor (not `performance`), turbo/boost on (`intel_pstate/no_turbo` or `cpufreq/boost`), SMT active, ASLR on, CPU 0 inside the measured set, `perf_event_paranoid` above 2 and `perf` missing (both make instruction counts unavailable), the load average above half the measured CPUs, and available memory below `-min-mem`. Then it runs a pilot command (`-cmd`, `-runs` times, under the lock, pinned to `-cpus`) and prints its coefficient of variation (sample standard deviation over the mean of the wall time), warning above `-cv-warn` (default 5%). The pilot is a screen for a noisy machine, not a measurement of your command: use your own command in `-cmd` for that. Doctor exits 0 whatever it finds; the warnings are in the text and in `-format json`.

## Detection quality

`bench detect` reads (item, tool, detected). Recall is detected/items with a 95% Wilson interval. Two tools are compared with McNemar's test on the items both saw: the exact binomial test when the discordant pairs number fewer than 25, the continuity-corrected chi-square otherwise.

## Assumptions and limits

- Samples are treated as independent draws by the unpaired test. Runs on one machine are autocorrelated (thermal state, cache, a noisy neighbour on a shared VM); interleaving and warm-up reduce it, not remove it. The paired test removes what both runs of a round share.
- The bootstrap of a median needs enough runs: with fewer than about 8 per side the interval is coarse and the minimum detectable effect is large. The output prints it.
- Mann-Whitney tests a shift of the whole distribution, not of the median alone; the bootstrap interval is on the median ratio.
- Holm controls the family-wise error across the tests of one run, not across runs repeated until a result appears.
- Peak memory is the largest single process, not the sum of a process tree.
- A governor other than `performance`, a loaded machine or a swapping one invalidates a comparison; the row records them so you can tell.
- The CPU-pinning and cgroup wrap need `taskset` and a user systemd; leave `cpus` and `memory_max` empty where they do not exist.

## Not built yet

Per-phase timing when a suite defines phases, Go profile capture with a pprof top-N diff, a Valgrind or callgrind fallback for instruction counts where the PMU is hidden, a skip verdict for commits that do not build in `bench bisect`, and an OTLP export. Their design is in [integration.md](integration.md).
