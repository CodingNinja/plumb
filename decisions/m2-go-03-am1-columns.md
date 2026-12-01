# m2-go-03: AM1 columns go into ledger v1

**Context.** The ledger is migrated forever (§9.1). AM1 §6.2 says judgment rows carry `org_id` and `actor_id`,
repositories carry `org_id`, and personal state is keyed by `subject_id`; §11 answer 1: judgments are shared per org.
AM1 §9 (M2 row): the registry stores a path plus a platform locator. AM1 §12 S4: every authoritative write appends a
change-feed row in the same transaction. Adding these now avoids migrating the forever-ledger later.

**Decision.** v1 (`backend/internal/store/schema/ledger/ledger.sql`) is the §9.4 block extracted with sed, plus the
three SQLite column-order fixes from Swift (decisions/m2-04-sqlite-column-order.md, same `DEVIATION` markers), plus
these additions, each marked `-- AM1 §6.2`, `-- AM1 §9` or `-- AM1 §12 S4`. New columns go at the end of a table's
column list (before its table constraints), so the spec's columns keep their order. Every existing CHECK expression is
unchanged (BUILD_PROMPT rule 10).

The rule: a row that records what a principal decided carries `org_id TEXT NOT NULL` and `actor_id TEXT NOT NULL`
(the principal's opaque subject_id; locally `local` / `user:local`).

| Table | Outcome |
|---|---|
| repositories | + `org_id NOT NULL`; `bookmark BLOB` becomes `locator BLOB` + `locator_kind TEXT CHECK IN ('bookmark','bookmark_scoped','file_id','path_only')` (= core/repo.LocatorKind; nullable as the card gives it) |
| consents | + org_id, actor_id NOT NULL (granting consent is a decision) |
| doc_aliases | + org_id NOT NULL, actor_id nullable, new `CHECK ((method = 'user') = (actor_id IS NOT NULL))`: automatic re-attachment has no deciding principal, a user re-attach/merge/split always does |
| doc_overrides, subsystem_overrides, finding_state_history, refutations, accepted_registrations, alignment_marks, verifications | actor_id tightened to NOT NULL, + org_id |
| finding_states | actor_id NOT NULL, + org_id; PK stays (repo_id, fingerprint, actor_kind): shared per org, one row per actor kind |
| suppressions, directive_confirmations, decision_tripwires | + org_id, actor_id NOT NULL (had no actor_id) |
| proposals | + org_id; `decided_by` stays the deciding actor's subject_id (no extra actor_id: the row is created by an agent session) |
| refusal_reports | + org_id, actor_id NOT NULL: a person pastes the report and judges its outcome |
| api_clients | + org_id, actor_id NOT NULL: the person who issued the token, which acts as them |
| paired_devices | + org_id, actor_id NOT NULL: the person who paired the device; a phone belongs to one person |
| attention_marks | actor_id NOT NULL, PK (repo_id, actor_id, item_key, mark): personal |
| inbox_marks | + actor_id NOT NULL, PK (repo_id, actor_id, doc_id): personal |
| change_feed (new) | exactly the card's shape, STRICT, + index change_feed_repo(repo_id, seq) |
| verification_dependencies, refusal_attributions | unchanged: children of a row that already carries the principal |
| ledger_meta, doc_anchors, attention_budget, instruction_tests, agent_sessions, gate_results, command_replay, away_key_epochs, egress_log, health_snapshots | unchanged: system receipts, captures, counters or reserved; no principal decides them (gate acknowledgements come from a commit trailer) |

v1 also inserts `ledger_meta.schema_version = '1'`. `created_at` cannot be in v1's SQL (its checksum is pinned and a
time would change it), so `ledger.Migrate` stamps it right after Apply from the injected clock (Unix ms, as TEXT),
idempotently; if a crash fell between the two, the next Migrate takes v1's recorded `applied_at` (seconds × 1000).
Migrate always sets NeverDestructive and refuses a nil clock. v1 checksum:
`b1b12fe9b71c01b3fd3bdae7ac6297beb41847d90a05bff8dab9f228b10a76aa` (TestV1ChecksumPinned).

**Why.** org_id/actor_id NOT NULL now is a free change; tightening a nullable column later in SQLite means rebuilding
the table, which a never-destructive ledger cannot do. Personal state in the key means a teammate's mark never hides
an item. A stamp outside the transaction keeps v1 byte-stable; the applied_at fallback keeps it deterministic.

**Revisit if** Today becomes multi-user (attention_budget counters may then need actor_id: a new migration adding a
table, since the PK cannot change in place), agent sessions need a principal (activity already carries principal_id),
or migrate gains a per-migration hook that can write inside the v1 transaction.
