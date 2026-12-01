# lead-77: overlays inherit link resolutions from the default snapshot

## Context
§10.2: "Findings, scores and relationships computed fully for Default and the active Worktree; incrementally for
overlay paths elsewhere (inherited by fingerprint)", lookups being one `UNION ALL … NOT EXISTS` (depth ≤ 1). On the
PO's telltale (152 snapshots) every snapshot carried a full copy of derived rows. What was there before this task:

- The links pass (m3b-10) already had an `Overlay()` scope (own documents plus documents linking to an own path),
  and the pipeline (m3b-23) already used it for every overlay except the active worktree. But it stored every
  resolution it computed, equal to the base's or not, and on telltale the overlays are large (stale worktrees of
  merged branches differ from the default tip in 10-93 of 196 documents), so the inbound sources covered nearly every
  document: near-full copies.
- `store.LinkResolutionReader` reads only a snapshot's own rows ("nothing is inherited from its base here"). The
  service's render path fell back to the base by hand; the derive engines (refs, integrity, validity, freshness,
  lifecycle, the dirty set) and the service's connections did not. So in a non-active overlay every document outside
  the overlay scope had no links for derive: findings there differed from a full computation (a latent bug).
- Derive (m4-06) has no overlay notion at all: every engine computes and stores the whole snapshot (decision
  m4-06-runner left "Default vs overlay" to the pipeline, which runs every snapshot in Full or Dirty mode).
- "Active worktree" already exists: `pipeline.Deps.ActiveWorktree` (the worktree the user has open; "" = the main
  worktree, `Facts.WorktreeRoot`). Used as is.

## Decision
- **Storage:** in an overlay outside the Full scope, the links pass stores a content's resolutions only when they
  differ from the base's resolutions of the same content; equal ones are not stored (and removed if stored before).
  The default snapshot and the active worktree keep full rows (Full scope, unchanged).
- **Which contents are resolved:** `Overlay()` resolves own documents plus inbound sources only when every own row
  edits a knowledge file in place (same path in the base, still a knowledge file, the base's old content not shown
  elsewhere, no ignored-on-disk files). Otherwise (a path added, removed or renamed; a code, manifest or ignored file)
  it resolves every document in memory and still stores only what differs: case folding, base names, stems, path
  suffixes, symbols and commands can move a link written anywhere, so only a full resolve is exact there. Resolving
  is cheap (in-memory oracle, two reads per content); rows were the cost.
- **Reading:** `recindex.EffectiveLinkResolutions` (`LinkResolutions.Effective()`) implements
  `store.LinkResolutionReader` through the overlay: a content's rows are the overlay's own when it holds any, else the
  base's; lists and `InboundSources` are `UNION ALL` of the overlay's rows and the base's rows of contents the overlay
  shows and does not hold (`NOT EXISTS`). "Shows" is the links pass's own set, the overlay's effective knowledge
  files (snapshot_files), not snapshot_documents: invariant 7 found an overlay whose snapshot_documents list a
  document at a path the overlay tombstones, and inheriting the base's rows for it made a stale edge that a dirty
  run never revisits. Every link has a resolution, so "holds any" is exact.
  Derive's Env.Links and the daemon's service readers use it; the links pass keeps the raw reader (it must see what
  it wrote). A depth-2 overlay fails with `store.ErrOverlayDepth`.
- **Not changed:** derive engines, rule logic, finding semantics, snapshot selection, the schema.

## Why
Rows proportional to the difference, while what any reader sees equals a full computation by construction (a row is
absent only when it would equal the inherited one). Tested against a pipeline that stores every snapshot in full
(`pipeline.StoreAllResolutions`): resolutions, relationships, evidence and findings dump identically.

## Findings inheritance (migration 0006_overlay_recomputed, PO-approved)
- ReplaceFindings replaces a snapshot's whole set, so on an overlay the store groups the new set and the base's by
  subject and keeps a subject's findings only when they differ from the base's (stored form: every column bound
  and every evidence row in order, compared as canonical values; a false "differs" costs a row, never correctness).
  Those subjects go to `overlay_recomputed(snapshot_id, subject_kind, subject_id)`; a subject the base has and the
  overlay does not is recomputed with no findings, which hides the base's.
- Readers use `effectiveFindings`: own rows UNION ALL base rows whose subject is not recomputed and whose fingerprint
  the overlay does not hold, only while the overlay holds the inherit marker ('+','+'), written by ReplaceFindings and
  removed by BeginL2 and every replace. So an overlay never written, or cleared by BeginL2, shows only its own rows
  like a full snapshot (the findings engine reads the "previous" set right after BeginL2). The dump's findings
  summary and the feed hash read the same effective set, so neither depends on what an overlay stores.
- Keyed by subject rather than by hidden fingerprint because the lead's proposal (overlay_recomputed) fits: a
  subject's findings change together, and the approved name and shape were kept.
- Relationships and doc_scores are not inherited yet (see handoffs/lead-77.md).

## Revisit if
The link resolution of a content stops being a function of the snapshot tree, facts and symbols (then the "equal to
the base" test must include the new input), or overlays get a base other than the default (depth stays 1).
