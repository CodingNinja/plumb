# MP notes: plumbd serving real data (lead-40, 2026-11-26)

The plan is `design/plans/MP.json` (18 tasks). These notes cover four things: where each op's data comes from, the
build order, what lights up when M4 and M5 land, and the framework-to-feature ratio.

## Ops to data

| Op / topic | Data (on master now unless marked) | Task |
|---|---|---|
| `repos.list`, topic `repos` | ledger `repositories` + index `Repository` + runtime status | mp-06 |
| `repos.summary`, topic `repos.summary` | index counts, snapshot docs; finding and needs-you counts come from M4 through `SummaryCounter` | mp-06 (+mp-13) |
| `scopes.list` | index `Snapshots` (default, branches, worktrees) + `DivergenceCounts` | mp-06 |
| `repos.setWatching`, `repos.reconcile`, topic `index.progress` | daemon runtime: changesource pause and resume, deep reconcile job, pipeline counters | mp-04, mp-06 |
| `documents.get`, topic `documents.detail` | `DocumentReader` (document, paths, revisions, first seen), content sections, attribution | mp-07 |
| `documents.list` (new), topic `documents.list` (new) | `SnapshotDocuments` of the scope's snapshot | mp-02, mp-07 |
| `documents.render` | blob through `repo.Full` → `markdown/parse` → `markdown/render.Build`, link resolutions from the index | mp-08 |
| `documents.source`, `code.peek` | blob/worktree file + `source/highlight`, `SymbolsNamed` | mp-08 |
| `documents.connections` | `Links` + `LinkResolutionReader` (outbound, backlinks); M4 `GraphReader` edges later | mp-09 (+mp-14) |
| `documents.history` | `Revisions` + commits + attribution | mp-09 |
| `documents.sectionDiff` | stored sections of two contents (previous or a commit); "verified" base from M4 | mp-09 (+mp-14) |
| `timeline.list` (new), topic `repo.changes` (new) | `Commits` / `CommitFiles` (knowledge files), worktree overlay rows, index change feed | mp-02, mp-10 |
| `documents.annotate`, `refutations.record`, `judgments.undo` | new ledger `JudgmentStore` (doc_overrides, refutations, history) | mp-11, mp-12 |
| `findings.list/get/setState`, `today.get/list/ack`, `documents.overlays`, topic `today` | M4 `FindingReader` + attention items; ledger finding_states and attention_marks | mp-13 |
| freshness, validity, authority, intent and lifecycle fields; `documents.verification`, `documents.verify` | M4 `ScoreReader`, `GraphReader`; ledger verifications and the lockfile | mp-14 |
| `claims.get`, `documents.implementation`, claim pins | M5 `ClaimStore`, `SubsystemStore` | mp-15 |
| `account.get`, `session.*`, `subscribe` | already served by the session layer | none |

Real mode doesn't serve these yet, and they stay method-not-found until the plan that owns them adds them:

- `agents.activity`: M8.
- `notifications`: M7b or M8.
- `repos.add` and `repos.remove`: M7c first run. Until then, `plumbd -repo` registers repositories.
- The view-at-commit scope: M7c.
- `system.ticks` and `demo.*`: demo mode only.

## Order

1. **Start at once:** mp-01 (wiring, Opus), mp-02 (protocol 1.2 plus the demo serving it) and mp-11 (judgment store).
2. **Then:** mp-03 (daemon runtime), then mp-04 (live updates). mp-08, mp-09 and mp-12 start once mp-03 lands.
3. **After mp-04:** mp-05 (`plumbd` standalone, invariants #3 and #6), mp-06, mp-07 and mp-10.
4. **Then:** mp-16 (real conformance, reusing the M6a demo scripts and coverage table) and mp-17 (thin Mac Documents and Timeline lists).
   mp-17 also waits for M7a2 to land (externalDeps `m7a2-08`).
5. **Engine adapters:** mp-13, mp-14 and mp-15 start when their M4 and M5 tasks land.
6. **Last:** mp-18 acceptance.

**Critical path:** mp-01 → mp-03 → mp-04 → mp-07 → mp-13/14 (waiting on M4) → mp-15 (waiting on M5) → mp-18.

**Peak ready at once:** 4, right after mp-03 lands.

## What lights up when M4 and M5 land

The runner doesn't read the `externalDeps` field. Each adapter checks `is_landed` first and ends BLOCKED at once if a
dependency is missing.

| When these land | Task | The app gains |
|---|---|---|
| m4-10, m4-13, m4-28, m4-30 | mp-13 | Today and Findings with real findings, triage (setState, ack, undo) that re-runs L2, finding pins in the reader, sidebar counts |
| m4-08, m4-09, m4-13, m4-15, m4-16, m4-17, m4-24, m4-25 | mp-14 | freshness, validity, authority and intent in the reader header and in Documents; Verify and "changed since verified"; graph connections |
| m5-02, m5-03, m5-07, m5-08, m5-11, m5-16 | mp-15 | claim popovers and pins, refutations on claims, the Implementation tab |
| m7a2-08 | mp-17 | the Documents and Timeline rows show real lists (otherwise the M7a scaffold stays) |

Until an adapter lands:

- Its ops are absent from welcome `ops[]` and answer method-not-found.
- The engine fields they would fill use mp-02's "not computed" forms, never a 0 or a guess.

The conformance coverage table (mp-16) already lists every catalogue op. Each adapter is tested the moment it binds,
without editing the suite.

## Framework to feature

| Kind | Tasks | Count |
|---|---|---|
| Framework and checks | mp-01 wiring, mp-11 judgment store, mp-16 conformance, mp-18 acceptance | 4 |
| Feature | mp-02 to mp-10, mp-12 to mp-15, mp-17 | 14 |

- **Ratio:** 0.29, or 0.38 if the daemon runtime (mp-03) counts as framework. Both are within the ≤ 0.5 rule.
- **Reviews:** only mp-01 (the service contract and the Makefile), mp-02 (the protocol contract) and mp-12 (the auth boundary for human-only writes).
- **Opus:** mp-01, mp-03 and mp-04 (concurrency and lifecycle). Every other task runs on Sonnet.

## Gotchas for the lead

- **try-real defaults:** `make try-real` defaults to a fresh copy of `fixtures/entropy-small/telltale`, so run `make fixtures` first.
  - `REPO=$(pwd)` works but is slow to index cold: this checkout has many git worktrees, and each becomes a worktree snapshot.
- **Reader before mp-13:** until mp-13 lands, the reader on a real repository gets method-not-found for `documents.overlays` and `documents.verification`.
  - This assumes the reader shows the document without pins in that case. mp-17's real test will show whether that holds.
- **Makefile rebases:** mp-01 and m5-01 both add Makefile targets. Expect a rebase, not a conflict of intent.
