# lead-86: live first scan (provisional documents, batched swap, unchecked symbol links)

## Context
mp-23 published the first scan in stages but left three deviations (decisions/mp-23-progressive-first-scan.md): the
Documents list filled in only when the documents pass ended (full extraction first, then a pass that reads history),
stage 2 stored symbol links as `missing_symbol` before any source symbol existed, and the first source tier was seeded
by path links only. On ~/www/telltale (2,159 commits, 196 markdown files) the first publish came after about 80 s, and
the cold index then failed at derive (see "Source gate"). PO scale rule: millions of commits, hundreds of worktrees:
stage 1 must not depend on history length and never does per-commit work.

## Decision
1. **Stage 1a, provisional documents** (`content.Pass.Preview`, `docs.Pass.ProvisionalKey/WriteProvisional`, the
   pipeline's `provisionalStage`). When the index holds no document yet and the default snapshot is a git snapshot with
   a tip, the first scan streams the default snapshot's committed knowledge files, reads the first 4 KB of each blob
   (a pool of workers, bounded by the number of knowledge files, no history), takes the title the full extraction
   would take (front matter title, first level-1 heading, else the file name: `content.PreviewTitle`), stores a
   provisional content row, and writes one provisional document per file: uid `p_` (core.ProvisionalDocUID, the scheme
   mp-20 uses for files git does not track; no new id scheme), origin path = the path, no revisions, no path rows.
   It publishes about every 500 rows or 1 s, then as the set doubles (the store replaces a document set as a whole, so
   writing it each 500 rows would be quadratic). `documents.list` (paged by path) and the titles are available at
   the first publish.
2. **The swap is in place.** The knowledge contents are extracted in full next (the provisional rows have the adapter
   id `provisional`, which no adapter has, so the content pass finds them stale and replaces them: same content id).
   The documents pass then writes the real documents (`d_` uids from history) over them: documents, revisions and
   bursts first (invisible to the list), then the default snapshot's rows in batches (500, 1000, 2000, ...), each
   followed by a publish, each batch upserting real rows over their provisional rows (the store displaces the row at
   the same path) and keeping the other provisional rows, then the whole set, which sweeps what the real documents do
   not have. The list therefore holds the same paths in the same order at every step (stable sort key: the path, the
   key the store already pages by); only the uid of a row changes from `p_` to `d_`. Test:
   `TestProvisionalDocumentsAreReplacedInPlace`.
3. **Symbol links wait.** While source tiers are not all indexed, a symbol mention that matches no symbol is stored as
   `external_unchecked` (`links.Deps.SymbolsPending`), the status the render service already gives a link that has no
   stored resolution ("not checked"); the protocol has no pending status and `ok_not_checked_out` would say "in the
   tree but not on disk". Integrity skips symbol mentions that are not `missing_symbol` and freshness skips
   `external_*` links, so no finding and no missing dependency follow. The links pass of the last tier resolves them
   for real (a tier's links pass runs in full, so the changed status is rewritten). Path links are unaffected.
4. **Source gate (bug fix, not in the card).** On a real repository the progressive cold index failed at stage 2 L1
   (`decisions: write contents: not found: content ...`): the decisions engine scans every source file of the snapshot
   for comment decisions and writes rows that name the file's content, which exists only once its tier ran. derive now
   sees the not-yet-indexed source files as unavailable (`srcGate` in pipeline/derive.go, from
   `symbolPlan.indexedMatch`); each tier derives again with its files.
5. **Seeding the first symbol tier from symbol mentions: not built.** It needs the symbol index to know the mentioned
   symbol, and on a cold index no source file has been extracted when the tiers are planned (a re-plan after the first
   tier is possible, but the files that tier does not hold stay unknown). A name-to-file-name heuristic would be a
   guess, not "the symbol index knows it". Path links still seed tier one.

## Why
- Stage 1 as the card says (streamed list, titles from 4 KB, search-ready) without writing a content row that
  contradicts the full one: the provisional row has its own adapter id and a byte size of 0, so the exact-search
  projection (which projects a content only when its size matches the blob) leaves it alone until the full extraction.
  Consequence: `knowledge.search` does not find a document by title before the full extraction of that document
  landed; `documents.list` does.
- p_ rather than waiting for d_: a d_ uid names the commit that added the file, which is per-commit work.

## Revisit if
- History is still read before stage 1 (see handoff, Needs): gitingest walks every commit before the default snapshot is
  written, so the first publish on a repository with millions of commits still waits for that walk.
- A client keeps the p_ uid of an open document: the swap changes the uid; make the reader re-resolve by path.
