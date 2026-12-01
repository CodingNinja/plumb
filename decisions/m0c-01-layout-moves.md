# m0c-01: layout moves, kept choices

## Context
M0c moves the repo to the layout in `design/repo-layout.md`. The task card fixed the moves and the rename of the
Go module; a few points were not spelled out.

## Decision
1. `make test` keeps `cross-backend` (`test: test-backend cross-backend test-entropy test-apple-pkg test-mac test-ios`).
   The spec's composition omits it, but the current `make test` runs `cross-core`, and dropping it would remove a gate.
2. `test-client` and `test-pkg` merge into one target, `test-apple-pkg`: it builds plumbd, runs the PlumbClient
   tests, then the PlumbKit tests. Their logs are now `test-apple-client.log` and `test-apple-kit.log`.
3. `Apps/CLI` and `Apps/Hook` stay at their old paths until m0c-02, which retires or moves them. `project.yml` and
   the designlint, lint and warning-check lists keep `Apps` for them.
4. `PlumbStore` no longer bundles the SQL: `SchemaSQL` resolves `backend/internal/store/schema/sql` from `#filePath`
   (a symlinked resource was copied as a dangling symlink by SwiftPM, so it was dropped). The `resources:` clause is gone. The Swift
   store is retired by m0c-02, so this works for in-repo package builds and tests only.

## Why
Each choice keeps the gate and the test coverage the same while the paths change. Changing the composition of
`make test` or dropping a test target would have been a behaviour change.

## Revisit if
A later milestone needs `cross-backend` separate from `make test`, or m0c-02 keeps any Swift package resource.
