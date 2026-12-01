# m3b-09: documents pass shape (indexer/docs)

## Context
The pass turns the index (commits, commit_files, snapshots, overlay rows) into document rows through the lineage,
docid and attribution engines. The card asks for an incremental mode that gives a cold run's rows, but the store has
no column for "the tip the docs pass last processed", and its writers replace whole sets (documents, bursts, snapshot
documents, edges) while revisions are only upserted.

## Decision
- **Incremental state lives in the Pass.** Like gitingest's Ingester, a Pass remembers what its last successful run
  computed (tip, chain, default ancestry, rows). A run is incremental when that tip is a first-parent ancestor of the
  default tip (walk at most 5,000 commits back), the default snapshot key, the shallow flag and the lineage mode are
  unchanged. Otherwise (first run of a process, rewrite, force-push, unshallow, new default branch, failed write) it
  recomputes from scratch. Incremental reads only the appended commits' files; the engines always run over the whole
  chain (pure and fast: docid 30k commits about 0.2 s), so both modes give the same rows by construction.
- **Writes are diffed against the last run.** Only documents/bursts/edges sets that changed are replaced, only new or
  changed revisions are put, only snapshots whose rows changed are rewritten. An unchanged rerun writes nothing (no
  feed rows).
- **Stale revisions.** PutRevisions cannot delete. A document that keeps its uid but loses a revision (a rewrite) is
  first left out of a ReplaceDocuments (which deletes it with its revisions and memberships) and then written again,
  in the same Update; that run then writes everything. A recompute finds such documents by reading the stored
  revisions of every stored document that survives.
- **Shallow boundary** = the oldest commit of the walked chain when repositories.is_shallow; a missing parent in a
  non-shallow index is an error.
- **Snapshots.** Only branch and worktree snapshots that overlay the default snapshot are used (overlays are one level
  deep). Committed changes = HEAD files vs default tip files (both from replaying the chain's knowledge changes plus
  the overlay rows); HEAD of a worktree is the default tip, else the branch snapshot with the same tip, else the
  overlay's clean rows. Uncommitted = worktree files vs HEAD. Each layer goes through lineage once so a moved
  document becomes an R. LastChanged and FirstOwnCommit come from `tip ^default --first-parent` (own commits walked
  until a commit reachable from the default tip).
- **Signals** are asked only for blobs that can pair: an add with a delete within 2 commits, or the reverse. lineage
  would otherwise ask for every unpaired add in history, and each answer may extract a historical blob.
- **Snapshot documents need a stored content** (content_id NOT NULL): members whose blob the content pass has not
  stored are left out (logged) and appear on a later run.
- **adapter_id** comes from a `Deps.AdapterFor(path)` (the pipeline backs it with the adapter registry), from the
  document's current path. Not on the card's Deps list; the documents table requires it.
- **Edges.** docid's default-chain Derived pairs become DERIVED_FROM, tier direct, confidence 1. RENAMED_FROM is not
  written: a rename keeps the uid, so there is no second document to point at. Snapshot copies have no edge (the
  store keeps the default snapshot's lineage only).
- **Bursts** are over d_ documents with an agent, members (uid, origin commit); branch = the default snapshot's ref.
- **No Diff dependency**: commit_files are already first-parent diffs for merges (decisions/m3b-04-merges.md).
- **Paths over MaxDocumentPaths**: the newest 1,000 are kept (logged) rather than failing the whole write.

## Why
Keeps the pass SQL- and git-free (S27), the store contracts unchanged, and makes invariant #7 hold structurally:
incremental differs from cold only in what it reads and what it skips writing, never in what it computes.

## Known limit: branch bursts
Bursts are computed only over d_ documents of the default first-parent chain. A document created on a non-default branch has no origin commit or added revision, so it cannot join a burst until merged; bursts are then labelled with the default branch. §10.2 says '>= 3 knowledge docs created within 30 min on one branch'. Fixing it needs store support (a burst member keyed by the branch's first own commit); left to the lead.

## Revisit if
Process restarts on very large repositories make the cold recompute (one paged read of all commits, the files of
knowledge commits, the stored revisions of every document) too slow: persist the processed tip and the chain digest
in the index. Or a store method can delete single revisions (then drop the remove-and-rewrite step).

## Review follow-ups (rewrite in a shallow index, moved boundary)

- An incremental walk back from the new tip that meets a commit the index does not hold (a shallow boundary's parent)
  means the old tip is not an ancestor: the pass recomputes from scratch instead of failing.
- With a shallow index the pass also checks, on every incremental run, that the first parent of the oldest chain
  commit is still absent from the index (one Index.Commit lookup). If it is stored now (a deepen or shallow-since
  fetch was ingested) the reused chain would stop short of a from-scratch run, so the pass drops its state and
  recomputes (invariant #7). Not covered by a test: gitingest does not ingest a deepen incrementally yet (m3b-18).
- Open for the lead: branch bursts (spec 10.2 ">= 3 docs created within 30 min on one branch") need store support,
  because bursts exist only for d_ documents on the default chain.
