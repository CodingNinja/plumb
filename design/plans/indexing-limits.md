# Indexing limits and history depth (concept, lead-114, 2026-11-27)

> **Status: saved for later (PO 2026-11-27).** Not scheduled. Start after the current indexing work (b2-31 snapshot
> policy, ix-02 ordering, lead-84 incremental overlays) has landed and been measured. The open questions below are
> unanswered; the recommendations stand until the PO decides.

PO 2026-11-27: "we need to think about sensible limits to impose on indexing, even if it means we don't import full
history... Maybe we only index the last 2000 commits or something like that by default, and a user can increase in
settings or we can use the 'prioritise' feature... to index more commits."

Builds on design/plans/indexing-scale.md (targets, P1/P3 ordering) and design/plans/daemon-settings.md (per-repo
indexing policy, layered settings with an org-policy layer). Nothing here is scheduled.

## 1. What the PO really needs

Indexing has to be fast, predictable and impossible to hang, on a 2,000-commit repo and a kernel-size one alike,
and the result has to feel complete. When something is left out, Plumb must say so plainly and offer a way to get
it. It must never pass off "not indexed" as "doesn't exist". Users should never have to plan or tune anything. The
award answer is a smart default plus one clear control, and an edge of history that is honest and pleasant to reach.

The measurements change the framing. Telltale has 2,171 commits, and its whole history walk takes about 12 s.
A 2,000-commit limit would have saved almost none of the 35-minute cold index. That time went on deriving all 20
snapshots in full, about 100 s each, and then on every symbol tier deriving all of them again. So there are two
separate problems with two separate fixes:
- **Snapshots × full derive** is the cost on normal repos. It is fixed by b2-31's snapshot policy, lead-84's
  overlays (cost in proportion to the diff) and symbol tiers that stop re-deriving every snapshot.
- **History depth** is the cost only on very large repos (100k to millions of commits). Today it also blocks real
  `d_` document ids, because the id needs each doc's origin commit and so the full walk. A history window fixes
  this, provided doc identity no longer depends on the window.

So the limit we want is a history window that adapts to the repo's size. On most repos it covers everything. It
grows when the user asks, and it never sits on the path to the first screen or the first findings.

## 2. What history buys us, and what a window costs

The key distinction: some features need the **content** of every past version (expensive: blobs, claims, diffs),
while others need only the **outline** of history (which commits added, renamed or deleted a knowledge file, and
when). The outline is cheap even on the kernel, because few commits touch docs and git can limit the walk to those
paths. We keep the full outline and window the content.

| Feature (APP_DESIGN) | Needs full history? | Behaviour with a window |
|---|---|---|
| Doc identity `d_` (origin commit, A4/§9.1.2) | Outline only | Correct, from the full knowledge outline. Until the outline is done, the edge stands in as the origin, like a shallow clone, and the existing `unshallow` re-attachment maps ids later |
| Origins, lineage, renames, "Created 12 Feb 2019" | Outline only | Correct from the outline. Before it lands: "Created before March 2025" |
| Doc age, last changed, freshness `P_age`, plan "no edits for 30 days" | Outline only | Correct. Last-change dates come from the outline, not from the window |
| Timeline (§4.5.12) | Content, for rows and fact deltas | Complete back to the edge, then an end row: "History before 1 March 2025 isn't indexed · Index earlier history" |
| Document History tab | One file's history | Always complete. Beyond the edge it is fetched on demand for that file only (`git log --follow -- path`, P0), so the rows still show and their Change Reports are built when opened |
| Change Report, "View at this commit" | Two versions | Works for any commit git can reach. It is built on demand and cached |
| "Verified at a83f21d", ledger judgments | No | Unaffected. The ledger keeps the commit, and git resolves it |
| Decisions' dates (proposed, accepted, superseded) | Outline only | Correct for decisions in current docs. A decision whose doc was deleted before the edge can't be seen: "Decisions since March 2025" |
| Déjà vu / prior decisions, refutations | Mostly current docs + ledger | Unaffected for current docs. Deleted docs before the edge are missed, and Why? says the search was "within history since March 2025" |
| Deleted-symbol check (b2-05, `missing_reference`) | Content | Searches the window (b2-05 already caps it at 10k commits). Beyond the edge it says "not found in indexed history", never "never existed" |
| Provenance rules (certainty escalation, claim lost evidence, refuted restated) | Content of past revisions | Compared within the window, and Why? names the basis |
| Decay / co-change statistics (§10.11, v1.1) | Recent content | A window is better here: recent behaviour predicts better. Report `n`, and stay silent when `n < 5` (already the rule) |
| Search "Include history" (`fts_history`) | Content | Window only. The toggle reads "Include history since March 2025" |
| Agent sessions, Today, Not yet in main, merge bases | No (git answers ancestry directly) | Unaffected |

Rule that follows: **every result that read history carries its basis** (`since`, `complete`), in the same way
b2-16's `meta.indexing` works, and wording never claims "never" or "first" past the edge.

## 3. Options

| Option | What | Good | Bad |
|---|---|---|---|
| A. Fixed commit count (PO's spitball) | Last 2,000 commits, a setting to raise it | Simple and predictable | Wrong unit for people ("2,000 commits" means nothing to them). 2,000 is a few weeks on a busy repo and everything on a small one. Slides every commit, causing churn. Saves nothing on telltale |
| B. Time window | Last N months, by date | Matches how people think and how the UI speaks ("since March 2025") | Cost varies a lot: 12 months of the kernel is about 80k commits, 12 months of a quiet repo is 50 |
| C. Budget-driven | Index as far back as a CPU/time budget allows, then stop | Cost is bounded by design | The edge is unpredictable and different on every machine and every run. Hard to explain. Hurts determinism |
| D. Adaptive window + full outline + depth on demand (recommended) | Size-aware default window (all history on most repos). Outline of knowledge files over all history. Deeper content when asked, stepwise, newest first | Correct ids, ages and lineage everywhere, with bounded cost on huge repos. The UI speaks dates, the engine bounds counts. One control | Two kinds of history to explain internally (outline vs content). Needs the per-file on-demand path |

C is the right tool for scheduling (when work runs), not for scope (what gets indexed). D keeps that split.

## 4. Recommendation

### 4.1 Default limits

**History (Automatic)**, decided once at first index from the default branch's commit count:
- **Up to 20,000 commits: all history.** This covers telltale, this repo and most team repos. The full walk is
  under 2 min of background work.
- **Larger: the last 12 months, but at least 5,000 and at most 50,000 commits.** Kernel: about 50k commits, roughly
  the last 7 months, about 5 min of background walking.
- **Outline of knowledge files: always all history**, path-limited to the knowledge globs. It is a P3 pass after the
  recent window, cancellable and resumable.

**The edge never slides.** It is set at the first index and only moves further back (when the user deepens). New
commits add to the front. A sliding window would re-derive and drop data on every commit, which breaks the
determinism promise ("same inputs, same findings") and is surprising. The UI shows the edge as a date ("since
14 May 2026"), and the engine stores the edge commit.

**Snapshots** stay as b2-31's policy (recent branches 14 days, at most 8, recently active worktrees, pins, the rest
on demand). One addition: recently active worktrees are capped too (active in the last 7 days, at most 8). With
hundreds of agent worktrees, the eager set then stays near 18 no matter what.

**Files** stay as b2-31's limits (knowledge 5 MB, source 2 MB, skip folders). There is no cap on the number of
knowledge files. Source symbols stay lazy: files that docs link to come first, the rest in P3. Big blobs in history
get no numstat (treated as binary), so 883 MB of jsonl can't stall the walk.

### 4.2 The edge of history (UX)

- **Timeline, end row.** After the last indexed day, a quiet full-width row in the list style, without the warning
  triangle and without sepia: "History before 14 May 2026 isn't indexed yet." with the button **Index earlier
  history** and a secondary "Index all history" in its menu. Clicking it adds one step (12 months, or 50k commits,
  whichever is smaller). The step walks newest first, so rows stream in under the row in seconds. The row then
  becomes progress: "Indexing earlier history · March 2026…". This is GitKraken's and Mail's "load more" made
  honest: you can see where history stops, and one click continues it. Scrolling alone never starts work (no
  surprise CPU spent while you browse).
- **Document History tab: no edge.** A doc's own history is always complete. When the indexed rows run out, Plumb
  asks git for that one file's older commits (P0, streamed, cached). Those rows show a small "not analysed" mark
  until opened, and opening one builds its Change Report on demand. People who look at an old doc's history never
  hit a wall.
- **Created / age lines** before the outline lands: "Created before May 2026". After it lands: the real date. No
  placeholder dashes.
- **Why? sentences** on history-based findings: "Checked against history since 14 May 2026." Only on repos that
  have an edge. Full-history repos say nothing extra.
- **Search** "Include history" toggle label carries the date when there is an edge.
- **Shallow clones** use the same row with git's boundary and the existing [How to fetch full history], because a
  window is just a shallow boundary Plumb chose. One concept, one look, one code path.

### 4.3 Deepening on demand (where the buttons live)

1. Timeline end row: **Index earlier history** (one step) / Index all history.
2. Document History tab: automatic for that file, no button needed.
3. Indexing activity popover (b2-22): a stage "Earlier history" with count and date reached, plus **Pause** /
   Resume (Photos' library "Pause" model). Window > Indexing Activity ⌥⌘L.
4. Settings > Repositories > History (4.5).
5. Scope menu > "Pick a commit or tag…" works for any commit, even past the edge. It is a snapshot of a tree and
   needs no history (b2-31 on-demand = P1 when picked).

This is the Prioritise idea in the one place it has a real queue. b2-16 found no per-document queue in the derive
passes, but history has a natural one: the user's step goes to the front, newest first.

### 4.4 Background rules

- Order (ix-02 lanes): P1 tip, default branch, active worktree; there is no history on this path, and docs get ids
  from the outline or the provisional edge. P2 other snapshots per policy. P3 in this order: (a) last 30 days of
  history (Timeline and Today come alive), (b) the knowledge outline (ids, ages, lineage), (c) the rest of the
  window, (d) steps the user asked for. A click puts the first slice of its step at P0.
- P3 runs as the spec says: utility QoS, fewer workers while the user is active, paused in Low Power Mode and under
  thermal `.serious`. Also: paused on battery below 20%, resumed on power.
- **Automatic never goes past the window on its own.** It doesn't do so overnight either. Disk and CPU stay
  predictable, and on a kernel-size repo full history is hours and gigabytes. Small repos are already complete.
- **Never hung.** Every walk streams with a persisted cursor (the oldest commit reached per ref) and checkpoints
  every 500 commits or 1 s. Pause, stop and quit take effect at the next checkpoint (≤ 1 s), and the next launch
  resumes from the cursor. Each git call has a no-progress deadline (a hang is a real failure). When it fires, the
  popover says "Stopped at March 2025 · Resume", never an endless bar.
- No up-front rev-list of every commit id (today's walker does one, and its memory grows with the commit count).

### 4.5 Settings (Repositories pane, "What Plumb indexes" section)

One row, a pop-up button, with one line of plain status under it:

| Row | Values | Default |
|---|---|---|
| History | Automatic · Last 6 months · Last year · Last 2 years · All history | Automatic |
| (status line) | "All 2,171 commits" · "Since 14 May 2026 · 48,210 of 1,284,000 commits · Index all history" | |

- Choosing a shorter window never deletes data. It stops future deepening, and "Rebuild index" applies a smaller
  window. This avoids the destructive surprise of a menu that deletes things.
- Choosing a longer one starts a background step at once ("Plumb will index earlier history in the background").
- Service keys (one Go schema, seam 32): `history.depth` = `auto | months:N | all`. Hidden policy-only keys:
  `history.max_commits` and `history.allow_full`. An org can cap depth for cost or privacy. The row then shows
  "Set by your organisation" and the Timeline button disappears, with a line saying why. A hosted service uses the
  same keys.
- Snapshot rows stay b2-31's (Worktrees, Branches, Pinned, Everything else). No commit-count field, no CPU-budget
  slider.

## 5. Targets (warn-only, ix-05's benchmark adds the history stages)

| Stage | Telltale (2,171 commits) | Kernel-size (~1.3M commits) |
|---|---|---|
| First screen | ≤ 3 s (today 1.3 s) | ≤ 5 s |
| Default + active worktree findings | ≤ 2 min | ≤ 10 min, independent of history |
| Timeline shows the last 30 days | ≤ 30 s after first screen | ≤ 60 s |
| Window complete (P3, idle machine) | all history ≤ 30 s (today ~12 s) | 50k commits ≤ 10 min |
| Knowledge outline complete (real ids, ages) | ≤ 30 s | ≤ 10 min |
| Deepen one step: first rows / step done | n/a (complete) | ≤ 2 s / ≤ 15 min |
| One doc's full history on demand | ≤ 1 s | ≤ 3 s first rows (streamed) |
| Pause / stop takes effect | ≤ 1 s | ≤ 1 s |
| Peak RSS during history work | ≤ 600 MB | ≤ 1 GB, flat in commit count |
| History rows on disk | small | ≤ 1 GB for the default window |

Plus a deadline (a real failure, not a warning): no stage goes 60 s without progress while it is running.

## 6. Open questions for the PO (answered 2026-11-28)

All five are answered with the recommendations below, in decisions/fp-40a-indexing-limits.md (fp-40a). The
settings exist: `index.history` (auto · 182 · 365 · 730 days · all), `index.history_edge` (reserved, `fixed`) and the
worktree cap `index.worktree_recent_days` / `index.worktree_recent_max` (7, 8).

1. **Automatic thresholds:** all history up to 20,000 commits, otherwise 12 months clamped to 5k-50k commits?
   *Recommend yes.* Almost everyone gets complete history and never sees an edge, and only giant repos get a window.
2. **Should Plumb deepen on its own when the Mac is idle and on power?** *Recommend no.* Predictable disk and CPU
   beat silent growth, and anyone who wants everything picks "All history" once. The cheap outline still covers ids
   and ages fully.
3. **Timeline edge: button or infinite scroll?** *Recommend the button row.* Scrolling shouldn't quietly spend minutes
   of CPU. The row is honest about the edge, and one click continues.
4. **Fixed edge, not sliding?** *Recommend fixed* (grows only). It keeps findings deterministic and causes no churn on
   every commit. The cost is slow disk growth, which is tiny.
5. **Org policy may cap history depth** (hosted and enterprise, also for privacy)? *Recommend yes,* reserved now in the
   policy layer, shown locked, no UI change later.

## 7. What it might take

- **Walker:** streams newest first with a stop condition (date or count) and a persisted per-ref cursor. No
  up-front rev-list. Big blobs treated as binary.
- **Knowledge outline pass:** one path-limited `git log` with renames and add/delete status over the knowledge
  globs, full history. It uses changed-path Bloom filters when the repo already has them (Plumb never writes
  commit-graphs, per its git "Never" list). It feeds doc origins, which separates `d_` ids from the full walk and
  unblocks ix-04.
- **Edge record:** in index meta, `history_edge {commit, date, complete}` per repo, carried in generation meta so
  that L1 stays reproducible. `ResultMeta.history {since, complete}` on ops that read history, next to
  `meta.indexing`.
- **Identity:** before the outline lands, the edge acts as a shallow boundary. Re-attachment gets a reason
  `history_deepened` (or reuses `unshallow`). The `shallowThenUnshallow` entropy scenario gets a window twin.
- **Ops:** `history.deepen {repo_id, to: step | date | all}` (write, idempotent; first slice P0, rest P3) and
  `history.status`, plus pause/resume on the index activity model. `documents.history` falls back to live git for
  that one file past the edge, cached.
- **Rules:** history-reading engines record their basis. Why? copy and "not found in indexed history" wording.
- **UI:** Timeline end row, History tab "not analysed" rows, activity stage "Earlier history" with Pause, the
  Repositories "History" row with its status line, and locked state from policy.
- **Snapshot policy:** worktree cap (7 days, 8) added to b2-31's schema.
- **Benchmark:** ix-05 adds a kernel-size public repo and the history stages above.
