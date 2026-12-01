# m4-01: package layout and engine contract

**Context.** Every M4 task's scope globs and interfaces depend on where the engine code lives and how an engine is
wired. design/plans/M4.json (notes "Package layout contract" and "Engine contract") fixes both; this file records
them verbatim so they survive a plan edit, then lists the choices m4-01 made while turning them into code.

## Package layout contract (copied from design/plans/M4.json)

Package layout contract (m4-01 records it in decisions/m4-01-package-layout.md; every scope glob depends on it; B = backend/internal). PURE engines under B/engines/ (enginepurity applies; no time, os, net, math/rand, crypto/rand, store, git, indexer, core/clock, adapters, protocol, server or cgo imports after m4-07): engine (framework types m4-01, logic m4-03), ledgerview (types m4-01, logic m4-04), freshness (m4-15), refs (m4-16), intent (m4-17), lifecycle (m4-18), dups (m4-19), families (m4-20), integrity (m4-21), orphans (m4-22), islands (m4-23), validity (m4-24), authority (m4-25), judged (m4-26: lifecycle_judged/final, session artifact), topics (m4-27), findings (m4-28), suppress (m4-29), attention (m4-30). ORCHESTRATION in B/indexer/derive (one package): contract*.go + doc.go (m4-01, m4-02), runner* (m4-06), reextract* (m4-12), purity* (m4-07), and ONE adapter file per engine, eng_<pkg>.go + eng_<pkg>_test.go, owned by that engine's task (registration through func init() + derive.Register, so no task ever edits a shared list); B/indexer/derive/derivetest (m4-05). Pipeline wiring in B/indexer/pipeline (m4-13) and B/testsupport/m4env (m4-13). Store, one interface file each plus its implementation and contract suite: store/graph.go (m4-02, m4-08) + records/index/graph* + storetest/graph*; store/scores.go (m4-02, m4-09) + records/index/scores* + storetest/scores* (+ the SCAFFOLD(M4) block of records/index/documents.go); store/findings.go (m4-02, m4-10) + records/index/findings* + storetest/findings*; store/ledgersnap.go (m4-02, m4-11) + records/ledger/snapshot* + storetest/ledgersnap*; store/dump.go + records/index/dump* (m4-31). Core (m4-01 only): core/repo.Blamer for M5. Test helpers: B/testsupport/budget (m4-01). Tests: backend/tests/eval/harness and backend/tests/eval/m4* (m4-14; M5 adds backend/tests/eval/m5/), backend/tests/integration/m4_* (m4-32), backend/tests/invariant/invariant{1_,8,12,15}* (m4-33).

## Engine contract (copied from design/plans/M4.json)

Engine contract (how every engine task works): an engine is a pure package with plain input and output types and named threshold constants in rules.go (one constant per threshold; UI copy references the constant, §10 line 4255), plus Rules() []engine.Rule for the catalogue. Its adapter eng_<pkg>.go implements derive.Engine {Spec(); Run(ctx, *Env)}: it reads store records through the Env readers, converts them into the engine's inputs, calls the engine, and writes outputs only through the Env stores named in its Spec.Writes. Engines exchange data only through the store columns in their Specs (the runner commits each engine's unit before the next runs), except finding candidates, which go to Env.Candidates (virtual columns candidates.<rule>) and only the findings engine reads. Every finding is L2 (findings is an L2 table), so finding producers are L2 engines even when their inputs are L1. L1 engines get an Env whose L2 field is nil (no as_of, no ledger). Engines needing bytes or adapter outputs that M3b does not persist (ADR supersession, nav entries, shingle sets) use Env.Extractor (m4-12, through RepoSource only, S27/S33). Rule ids and owners: links@1 (refs, edges only); integrity.broken_link@1, integrity.broken_anchor@1, integrity.case_mismatch@1, integrity.link_to_renamed@1, integrity.missing_reference@1 (integrity); orphan.no_inbound@1, orphan.unreachable@1, lifecycle.temporary_never_finalised@1 (orphans); orphan.island@1 (islands); duplication.exact@1, duplication.near@2, duplication.section@1 (edges only) (dups); families.version@1, families.same_topic@1 (edges only) (families); lifecycle.supersedes@1 (edges), lifecycle.plan_probably_completed@1 (lifecycle); freshness@3 score + staleness.freshness@3 finding (freshness); authority.competing_descriptions@1 (topics). One engine per rule id. instructions.command_mismatch@1 and consistency.toolchain_mismatch@1 (listed in §10.5) are M5's (facts and command checks).

## Choices made in m4-01

- **engines/engine** (pure). `RuleID` is a struct with unexported fields (comparable, usable as a map key) with
  `ParseRuleID`, `MustRuleID`, `NewRuleID`, `String`, `Name`, `Version`, `Category`, `Compare` and text marshalling.
  The name is one or more dot-separated `[a-z][a-z0-9_]*` parts, so edge and score rules without a category
  (`links@1`, `freshness@3`) parse; `Category()` is the first part when there are two or more, else "". Versions are
  positive decimals without leading zeros.
- `Tier` is an int (`Direct=1 < Structural < Semantic`; zero is invalid) with text marshalling to the schema values;
  `Weakest(a, b)` is the greater. `Basis.Engine()` is true only for observed and inferred.
- `Column` is `"table.column"`; `CandidatesColumn(rule)` gives `"candidates.<rule id>"`. `Spec` is as the card says;
  validation and DAG ordering are m4-03's.
- Graph values use plain strings for ids, oids and paths, like the M3b engines (reattach). `Edge.Evidence` is a
  pointer (relationships.evidence_id is nullable, one row); `Edge.AICacheKey` exists because the schema requires it
  for semantic edges. `Evidence.Detail` is a `jsontext.Value` (nil = NULL).
- `Candidate.Explanation` is `Explanation{Summary, Signals []Signal{ID, Detail, Data jsontext.Value}, Suggestion}`,
  matching findings.explanation `{summary, signals[], suggestion, fix_prompt_template}`; rule-specific signal fields go
  in `Data`. The fix prompt is `Candidate.FixPrompt`.
- `L1Context.RuleVersions` is `map[string]int` (rule, engine and adapter name to version: `store.AdapterVersion` is an
  int too). L1Context has no time, clock or ledger field.
- **engines/ledgerview** (pure). Rows carry no repo_id or org_id (the snapshot is per repository; `Snapshot.RepoID()`).
  NULL TEXT is "" and a NULL instant is 0 (documented per field). `agent_sessions.receipt` is not copied (it is a
  reconciliation report, not a derivation input). `New(repoID, Rows)` deep-copies and stably sorts every kind by its
  primary key; `Rows()` returns a copy, so a Snapshot is immutable. Canonical encoding, hash and views are m4-04's.
- **indexer/derive**. `Registry` holds engines by name; the package-level `Register`/`Catalogue` use one shared
  registry, and tests build their own `Registry` so a test engine never leaks into the runner's catalogue.
  `Register` panics on nil, an empty name or a duplicate (start-up programming errors). `DirtySet` is built with
  `NewDirtySet` (sorted, deduplicated); a nil `*DirtySet` is a full run and reports everything dirty.
  `Env.Files` is the `*files.Files` bundle and `Env.IndexDB` the repository's `*infra.DB` (what the pipeline passes to
  the `records/index` constructors), so M5 engines open their own record stores without a contract change.
  `CandidateSink` and `Extractor` are interfaces only (m4-06 and m4-12 implement them).
- **core/repo.Blamer** is a separate interface with `LineRange{Start, End}` (1-based inclusive; zero = whole file).
  No other core change: M4 needs none beyond it.
- **Makefile.** `test-pkg` runs `-v` (the only way t.Log WARN lines of passing tests reach the log) and prints package
  results, failures, skips, compile errors and WARN lines, plus the 8 lines before each `--- FAIL` on failure.
  Both targets pass `-timeout $(GO_TEST_TIMEOUT)` (30m, lessons rule 9), which accept-m3b lacks.
- **testsupport/budget is not created** (DEVIATION from the card). The PO rule of 2026-11-25 12:32 (lessons rule 13:
  timing checks only warn everywhere, `PERF-WARN ... load <avg>`, a JSON line in `.build/perf-warnings.jsonl`, "there
  is no strict mode") supersedes the card's `WARN` format and `PLUMB_PERF_STRICT=1`, and lead-33 (status ready)
  adds that helper as `backend/internal/testsupport/perfwarn` and rewrites this card's item (5) to "do not create
  testsupport/budget". A second helper would duplicate it; M4 tests use perfwarn.Check once lead-33 lands.

**Revisit if** a later task needs an Env field (add it in a contract*.go file, m4-02 style) or lead-33 does not land
(then the budget helper belongs to whoever owns testsupport next, built to lessons rule 13).

**Sequencing prerequisite (review finding).** lead-33 (`testsupport/perfwarn`) is not on master yet. Until it lands,
no timing helper exists, so any M4 task with a timing check must depend on lead-33 landing first. Later M4 tasks must
use `perfwarn.Check` and must not look for `budget.Check` (it does not exist, by design).
