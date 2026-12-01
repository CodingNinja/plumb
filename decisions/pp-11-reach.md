# pp-11: a reach field on Today items

Status: built (no tests yet, token-limit mode). Task pp-11 "today-reach", design/product-pages.md section 6.

## Why
The briefing (b2-47) ranked by severity, kind, stack size and recency: a guess, because the daemon sent nothing about
how much depends on an item. design/ideas.today-redesign.md asks for "what's read most, what agents rely on". Reach is
that: one number per item, computed by the daemon, so the handful is what matters most.

## Formula (engines/attention/reach.go; the constants are the single source)
Per document, 1 to 100:

    reach = 1
          + min(40, 8 * log2(1 + inbound))   // distinct other documents that link here (links@1 doc-to-doc edges)
          + 25 if a root document links here  // README, docs index, agent instruction file (refs.Roots)
          + 34 if the document is an agent instruction file (intent agent_instructions: agents load it every session)
    clamped to 100, rounded.

Why these: inbound links are the same signal authority already uses (5 * log2, max 15), here with a wider range so a
document many others point at (7 links: 24, 31 links: 40) clearly outranks a leaf. A root link means a newcomer or an
agent walking from the README reaches it. An agent instruction file is read by every agent session, so it gets the
largest single term; it can reach 100 only when it is also well linked. 1 means "known document, nothing depends on
it", so 0 stays free to mean "unknown" (the Go type has no pointer; omitzero).

## Where it is computed and stored
- During derive, in the attention engine (indexer/derive/eng_attention.go), once per snapshot: one links@1 edge read
  (the same paged read and `inboundLinks`/`islandRoots` helpers authority uses), O(documents + links). Nothing per
  request, per commit or from history. Without a graph store the inputs are zero and reach is the base.
- Stored inside the attention item's payload JSON as `reach` (omitzero). No schema or store change, no migration.
  The engine version went 1 to 2 so existing snapshots re-derive and gain it.
- findings/today.go copies `payload.reach` to `TodayItem.reach` (additive optional integer, 1..100, in
  protocol/plumb.v1/schemas/TodayItem.json; Go, Swift and TypeScript regenerated with `go generate`). It does not
  conflict with sys-map-backend's systems.graph op: only one optional field on one existing type.

## What Today does with it
Swift `BriefingRanker` order: severity, kind weight, reach, stack size, recency. A stack uses its largest reach. An
item with no reach counts 0, so with no reach anywhere the order is exactly the old one (the fallback). Reach sits
after severity and kind on purpose: severity is the finding's own seriousness and conflicts must not drop below
findings for lacking a document; reach decides between items the old guess could not tell apart.

## Not in the formula (and why)
- System centrality ("how central its system is"): subsystem membership is written by a different engine
  (islands/subsystems); reading it from attention needs a DAG dependency and a per-document member lookup. Left as a
  follow-up term; it would be one more additive term in `attention.Reach`.
- Briefing/capsule membership: same reason (separate engines); agent_instructions intent is the cheap proxy.
- Items with no single document (conflict, session receipt, re-attach tie) get no reach.
- "What changed under it" is the existing recency term.

## Cost
Not measured. Expected small (one extra paged read of link edges the authority engine already reads, plus map
lookups); measure on a large repo in the performance pass.

## Owed
Tests: attention.Reach table; payload carries reach; eng_attention fills Inbound/RootLinked from links@1; todayItem
maps payload reach; BriefingRanker order with and without reach; stack uses max reach. Demo daemon (internal/demo)
sends no reach, so demos use the fallback order.
