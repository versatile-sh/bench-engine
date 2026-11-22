# Experiments

An experiment runs the code you trust (the control) and a replacement (the candidate) side by side on the same input, hands back the control's result, and records whether the candidate matched and how long each took. The model is GitHub's [Scientist](https://github.com/github/scientist). Use it to prove a rewrite equivalent on real traffic before you switch, then read the evidence with `bench experiment report`.

## Experiment or `bench compare`

| Question | Tool |
|---|---|
| Is the candidate as fast, on a quiet machine, under controlled runs? | `bench compare` |
| Does the candidate give the same answers on real inputs, and how fast is it there? | experiment |

`bench compare` measures speed on one command under a lock, CPU pinning and a memory check. An experiment measures agreement on the inputs you actually have (a commit's files, a request) and records timing as a by-product. Its timings are noisy: they come from ordinary runs, in a random order, on a shared machine. Use the report's timing verdict as a hint and confirm a speed claim with `bench compare`.

## From Go

```go
x := experiment.New[Result]("vlint-port",
    experiment.Publish(publish.All(
        publish.Slog{Log: logger},
        publish.History{Store: historyfile.Store{Path: "bench/history.jsonl"}, Who: publish.Local(time.Now()), Now: time.Now},
    )),
    experiment.Sampling(10),
    experiment.Clock(time.Now),
).
    Control(func(ctx context.Context) (Result, error) { return old(ctx, in) }).
    Candidate("new", func(ctx context.Context) (Result, error) { return fresh(ctx, in) }).
    Compare(func(a, b Result) bool { return a.Equal(b) }).
    Ignore(func(control, candidate Result) bool { return candidate.OnlyOrderDiffers(control) }).
    Clean(func(r Result) any { return r.Summary() })

result, err := x.Run(ctx)
```

- `Run` always returns the control's value and error. A candidate that errors, panics or differs never reaches the caller. The control's own panic propagates, because it is your code.
- `Clock` is injected like everywhere in bench-engine; without it durations are zero.
- Branches run one after another in a random order (seed it with `Seed` in tests), so neither always gets the warm cache.
- `Compare` defaults to `reflect.DeepEqual`. `Ignore` runs only on a mismatch and turns it into an ignored one. Two errors match when their messages are equal. A panic in `Compare`, `Ignore` or `Clean` counts as a mismatch or an unclean value, never as a caller error.
- `Enabled` and `Sampling` decide per run whether the candidates run at all; when they do not, only the control runs and nothing is published.
- `Trial` is `Run` that also returns the recorded trial (outcomes, durations, order, cleaned values).
- A publisher error or panic goes to `OnError`, never to the caller. There is no network code: the publishers are a history file and a `slog` logger.
- Configure the experiment before sharing it; `Run` is then safe from many goroutines.

## From the command line

```sh
bench experiment run -name vlint-port -control "vlint -json" -candidate "gvlint -json" \
  -compare lines-set -history bench/experiments.jsonl -log bench/mismatch.jsonl -- file1.go file2.go
```

Both commands get the same arguments (after `--`) and the same stdin. The caller receives the control's stdout and exit code, and the candidate's output is discarded. A mismatch writes one JSON line to `-log` (stderr when omitted). Commands are split on spaces, with no shell quoting: wrap anything complex in a script.

`-compare` modes: `stdout` (bytes equal), `exit` (only the exit codes), `json-set` (equal JSON values, arrays as unordered collections), `lines-set` (equal sets of non-empty lines, for linters). The exit codes must match in every mode.

The outcome of a run is typed (`service.ExperimentOutcome`: the control's output, the trial, matched, mismatched and ignored counts), so a caller other than the CLI can check it.

## History rows

Each trial appends one row per branch with `source` `bench experiment`, the experiment name as `target`, `control` or the candidate's name as `tool`, one wall sample in seconds, the run id and the environment of every bench row. A candidate row adds `outcome` (`matched`, `mismatched`, `ignored`) and `baseline_tool` `control`. `bench history` shows them.

## Report

```sh
bench experiment report -history bench/experiments.jsonl -name vlint-port
```

Per candidate: the counts, the mismatch rate with a 95% Wilson interval, the timing against the control (ratio of medians with the bootstrap interval, Mann-Whitney p, Hodges-Lehmann shift, Cliff's delta, Holm across candidates) and a verdict:

- `candidate X matches control: 0 mismatches in N runs, upper bound U% at 95%` (U is the Wilson bound, close to the rule of three, 3/N);
- `candidate X differs from control: k mismatches in N runs, rate R%, 95% Wilson interval [lo, hi]`;
- followed by `candidate faster`, `candidate slower` or `no significant change in timing`.

Zero mismatches never proves equivalence, it bounds the rate: after 100 clean runs the rate may still be 3.7%.

## Production safety

- Candidates must not have side effects: no writes, no sends, no payments. Give a candidate a read-only or sandboxed path, or do not experiment on it.
- The work is done twice or more: the cost, the load and the latency add up (the caller waits for every branch). Sample, and keep candidates cheap or bounded by the context.
- A candidate has no timeout of its own; honour the context you are given.
- The values you publish may hold personal data: shape them with `Clean`.
- Ignore rules hide differences: keep them narrow and review the ignored count in the report.
