# b2-24: the Systems list and the System page, built from what the index already holds

## Context
b2-07 shipped a first Systems table and page (documents, decisions, ideas) and left most of APP_DESIGN 4.5.4 and
4.5.5 unbuilt. The PO (2026-11-27): "Do all the UI work for the systems if we have that data". This file is the
survey of the index (which spec element has data, where it lives, what op change it needs) and the choices made
while building it.

## Survey: spec element, data source, op change, build now or no data

| Spec element | Data source in the index | Op change | Verdict |
|---|---|---|---|
| List: Name, Code (files), Status | `subsystems` | none | built (b2-07) |
| List: Docs | `entity_members` (kind doc) per system | `SystemRow.documents` | build now |
| List: Source of truth | `topic_clusters.canonical` (subsystem_topic clusters, L2 topics engine) + `doc_scores.authority`; verified = ledger `verifications` | `SystemRow.source_of_truth_*` | build now |
| List: "⚠ 2 competing" | `topic_clusters.is_contested` on the cluster of that canonical doc | `SystemRow.competing` | build now |
| List: Freshness | `doc_scores.freshness_band` of the source of truth (else the worst band of the direct documents) | `SystemRow.freshness` | build now |
| List: Open | open `findings` (unsuppressed, ledger state open, severity medium+) whose subject path is in the system | `SystemRow.open_findings` | build now |
| List: Δ7d | `doc_scores.age_days` with `baseline_kind = last_change` < 7 | `SystemRow.changed_7d` | build now |
| List: Coverage map (treemap) | `subsystems.source_lines` (area) + `subsystems.coverage` (fill) | none | build now |
| List: Sort Attention | the counts above | none (client rank) | build now |
| List: Status Planned / Removed | the subsystems engine writes `implemented` only | none | no data (shown as stored) |
| Header: kind, roots, counts | `subsystems`, members, decisions, ideas | counts already in arrays | build now |
| Header: AGE last doc change | newest `snapshot_documents.last_changed_commit_id` commit time of the member docs (capped) | `last_doc_change_at` | build now |
| Header: FRESHNESS band | as the list | (row) | build now |
| Header: "5 code changes since verified" | no per-path commit count without a history walk | none | no data |
| Header: VALIDITY ✓ 9/12 | `doc_scores.validity` of the member docs | `valid_documents`, `checked_documents` | build now |
| In one paragraph (AI off: quoted first paragraph) | `contents.first_paragraph` of the source-of-truth doc | `summary` | build now (quoted, ●) |
| In one paragraph (AI on: footnoted summary) | no on-device summary is stored per system | none | no data |
| Knowledge (docs grouped by intent, ✓ ⇄ ◐ marks) | members + `snapshot_documents.intent` + `doc_scores` | `SystemDocument.intent`, `.freshness` | build now |
| Decisions with effective status | `decisions_visible` + `decision_effective` | `KnowledgeRef.status` now effective | build now |
| Decisions "⚠ assum." | assumption checks are not stored per decision | none | no data |
| Open questions | ideas with status `open_question` | none (split client side) | build now |
| Open questions "(2 docs)" | no doc-mention count | none | no data |
| Ideas | ideas | none | built (b2-07) |
| Ideas "◌ not met" (revisit condition) | no revisit evaluation stored | none | no data |
| Source of truth card: doc, ✓/◐ basis, verified by you on date at commit | clusters + ledger verifications | `source_of_truth` | build now |
| Source of truth card: "All 8 locked dependencies intact" | no locked-dependency rows | none | no data |
| Source of truth card: Supersedes | cluster members with role `superseded_candidate`, member docs with lifecycle `superseded` | `source_of_truth.supersedes` | build now |
| Competing | contested cluster: the next members by authority | `competing` | build now |
| "No clear source of truth: 2 candidates" | as above | (fields) | build now |
| Code: files + Entry | capsule corpus entry points (symbols ranked by inbound graph edges) | `code` | build now |
| Code: "● changed 2 d" per file | no per-file last-change read | none | no data |
| Claims at risk | `claim_states` drifted / contradicted of member docs + `claims.text` + section anchor | `claims_at_risk` | build now |
| Agent instructions in scope | `directives` of instruction files at or above a root (capsule rule), `instructions.conflict` findings | `instructions` | build now |
| Recent sparkline + lines | `revisions` of the member docs (capped) per day, 14 days to as_of | `activity`, `recent` | build now (documents only; code commits: no data) |
| "Claude Code session · 3 docs touched" | session attribution is not joined to systems | none | no data |
| Capsule line ≈ tokens · built … [Preview] + Copy capsule ⇧⌘C | `capsules` (L2 capsule engine; daemon now reads it), else built on demand from the same inputs | `capsule` | build now |
| Known non-facts | ledger refutations in scope (capsule rule) | `non_facts` | build now |
| Show implementation ⌃⌘J | routes to the reader's Thread pane for the source-of-truth doc | `DocumentOpening.Intent.showImplementation` | build now (route) |
| Alignment ⌃⌘A | `alignment_items` has no writer; no Alignment screen | none | no data (no button) |
| Connections (grouped outline) | the page's own data: documents by tier, code, decisions, ideas, supersedes | none | build now (sheet) |
| Connections: Contradicts | no contradiction edges per system | none | no data |
| Why a system? explanation | `subsystems.derivation` | none | built (now a popover) |
| Why a system? Rename / Merge / Split / Not a system | ledger `subsystem_overrides` exists, but no protocol op writes it | none | no data (explanation only, no buttons) |
| Drag header out as `.capsule.md` | capsule markdown | none | build now |
| Error: system vanished | not_found from systems.get | none | build now (plain copy) |

## Decisions

1. **One cached snapshot table, bounded reads per system.** `systems.list` and `systems.get` read the snapshot's
   documents, doc scores, topic clusters, open findings, directives and effective decisions once per (repository,
   snapshot, generation, L2 run) and keep the last 4 in memory (`lists/systemfacts.go`), the pattern of the scores
   cache. Each list row then costs one members read (at most 1,000 members); a page of 200 rows is 200 bounded reads.
   The page's heavier parts (entry points, claims at risk, the on-demand capsule) come from the capsule corpus
   (`indexer/query.CapsuleCorpus`), built once per cache entry, never per request. Caps: members 1,000, claim docs 30,
   claims at risk 40, entry points 8, revisions 40 docs x 30, recent 10, instructions 50. Not measured on a large
   repository.
2. **Stores reached through `IndexFile()`** (as `service/scores` does): scores, views (capsules), graph and content
   readers are opened over the repository's index database, so the daemon's index handle did not need to change.
3. **Source of truth** = the canonical doc of the subsystem-topic cluster with the highest authority among the
   system's members; ✓ (observed) only when a person verified it in the ledger, otherwise ◐ inferred. A contested
   cluster lists its other members, by authority, as Competing (the attention engine's "Competing sources of truth").
4. **Freshness of a system** is the band of its source of truth; with none, the worst band among its direct
   documents; "unknown" when nothing is scored.
5. **Open** counts open findings (every severity, not suppressed, not closed in the ledger, not of a check the user
   turned off) whose subject path is under a root or is a member document: the number the Findings list shows for it.
   (Changed 2026-11-28: it was medium and above, so a system said 3 and Findings showed 7.)
6. **Attention sort** (client): open findings, then competing sources, then stale/drifting freshness, then changes
   in 7 days, then name. Deterministic, documented in the sort menu tooltip.
7. **Status** of a decision on the page is `decision_effective.status` when the ledger has one, else the stored
   status. decisions.list keeps the stored status (no change asked of that screen here).

## Spec deltas (for PO approval)
- **Split.** Systems keeps the shared Knowledge split (`HSplitView`, an `NSSplitView`): the person drags the divider;
  Systems starts the list at 640 pt because its table has more columns. The page is the detail, two columns from
  720 pt wide, one below (measured with `onGeometryChange`).
- **Toolbar.** The List | Coverage switch (segmented, icons) and Sort By menu are in the window toolbar (HIG: view
  switches live in the toolbar, as in Finder); the system count is the window subtitle (as in Mail).
- **Header actions.** Show Implementation, Copy Agent Context, Connections (sheet), Why Is This a System? (popover).
  Copy Agent Context is the one prominent button (`.borderedProminent`; `.glassProminent` drew unreadable dark text
  in dark mode). Named "Copy Agent Context", not "Copy capsule": plain language, same as the Edit menu item (⇧⌘C).
- **Columns.** Name, Status, Docs, Code, Source of truth, Freshness, Open, 7 days; Documentation and Lines are
  hidden by default (right-click the header). "Open" = open findings of medium severity and up. Column choices last
  for the window, not across launches.
- **Why popover** explains only; Rename, Merge, Split and Not a system have no op yet.
- **Open questions "(2 docs)"**, code "changed 2 d", "5 code changes since verified", "locked dependencies" and
  "⚠ assum." are left out: no data. Sections without data are omitted (spec rule), except Source of truth.
- **Status column**: shows the stored subsystem status; Planned and Removed never occur until the subsystems engine
  writes them.

## Revisit if
- The store gains a point read of doc scores or a path-prefix file list: drop the snapshot-wide reads.
- A protocol op for `subsystem_overrides` lands: add Rename, Merge, Split and Not a system to the popover.
- `alignment_items` gets a writer and the Alignment screen exists: add Alignment ⌃⌘A.
