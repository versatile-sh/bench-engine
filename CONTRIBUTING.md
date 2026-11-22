# Contributing

## Requirements

[mise](https://mise.jdx.dev) installs the pinned toolchain from `mise.toml`: Go, golangci-lint, `vlint` and revive. The README lint needs Node.js. Semgrep runs from `PATH`.

```sh
mise install
lefthook install
```

## The check

```sh
mise run check
```

It runs gofmt, `go vet`, the generated golangci config drift check, `vlint` with every analyzer, golangci-lint, the race tests, the README lint and Semgrep on new findings. lefthook runs it before every push.

## Code rules

- No inline comments. Every exported symbol has a doc comment of at most two lines; nothing else is a comment. `vlint` enforces it.
- Dependencies point inward: see the layout table in [ARCHITECTURE.md](ARCHITECTURE.md).
- No wall-clock reads outside `app/`, `cmd/` and tests: take a `port.Clock`.
- Statistics carry reference values in their tests (a hand computation or a published vector), never only a round trip.
- A test never skips silently.

## Pull requests

One concern per commit, each commit building. Open the pull request against `main` from a feature branch; it is merged with a merge commit after the check is green. Never push to `main`.

## Releases

Each release has an entry in [CHANGELOG.md](CHANGELOG.md) and an annotated tag `vX.Y.Z` on `main`.
