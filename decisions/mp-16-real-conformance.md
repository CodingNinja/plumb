# mp-16: real-mode conformance reuses the demo suite's shape, not its world-typed builders

Context: the demo scripts (demo_shell_test.go, demo_reader_test.go) build their requests from world.World types, and
the coverage table (internal/demo/coverage_test.go) is test code of another package. Neither can be called with a
params source built from a real fixture without editing demo_* files, which the task forbids.

Decision: real_* keeps the same steps (repos and scopes, Today, findings, reconcile and watching, idempotent replay,
unknown repository; documents.get, render and source pages, tabs, timeline, errors) and the same coverage table (every
shell and reader op, every topic), with params taken from the fixture (first repo, a linked markdown document, a file
to peek at). Results are compared structurally only: Validate(), catalogue plumb_code on every error, paging and
ordering invariants, welcome ops[] equal to the bound set, unbound ops absent from ops[] and method-not-found. An op
whose params need an object the fixture may not have (a finding, a Today item, a claim, a verify proposal) may answer a
catalogue error instead of a result. A symbol peek is left out: the fixture's index has no symbol the suite can name
without reading the index (code.peek runs on a path).

Subscriptions: a resumed cursor keeps the history (reply cursor equals the one sent, no sub.reset). The documents
topics keep what they last sent, so a replayed change the new snapshot already shows is suppressed; the proof the resumed
subscription runs is a second edit (README and a new file) reported on it. A cursor "from before a rebuild" is a cursor
of no epoch of the feed: the feed answers ErrInvalidCursor and ErrCursorExpired alike (live.go), and both end in
sub.reset cursor_expired; a true rebuild would need the index file replaced under a running daemon. Invariant #3: the
sandbox tree hash is taken when the test starts and compared when it ends; the test's own user edits move the baseline
(treeGuard.accept), Plumb's work never may.

Why: no edits to demo_*, and the M4/M5 adapters are covered the moment they bind, because the table asks the catalogue
which ops are bound.

Revisit if: the demo suite exports its builders behind a params interface, or the daemon grows a rebuild op the test
can call.
