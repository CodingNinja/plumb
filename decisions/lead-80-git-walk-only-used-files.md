# lead-80: line counts only for the file kinds the index uses

## Context
The cold walk ran `git log --raw --numstat -M50%`: git diffed the content of every changed file in every commit. The
result was thrown away: `reposource.Commits` yields `repo.Commit` only, and `gitingest.commitFiles` rebuilds each
commit's files with `Diff` (`diff-tree --raw`, no counts). That is why `commit_files.lines_added` was NULL on all
~21k rows of the PO's telltale index (and `revisions.lines_added` on all 1,334). Consumers that read the counts:
`indexer/docs` (revisions of knowledge files), `indexer/derive/eng_freshness` (file drift of any dependency kind:
source, test, config, manifest, knowledge), `engines/attention`. They got nil everywhere (drift fell back to unsized).

## Decision
1. The walk is `--raw -M50%` (no `--numstat`). Entry.Files carries no counts.
2. New `history.LineCounter` (reposource `LineCounts`, found by `gitingest` through an optional interface): for a
   batch of up to 500 commits, one `git log --no-walk=unsorted -z --numstat -M50% --diff-merges=first-parent <oids>`.
   Files the index keeps no counts for are given `-diff` by an attributes file that git reads from its standard
   input (`-c core.attributesFile=/dev/stdin`): nothing is written to disk (the repowrite analyzer allows file writes
   only in store, spool and datadir, and rule 5 forbids the repository). git then reports them `-\t-` without
   diffing their content. Also
   `-c core.bigFileThreshold=2097152` (2 MiB, the adapters' SourceOnlyThreshold): a bigger blob of a used kind is
   counted as binary without being read. In a partial clone nothing is counted.
3. Which kinds: `gitingest.countsLines`: knowledge, source, test, config, manifest. Asset and other are listed (path,
   status, blobs from the walk/Diff) with nil counts. The skip list is built from the classifier itself
   (`gitingest.Classify`), so the two cannot disagree. A git-attributes pattern list derived from the classifier was
   not possible: the adapters match by Go predicates (test paths, ADR directories, agent conventions, manifest base
   names, sniffing), not globs.
4. `runner`: `Invocation.Config` adds `-c key=value`, only for `core.bigFileThreshold` (digits) and
   `core.attributesFile` (absolute path); anything else is `ErrNotAllowed`.
5. **No second diff per commit.** `gitingest.commitFiles` ran one `git diff-tree` per commit after the walk had
   already read the same changes (`git log --raw -M50%`). `repo.Commit` now carries `Files` and `FilesKnown` (core/repo,
   granted by the lead); `reposource.Commits` fills them from the walk's Entry.Files, and `gitingest.fillFiles` uses
   them. A source that does not set FilesKnown (plain folders, fakes) still gets one `Diff` per commit. One git
   process and one diff per commit in total, which matters for a repo like the Linux kernel (1.3M commits). Batching
   diff-tree with `--stdin` was built first (1.1 s vs 30 s on telltale) and dropped for this: it would still diff
   every commit twice. `Diff` stays for snapshots/overlays (arbitrary base/tip pairs, not history). Tested:
   `TestWalkFilesEqualPerCommitDiff` compares the walk's files with `Diff(first parent, commit)` on a fixture with a
   root commit, a rename with edits, a merge (first parent), a deletion, an empty commit and a mode change, in
   normal and tree-only mode.

## Why (measured on ~/www/telltale, 2,170 commits reachable from branches/remotes/tags, git 2.40.1, load 7-16)
- old walk command `log --raw --numstat -M50%`: 5.2-5.5 s; new walk `log --raw -M50%`: 0.3 s.
- line counts for the used kinds (19,604 of 21,633 changes): 6.1 s through LineCounter; 5.3-5.9 s is what git needs
  for the same numstat with no restriction. A positive or an exclusion pathspec made it slower (8-10 s: git matches
  every tree entry against the list), so the skip list is an attributes file (5.9 s, same as unrestricted).
- Only 9% of telltale's changes are of unused kinds, and the huge `runs/*.jsonl` blobs (33 over 5 MB) are NOT
  reachable from branches, remotes or tags (they sit in refs/codex/* and refs/backup, which the walk ignores), so on
  this repo the saving is small; the cost is generated source (`*.py`, 3 s of the 5 s). The change matters for repos
  whose branches hold large unused files, and it makes the counts real.
- The dominant cold-walk cost on telltale was not numstat: the per-commit `git diff-tree` took 25-35 s for 2,170
  commits (load 20-120). Full `Ingest` (history, snapshot, worktrees) of telltale with the change: 12.8 s at load
  about 125 (a saturated machine; information only). The removed per-commit pass measured 30.4 s in the same run.
  The old whole history phase was therefore about walk 5.5 s + per-commit pass 25-35 s with counts never stored; it
  is now walk 0.3-1 s + counts about 6 s (11 s at load 100) + no per-commit pass.

## Notes
- A repo `.gitattributes` beats core.attributesFile: a file it marks `-diff`/`binary` is uncounted (fine); one it
  marks `diff` is counted even if we skip it (harmless, rare). Renames: `-M50%` still pairs inexact renames by
  reading both blobs whatever `-diff` says; only add/delete pairs of similar size are read. Markdown renames are
  detected and counted against the old file (tested).
- Existing indexes keep their NULL counts until their commits are re-ingested.
- Spec: APP_DESIGN §10.2 HistoryWalker row says `git log --raw --numstat`; it should say `--raw` plus the batched
  `diff-tree --numstat` for used kinds. For the lead/PO to approve; not edited.

## For the lead (no code)
For very large repos the source-kind line counts could be limited to a recent window (freshness only needs changes
since a doc was verified; knowledge-file counts for revisions are cheap and stay complete). Counting is the remaining
cost: about 6 s for 2,170 commits of telltale, so a kernel-sized history is where a window would pay off.
Mid-task I wrongly wrote that `-c core.attributesFile` pointed at a scratch temp file; the final form reads stdin.

## Revisit if
Drift needs counts for `other` files (then add the kind to `countsLines`), or the 2 MiB threshold hides a file that
documents depend on.
