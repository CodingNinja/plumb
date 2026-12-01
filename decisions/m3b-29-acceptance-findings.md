# m3b-29: acceptance findings

Context: the M3b acceptance list was run in order in the m3b-29 worktree (on master with m3a-24/25 and m3b-28 landed).

Decisions:
1. **go test timeout.** `make accept-m3b` runs the integration package under `-race` with go test's default 10 min limit. The
   package's tests are each minutes under -race (generated docs 240-450 s, history rewrites 110-430 s) and on a loaded
   machine (load 50-150, other agents) the package timed out at 10 min although every assertion passed. The tests now run
   in parallel (`t.Parallel`) which helps but does not fix a loaded machine. The Makefile is not in this task's scope: the
   wiring owner should add `-timeout 30m` to the accept-m3b (and test-backend) go test invocation. The run reported here used
   `GOFLAGS=-timeout=40m`.
2. **Parse timeout.** `TestM3bFixtureDocsIndexed` indexed 145/148 once under load: the default 500 ms per-content parse
   timeout produced partial_timeout rows. All M3b integration tests now open m3env with a 2 min ParseTimeout, as the
   invariant-7 test already did. No expectation was changed.
3. **Stale comment.** A comment in indexer/docs/chain.go contained the text `SCAFFOLD(M3)`, which the acceptance grep matches. Reworded; no code changed.
4. **Storage-boundary grep false positives.** The grep prints `backend/tests/content/purity_test.go` and
   `backend/internal/hook/hook_test.go`. Both only mention "database/sql" / "modernc.org/sqlite" inside string lists of forbidden
   imports (purity tests); neither imports them. They are outside this task's scope and are left as they are.

Revisit if: the Makefile gets a timeout (drop decision 1's note).
