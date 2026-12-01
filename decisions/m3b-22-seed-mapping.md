# m3b-22: how a fixture ledger seed maps onto the ledger

Context: fixtures/entropy-small/ledger-seed/<scenario>.json holds rows written for the Swift entropy tool (version-8 repository ids, Unix seconds). storetest/ledgerseed.Load puts them into a real ledger so re-attachment tests start from the judgments a rewrite scenario expects to recover.

Decisions:
- Repository: the seed's `repo_id` (a version-8 UUID, which core/ids.Parse rejects) is replaced by `Target.RepoID`, a registered repository. Load refuses an unregistered repository (`store.ErrNotFound`) and one whose org differs from `Target.Org`.
- Doc ids stay verbatim (`d_...`, `b_...`): they are what re-attachment must recover. Fingerprints, evidence hashes, oids, notes, reasons and actor ids stay. Verification ids stay as TEXT (also version-8 UUIDs); dependency rows keep their `verification_id`.
- Times: the seed is Unix seconds, the ledger is Unix milliseconds (APP_DESIGN §9.1: "Times are INTEGER Unix milliseconds UTC"; ledger.sql columns carry no other unit). Every `at` and `captured_at` is multiplied by 1000.
- Org: every row gets `Target.Org` (AM1 org_id columns); actor_id comes from the seed (`mara`).
- Anchors: the same columns, 64-byte little-endian BLOB (16 x uint32) and `doc_anchor` feed row that `CaptureAnchor` (m3b-12) writes, but inserted with plain SQL, because `CaptureAnchor` opens its own lane unit and units do not nest; one unit was required so a failed row leaves nothing. The seed's anchors are not validated through core types for the same reason as above (verbatim doc ids).
- Feed rows: one per inserted row, entity kind the singular table name (`finding_state`, `verification`, `doc_override`, `refutation`, `doc_anchor`), entity id the row key (finding state: `<fingerprint>/<actor_kind>`), actor the row's actor id (NULL for anchors, written by the system), `at` the row's time in ms, org and repo from the target. Dependencies have no feed row of their own (they belong to their verification).
- Idempotent: every INSERT is `ON CONFLICT DO NOTHING` and a feed row is emitted only when a row was added, so a second Load changes nothing. A seed row that differs from an existing row with the same key is left alone, not reported.
- CHECKs: no row needed a change; none was weakened and no seed was edited (rule 10). A refusal by a CHECK fails the load with `ErrSeed` and rolls the unit back.
- `Summary.Judgments` counts finding states, verifications, overrides and refutations (20 for squashMergeAgentBranch); anchors and dependencies are not judgments.
- Tests find the seed like the demo-world tests do (PLUMB_FIXTURES, repo root, or the main checkout of a linked worktree) and skip when absent unless PLUMB_REQUIRE_FIXTURES=1.

Revisit if: the Swift generator changes the seed shape (generator_version is 3), or a real re-attachment needs the seed's rows to differ on re-load.
