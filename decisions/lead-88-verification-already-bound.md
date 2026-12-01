# lead-88: documents.verification and documents.verify were already bound

**Context.** The PO saw method-not-found for `documents.verification` (Verify sheet, inspector lock tab) in real mode.
The task assumed mp-13/mp-14 left the ops unbound.

**Finding.** Both ops are bound on master: `service/scores` (mp-14) registers `documents.verification` and the
human-only, idempotent `documents.verify` with pack `core` (`scores.Contributions`, `service/register_scores.go`), over
the JudgmentStore. Every reader and shell op is bound in the real catalogue (checked: no unbound op in those areas).
`TestRealServesEveryBoundOp` and the new `TestRealVerificationRoundTrip` pass: both ops are in welcome `ops[]`, answer
over a session, validate against the schema, and verify then verification round-trips.

**Likely cause.** A stale daemon. A `plumbd -mode standalone -data <repo>/.build/plumb-data` started 2026-11-26 11:28
is still running, ten hours before mp-14 landed (21:20). A plumbd binary built before mp-14 has no scores contributions.
`make try-real` rebuilds plumbd each run, so a fresh `make try-real` is not affected.

**Decision.** No code change to the ops. Added the round-trip test. Left the old daemon alone (not mine; the lead or PO
restarts it: `make dogfood-down && make dogfood-up`, or kill pid 21859).

**Revisit if** method-not-found for these ops reproduces on a freshly built plumbd.
