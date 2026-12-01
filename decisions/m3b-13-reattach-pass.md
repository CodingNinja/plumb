# m3b-13: how the re-attachment pass reads the index and the ledger

## Context
reattach@1 (m3b-11) is pure. The pass feeds it from the index and the ledger and writes its aliases (§9.1.2).

## Decision
- **Binding.** `Deps{RepoID, Org, Index, Docs, Content, Ledger, Now, Logger}`; the index stores belong to RepoID, so
  `Run(ctx, asOf)` has no repo argument (the pipeline wiring, m3b-24, passes Deps once). `Org` is needed by the
  ledger's `UpdateAliases`.
- **Unmatched** = anchored doc ids that are in no document row (any snapshot) and not already an alias. All of a
  doc's anchors go to the engine (the reason rule reads them). A rerun therefore finds the new aliases and writes
  nothing.
- **Ledger read.** Anchors and aliases come from paged reads of the ledger (`Anchors`, `Aliases`): the
  `DocIdentityLedger` interface has no multi-read transaction, so "one snapshot" is two consecutive reads. A
  concurrent judgment write between them at worst leaves its anchor for the next run (every L2 pass runs the
  engine again) and `UpdateAliases` refuses a cycle, so nothing wrong can be written.
- **Revisions are limited to the anchored blobs** (`RevisionsWithContent` per distinct anchored oid, live documents
  only): every engine rule reads only anchored blobs on a live document's revisions, so other revisions cannot
  change a result and are not loaded.
- **Flags.** `FirstParent`: on the first-parent line from the default snapshot's tip. `Reachable`: reachable from
  that tip over all parents. Both come from the index's reachable commits (`Commits`); a commit the index lacks
  (a shallow boundary, an unreachable commit) ends a line and is neither.
- **Live content facts** come from the contents row of the document's blob: `normalized_sha256` and
  `store.AnchorPrefix(minhash)`. No contents row or no signature gives "" and an all-zero signature (no evidence,
  as m3b-11 requires).
- **Renames** come from `RenameSuccessor` of every anchor path of an unmatched doc.
- **Only the ledger is written**, in one `UpdateAliases` unit (none if there is nothing to attach). Ties and
  orphans are returned, never written; attention items arrive in M5.
- **CaptureAnchors(ctx, uids...)** is a method of the pass (it holds the stores): the anchor is the default
  snapshot's current path, blob, `normalized_sha256` and `AnchorPrefix`. Content not yet extracted is an error
  (an anchor needs a hash); a signature-less content gets 16 zeros. All anchors of one call share `Now()`.

## Compatibility check (m3a-12 landed, a615dba)
For all 82 anchors of the six entropy-small ledger seeds, `git cat-file blob <content_oid>` from the fixture repos
run through `fingerprint.ForDocument` gives the seed's `normalized_sha256` and the seed's 16 `minhash_sig` values
(`Anchor` = high 32 bits of the first 16 values). No mismatch. The check was a throwaway test (the fixtures are
gitignored); m3b-25 owns the permanent one.

## Revisit if
The ledger gains a read transaction (then read anchors and aliases in one), or revisions of unanchored blobs become
evidence for a rule.
