# b2-31: service settings (daemon-owned, layered) and the snapshot policy

Date 2026-11-27. Spec: design/plans/daemon-settings.md, seam 32, design/plans/indexing-scale.md (open choice).

## Schema (one Go schema: backend/internal/core/settings)
| Key | Scope | Kind | Values / range | Default | Re-index |
|---|---|---|---|---|---|
| index.worktrees | repo | enum | all, recent, current, none | recent (option B) | yes |
| index.branches | repo | enum | all, recent, default | recent | yes |
| index.recent_days | repo | int | 1..365 | 14 | yes |
| index.recent_max | repo | int | 1..200 | 8 | yes |
| index.pinned | repo | string_list | ≤200 | [] | yes |
| index.others | repo | enum | on_demand, never | on_demand | no |
| files.skip_folders | repo | string_list (gitignore patterns) | ≤200 | node_modules, .build, DerivedData, build, dist, target, .venv, Pods, vendor | yes (deep) |
| files.max_knowledge_mb | repo | int | 1..64 | 5 | yes (deep) |
| files.max_source_mb | repo | int | 1..64 | 2 | yes (deep) |
| service.check_interval_min | service | int | 1..1440 | 10 | no (live) |
| service.log_level | service | enum | debug, info, warn, error | info | no (live) |

settings.schema is generated from this table at run time (svc settings.SchemaResult); the app never hardcodes defaults.

## Layers and where they are stored
defaults < user < environment (`PLUMB_SETTING_<KEY>`, '.'→'_', upper case) < flags (`plumbd -setting key=value`,
repeatable) < policy (`<data>/policy.json`, `{"service":{…},"repo":{…}}`, read on every resolve, never written by Plumb).
Environment, flag and policy values lock the key (the app shows "Set by your organisation" for policy, "Set when Plumb
was started" for environment/flag). A stored value that no longer validates is ignored (the layer below wins).
- Service user layer: `<data>/settings.json` (`{"version":1,"service":{…}}`), written atomically by internal/datadir.
- Repository user layer: the ledger's `repositories.settings` JSON column, key `values`, next to `watching_paused`:
  that column is the existing home of per-repository preferences (JudgmentTx.SetRepositoryWatching), so
  `JudgmentTx.SetRepositorySettings` follows it (human only, a change-feed row like watching).
- `if_revision` is a digest of the user layer (core/settings.Revision); a stale one is `conflict`.

## Protocol (plumb.v1, additive)
settings.schema, settings.get {scope, repo_id?}, settings.update {scope, repo_id?, changes, if_revision?} (human only,
repo:maintain; answers `reindex` keys and `job_id`), topic `settings.changed` (snapshot: service settings; event
`settings.updated.v1` with a whole SettingsState), scopes.index {scope} ("Index now"), repos.remove {repo_id}
(repo:admin, human only), repos.reconcile gains `kind` deep|fast (Rebuild index / Check for changes now).
ScopeRow.state gains `not_indexed` and ScopeRow.indexable. Values travel as SettingData {kind, bool|int|string|strings}
because the generator has no free-form JSON type. The result type is `SettingsState` (not SettingsView: that name is
the Mac app's Settings window).

## Snapshot policy (resolves the open choice in indexing-scale.md: option B by default)
One choke point: indexer/snapshots Builder.Sync asks `Deps.Policy` at the start of every run (pipeline.Deps.Policy,
daemon RepoRuntime.policy). It decides the worktrees (includedWorktrees) and the branches (selectBranches) before any
per-snapshot git work, so a left-out snapshot costs nothing; a worktree that had a snapshot loses it (leaveOut).
- Worktrees: all; recent = the open/main checkout plus worktrees whose HEAD commit (index lookup, no git process) or
  last live job (MarkActive) is within recent_days, newest first, at most recent_max; current = the open/main checkout
  only; none = no worktree snapshot at all (also not the main checkout's uncommitted overlay: "only branches").
  Pinned (path or folder name) and picked worktrees are always in.
- Branches: all (no history questions asked); recent = the spec rule with the setting's window and cap (pinned,
  linked to an included worktree, merged within 7 days, then knowledge commits within N days, at most M);
  default = only pins and picks. A worktree the policy leaves out no longer makes its branch tracked.
- Delta: the cap M applies to worktrees too (separately from branches); the spec only capped branches. Without it a
  swarm with dozens of agent worktrees active this week indexes all of them, which is option C.
- Delta: a worktree whose HEAD commit is not in the index yet (first index, history backfill pending) counts as
  recent with unknown time and sorts after the known ones; the cap still bounds it.
- On demand: scopes.index adds the snapshot to the runtime's picks (memory, this run of plumbd) and queues a P1 fast
  job; with index.others=never it is refused (`forbidden`). Picks are not persisted: after a restart the row shows
  "Not indexed" again. Revisit if users mind.
- scopes.list lists every branch and worktree without a snapshot as `not_indexed` (stored refs + one worktree list,
  no per-branch work), with `indexable` from index.others, after the merged rows.
- Nil policy (tests, tools) keeps the built-in rules unchanged. engines/snapshots was out of scope, so the
  parametrised window/cap lives in indexer/snapshots/policy.go and reuses the engine for the fixed groups.

## Files
indexer/pathfilter: skip folders as gitignore patterns (git/ignore matcher, served as a synthetic top-level ignore
file) plus `.plumbignore` files of the main worktree (read only, cached per directory), and the size limits (a
knowledge file over max_knowledge, any other file over max_source, gets no snapshot row). Applied where rows are made:
gitingest.writeSnapshot (default snapshot) and the builder's row sets (overlays; skipped paths are never read).
Delta: a non-knowledge file over the source limit now gets no row (before: a source_only row over 2 MB).

## Live application and re-index
log level → slog.LevelVar (plumbd); check interval → a periodic fast reconcile of every repository that is not paused
and not busy (change.FastReconcileEvery existed but nothing ran it). Policy keys → a fast P2 job; files keys → a deep
reconcile. try-real (Makefile TRY_REAL_POLICY) passes `-setting index.worktrees=none -setting index.branches=default
-setting index.pinned=`; ALL_SNAPSHOTS=1 drops them (PO 2026-11-27).

## Remove
repos.remove stops the runtime, deletes the ledger row (with its settings and watching state) and `Repos/<id>/`
(files.RemoveIndex). Judgments stay in the ledger (they are the user's; re-adding the folder re-attaches them). The
folder is never touched.

## Revisit if
A hosted service lands (policy.json becomes the org layer pushed by the server; no UI change), picks need to survive
restarts, or engines/snapshots is opened up (move selectBranches' window and cap into the engine).
