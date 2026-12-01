# m3b-28: contentfix merged into fixtree

Decision: `backend/tests/content/contentfix` is deleted; every user imports
`plumb.app/backend/internal/testsupport/fixtree` instead, with identifiers
renamed one for one (`contentfix.Open`, `Tree`, `Expectations`).

Why: M3a's locator duplicated M2's `testsupport`, and PROGRESS.md (Known
issues, follow-up 2) asked for one locator. m3b-21's `fixtree` already had the
same API, located through `testsupport.Fixture`, and read-only enforcement, so
no API was added.

Coverage: the one check in `contentfix_test.go` that `fixtree_test.go` did not
have (telltale contains CLAUDE.md, non-empty) moved into
`TestOpenTelltaleReadOnlyAndSorted`. The .git exclusion and sorting checks were
already there.

Scope: only `_test.go` files outside `fixtree` and `tests/content` changed,
plus the `fixtree.go` package comment.
