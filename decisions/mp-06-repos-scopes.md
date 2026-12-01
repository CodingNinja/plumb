# mp-06: repos and scopes ops, topics, absent forms

**Context.** repos.list, repos.summary, scopes.list, repos.setWatching, repos.reconcile and the topics repos,
repos.summary and index.progress must be answered from the index and the runtime status while the engines do not exist.

**Decision.**
- Row and summary fields: state from the runtime status (idle with no default snapshot is `empty`, a snapshot that is
  not ready is `stale`, failed is `stale`, offline is `missing`); health is `paused` / `lost_access` when the runtime
  knows, else `unknown`; `needs_you_count` 0 named in `not_computed`; every Sidebar count except `documents` and every
  menu-bar count except `documents` named in `not_computed`; companion_connected false; no live_session, top_item,
  quiet_start (engine/M8/M10). A registered `kit.SummaryCounter` fills what it counts and removes those names from the
  object's `NotComputed` (contract written in the package doc).
- `documents` is the number of documents of the scope's snapshot (paged `SnapshotDocuments`).
- scopes.list: the default snapshot first (label = default branch), then branches and linked worktrees (`kit.ScopeOf`;
  the active worktree's snapshot is not a row: it is `working_tree_dirty`, the sum of its added, modified and missing
  documents against the default). `not_in_main.docs` = added + modified + missing documents (DivergenceCounts);
  conflicts and findings are named in `not_in_main.not_computed`. A merged branch, or a scope that does not differ,
  has no `not_in_main`; a worktree with uncommitted documents has one even when its branch is merged. A worktree's
  scope name is its path (as `ScopeOf` reports it), its label the folder name. No agent badge until M8.
- repos.setWatching without repo_id acts on every online repository and joins the errors; offline repositories are
  skipped (named: repo_missing). After a change the op publishes `repo.updated.v1` on topic `repos` (key = repo id),
  because pausing is not a runtime job and so has no event of its own.
- Topics are driven by the runtime's events (`index.progress`, `index.idle`, and those repo updates); repos.summary also
  wakes on the repository's index feed and sends a whole summary only when it differs from the last one sent. Cursors
  are counters ("e<N>"): the topics keep no history, a resubscribe gets the current snapshot.
- Topic sources get only the Runtime, so they find the registered SummaryCounters through the catalogue an op of this
  package last ran in (`bind`); until the first op call a topic has no counters.

**Why.** Honest absence (mp-02), no new interfaces in kit/daemon, lean v1.

**Revisit if** kit gains a build hook that hands a Topic its catalogue (drop `bind`), or the Runtime exposes the
ledger change feed (then `repos` can send `repo.added.v1` / `repo.removed.v1`; today a repository added after a
subscription is not announced, because nothing in kit.Runtime reaches the ledger feed).
