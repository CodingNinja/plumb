# b2-46: settled updates, backend half (design/plans/settled-updates.md)

## Decisions
1. **Staged L2 publish, in the derive runner, not in SQL.** During an L2 pass the engines' writes of the findings
   family (findings with evidence, suppression matches, fingerprint aliases, attention items) go to an in-memory
   `findingStage` (derive/stage.go) that stands in for `env.Findings`. Engines that read those rows in the same pass
   (suppress, attention) read them back from the stage; every other read (the findings engine's previous run,
   `Previous`) hits the store, which still holds the previous rows. When the pass ends cleanly the runner swaps the
   stage into the store with `FindingStore.UpdateAtomic` (store.AtomicFindingWriter): the existing Replace ops in
   one transaction (`batcher.atomic` never flushes between steps). Why not shadow tables or a generation column:
   the findings readers (overlays, inherited findings, joins on evidence) would all need a second table or a
   filter, and in-pass reads would need a mode; the stage keeps the store and its readers untouched.
2. **A failed engine keeps the previous rows.** A table is swapped only if an engine wrote it in this pass. A pass
   that errors or is cancelled swaps nothing. `BeginL2` no longer deletes findings, evidence links, matches,
   aliases, attention items, overlay_recomputed, topic clusters, components or islands (clearL2 keeps only
   "drop doc_scores of documents the snapshot lost"). Clusters, components and islands are replaced atomically by
   their own engines already.
3. **Side effect (a fix):** because the findings are no longer cleared first, the findings engine's "previous run"
   read now sees the previous findings, so resolved findings, first-seen commits and the diff work as the engine's
   spec says (before, BeginL2 had emptied them).
4. **`findings.settled` {repo_id, snapshot, added, removed, changed}**: counts come from the swap (fingerprint diff
   against the store's `Previous`; changed = severity or evidence hash). The daemon coalesces per repository
   (daemon/settled.go): the first settle after 3 s of quiet goes out at once, later ones inside the window are merged
   per snapshot (counts add up) and go out together when the window ends. Snapshot = view id. The topic snapshot
   lists the snapshots being checked now. A client reads the findings again; the event carries no findings.
5. **`TodaySummary.settling`** = the default snapshot (what Today shows) has its L2 checks running
   (`pipeline.Settling`, `kit.Status.Settling`). It is cleared just before the swap commits so the summary read
   after the swap's feed rows sees "settled" and the new numbers together. The today topic also wakes on the
   `scores/l2` feed row BeginL2 writes, so `settling: true` reaches clients when the checks start.
6. **Scheduler (daemon/scheduler.go).** Per-repository queues already exist (one loop each). The new part decides
   when a repository may queue its next background derive: the repository being viewed
   (`Daemon.SetViewing`, else the one most recently passed to `Daemon.Repo`) is never held back; others wait while
   it has snapshots left (5 s), while the 1-minute load average is above 0.75 per CPU (20 s), and while another
   non-viewed repository's background derive runs (3 s). A held-back repository stays "indexing" and retries by
   timer; a snapshot the user picks (PrioritiseSnapshot) skips the hold. Within a repository the order was already
   ix-02's: default, active worktree, recent picks (P1), then the rest as background jobs. No battery check yet.

## Not done / spec deltas
- Per-document scores (`doc_scores`, lifecycle and authority columns) are still reset by BeginL2 and rewritten by
  their engines in committed chunks: they are not part of the atomic swap. They do not feed the findings list, but a
  score shown on a document can still move while checks run. Staging them needs the same idea for the Scores store.
- No protocol op for "the client is viewing repository X" (it would change the hello op list and the demo
  transcripts). `Daemon.SetViewing` is ready for it; until then the most recently asked repository counts.
- Battery is not checked (macOS needs IOKit); only load.
