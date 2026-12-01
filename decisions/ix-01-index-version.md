# ix-01: the index-version check, the upgrade (rebuild) action and derive-output versions

## Context (verified in code, 2026-11-28)

- `files.IndexFile` opened a file of another `meta.schema_epoch` read-only ("stale"), and `newRepoRuntime` then called
  `Rebuild` with an empty populate: a silent replace, no backup, no prompt. A same-epoch file written by a newer Plumb
  (more migrations than this build knows) failed to open at all (`migrate.ErrNewerDatabase`).
- Within one epoch, additive migrations (`index.SchemaVersion` = 9) run quietly on open. Unchanged.
- **The lead's brief said the intent classifier has no version. It has one:** `engine.Spec.Version` (intent was 1).
  `pipeline.Versions.Engines` already carries every derive engine's `Spec.Version`, `daemon.coldIfNeeded` compares it
  with `meta.pipeline_versions` and re-runs the cold index (a deep, full derive) in the background when they differ,
  with no prompt. So ui-03's classifier change simply never bumped the number. No second mechanism was built.

## Decisions

1. **One place decides:** `files.Assess(path)` (file level) and `daemon.indexVerdict` (adds the derive-version check).
   Three outcomes:
   - **current** (no file, or this epoch with only quiet migrations pending): open writable, migrate, as before.
   - **invalid** (`IndexInvalid`): another (older or unparsable) epoch, unreadable/corrupt file, a recorded migration
     whose checksum changed, or a migration that fails to run. Served read-only; if it cannot be read at all, an
     empty in-memory stand-in is served (`ServeEmpty`) and the file is left alone.
   - **newer** (`IndexNewer`): epoch above this build's, migrations recorded that this build does not know, or a
     `pipeline_versions` that is ahead of this build's (`Versions.NewerThan`: pipeline, an adapter or an engine).
     Never replaced, migrated or written; the pipeline refuses it (`Stale()` is true for any non-current verdict).
2. **Invalid and newer repositories do not index.** `newRepoRuntime` no longer rebuilds. The repository enters the new
   runtime states `needs_upgrade` / `newer_version`; the start job is not queued, and every enqueue (reconcile, live
   changes, settings) fails with `ErrNeedsUpgrade` / `ErrNewerVersion` (protocol code `conflict`) until the upgrade.
3. **`repos.upgradeIndex(repo_id)`** (human-only, `repo:maintain`, idempotent): `files.IndexFile.Upgrade` builds a
   fresh migrated file as `index.sqlite.building`, folds the old WAL in when the file is readable, moves the old file
   (+ `-wal`, `-shm`) to `index-backup-YYYYMMDD-HHMMSS.sqlite` in the same folder (Repos/<id>/, excluded from backup),
   renames the fresh one in, then deletes every older backup (only the newest is kept). The runtime then cold-indexes
   the fresh file through the normal Activity states. If the cold index fails (not on shutdown, not when the folder is
   offline) `Restore` puts the backup back, the repository returns to `needs_upgrade` with the sentence "The rebuild
   didn't finish, so your earlier results are back...", and the button works again. A shutdown mid-rebuild leaves the
   fresh file and the backup; the next start cold-indexes the fresh file (no `pipeline_versions`). A `newer` index is
   refused (`ErrNewerIndex`), a current one answers `conflict`.
4. **Nothing human lives in the index.** The S42 class file has one `user` column, `repositories.root_path`, which is
   re-written from the ledger's record on every ingest; judgments, finding states, overrides, attention marks and
   refutations are ledger tables (`ledger.*`, attached read-only to index readers). `meta.pipeline_versions` and
   `meta.background_derive` are operational and re-derived. So the rebuild loses nothing and no migration of
   human data is needed. (A daemon-run "Index now" pick list is memory only and was already lost on restart.)
5. **Derive versions:** intent engine `Spec.Version` 1 -> 2 for ui-03. The rule for everyone: bump an engine's
   `Spec.Version` (or `pipeline.EngineVersion`, an adapter version) whenever its output for the same input changes;
   the next open re-derives in the background with no prompt (re-deriving is lossless). Not "invalid".
6. **Interpretation of "a derive catalogue the engines refuse":** a catalogue the runner refuses (cycle, two writers) is
   a build defect: a rebuild cannot fix it and the pipeline already fails every run and keeps the last published
   generation (`catalogueErr`). It is not treated as an invalid index. Versions recorded by a *newer* catalogue are
   (see "newer"). Versions of an engine this build no longer has are simply re-derived.
7. **Words (design/quality-bar.md section 4, CLAUDE.md):** never "index" for the reader profile. Apple's convention:
   Mail says "Rebuild" for derived data (Mailbox > Rebuild), Photos says "Upgrade" only for a data-format change of
   the user's own library. Plumb's results are derived, so "Rebuild". Menu: "Rebuild Saved Results..." (reader) /
   "Rebuild Index..." (developer), in Repository, disabled unless the window's project needs it. The notice, sidebar
   word and activity block use "rebuild" and "older / newer version of Plumb", never "epoch", "schema" or "index".
8. **Mac surface:** one notice (like the offline notice, `safeAreaInset` above every page and Today) per window for
   the window's repository, a sidebar state word with tooltip/VoiceOver, an Indexing Activity block with the
   daemon's reason, the menu item, and a confirmation dialog. `RepositoryCommandModel` is now actually attached to
   the window (`focusedSceneValue(\.repositoryCommandTarget)`); until now Repository > Reconcile Now & co. had no
   target in the app, so they were always disabled. They are now live (a side effect, not a scope choice).

## Why

- A silent rebuild throws away read-only data the user may still be using, hides a multi-minute job and, for a file a
  newer Plumb wrote, destroys data the newer app still needs. The PO asked for a prompt; a backup makes it reversible.
- Reusing `pipeline.Versions` keeps one re-derive mechanism instead of two.

## Revisit if

- A migration of an old epoch becomes easy for a specific change: do it in `index.Migrations()` as an additive step
  instead of bumping `Epoch` (that is the "migrate if easy" path; no prompt).
- Backups should be removable from the UI, or kept longer than one (disk use: one extra copy of the index per repo).
- The notice should name how long a rebuild will take (the confirmation says "a few minutes for a large one";
  the daemon has no estimate before it starts).
- The `newer_engines` check (derive versions ahead of this build) turns out to fire for developers switching between
  branches of Plumb itself; then downgrade to a quiet re-derive.
