# m0b-02: how our analyzers run and what they cover

## Context
AM1 §4.4 asks for custom analyzers (engine purity, map-range determinism, repo-write ban) plus a forbidigo ban of json v1.

## Decision
- **Runner: `go vet -vettool`**, not a golangci-lint module plugin. `core/tools/analyzers/cmd/plumblint` is a `unitchecker` binary holding all three analyzers; the m0b-01 Makefile loop already builds and runs every `cmd/<name>/main.go` under `lint-core`. The plugin system needs a custom golangci-lint build (extra minutes, a second binary to cache) and the vettool needs none; it type-checks test packages too.
- Each analyzer is its own package with `analysistest` testdata (passing and failing cases); `scope` holds the shared path matcher and the waiver parser.
- **Waivers:** `//plumblint:ignore <analyzer> <reason>` on the line, or the line above. A waiver without a reason is ignored.
- **enginepurity** (packages with path segment `internal/engines`): bans imports of `time`, `os/...`, `net/...`, `math/rand` and `math/rand/v2`, anything under `internal/store` or `internal/git`, and calls to `time.Now`. Spec-literal: even `time.Duration` needs the import, so an engine that wants one uses the waiver with a reason.
- **maprange** (all non-test files): a range over a map is reported if the body appends to an ident/selector slice not sorted later in the same function (sort.* or slices.Sort*), `+=` onto a string, sends on a channel, calls a function value (yield), or calls Write*/Print*/Fprint*/Encode. Appending to `m2[k]` and summing are order-independent and pass. This is a heuristic, not dataflow: it can miss output reached by another route.
- **repowrite** (everything except `internal/store`, `internal/spool`, `internal/datadir`, and `_test.go` files): reports os.Create/WriteFile/Remove/Mkdir*/Rename/Truncate/Chmod/Symlink etc., `ioutil.WriteFile`, the same methods on `*os.Root`, and `OpenFile` unless its flag is a constant with none of the write bits (read from the checked `os` package, so right per platform).
- **forbidigo:** sees the package name `json`, not the path, and v2 also has `Marshal`/`Unmarshal`, so the pattern lists only identifiers that exist in v1 alone (NewEncoder, NewDecoder, MarshalIndent, Indent, Valid, RawMessage, ...). The import ban in depguard remains what stops `json.Marshal` from v1.
- `golang.org/x/tools` moved from indirect to direct in go.mod (v0.53.0, already in the module graph).

## Why
Zero extra tooling, same code path locally and in CI, and testable with the standard `analysistest`.

## Revisit if
golangci-lint should report these findings inline (then wrap them as a module plugin), or the maprange heuristic misses a real nondeterminism (then move to SSA dataflow).
