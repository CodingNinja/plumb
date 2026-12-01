# m4-04: ledger encoding, hash and views

Context: §10.0 needs a canonical LedgerSnapshot encoding whose sha256 is meta.ledger_hash, a human-only derivation view, a triage-only effective state, alias resolution and as-of filtering.

Decisions:
- New now returns (*Snapshot, error) (m4-01 returned *Snapshot). It refuses, with ErrInvalid: doc/subsystem overrides, suppressions, refutations and alignment marks not by a human; verifications unless (basis judged) == (actor human) and the actor is human or agent; finding states whose attested differs from (actor agent); attention marks by agents; duplicate primary keys (a total order is what makes the hash order independent); strings that are not valid UTF-8. The only caller so far (derive/contract.go) uses the type, not New.
- Encoding: json/v2 Deterministic, compact, one envelope {Version, then one array per kind in Rows order}, arrays never null, member names are the Go field names. The repo id is not hashed (the hash identifies ledger content). EncodingVersion bumps on any change. EmptyHash is pinned by a test.
- Human() keeps human rows (and registrations, anchors, aliases, which have no actor kind). Agent session rows are dropped (review: §10.0 line 4262, agent rows never feed another engine, so an inferred session must not change the view's hash); L2 attribution reads them from the full snapshot via Snapshot.AgentSessions(). Human() returns a Snapshot with its own hash. It also clears references to dropped verifications.
- EffectiveState: human and companion only, newer At wins, tie to human. AgentSays returns the agent row for display.
- Canonical is one hop, as §9.1.2 says chains are collapsed at write time.
- AsOf(ms): drops rows after ms, undoes later revocations/session ends and later supersession. Rows overwritten in place (doc_overrides, finding_states) cannot be recovered; documented on the method.

Revisit if: the ledger gains history tables for overrides (as-of could then be exact), or alias chains are allowed.
