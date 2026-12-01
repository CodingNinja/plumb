# m3b-18: unshallow re-walks the history cold

Context: after `git fetch --unshallow` the refs are unchanged, so gitingest's incremental walk (new tips, exclude old tips) finds nothing, and the commits behind the old boundary are never stored. The boundary commits also keep their parentless rows.

Decision:
- The writer (records/index UpsertRepository) already made `was_shallow` sticky (set when the stored row has `is_shallow = 1` and the new facts say 0, never cleared); m3b-18 adds the test `TestWasShallowIsSticky` and changes no writer code.
- `gitingest.Ingest` decides before it upserts the row (the row is overwritten by the upsert): the history is re-walked cold (`coldWalk`; `PutCommits` is idempotent) when the repository was shallow and is not any more, or was shallow and the boundary changed (a deepen). The previous state comes from the Ingester's own last successful run, else from the stored row through `Deps.Reader`. The boundary is the content of `<common dir>/shallow`, kept in memory only. Counters show the extra walk.
- A repository first indexed already unshallowed has `was_shallow = 0`, because nothing ever stored it as shallow. That is why re-attachment's `unshallow` reason (§9.1.2) cannot rely on `was_shallow` alone and needs an incremental run.

Why: a cold re-walk is the only way to reach commits that were hidden behind the boundary, and it is cheap to repeat.

Limits / revisit if:
- `reposource.Open` reads Facts once, so a long-lived Source keeps reporting `Shallow` after an unshallow; a fresh Source (restart, re-attach) sees it. Refreshing Facts in reposource is outside this task; the tests use a fresh Source over the same index.
- While a cold re-walk is pending the row is upserted still saying "shallow"; the real facts (which flip `is_shallow` and set `was_shallow`) are written only after the walk succeeded. A run that fails mid-walk therefore leaves the stored row shallow, and a retry (same or fresh Ingester with `Deps.Reader`) re-walks cold.
- `Deps.Reader` is required to detect an unshallow in a fresh Ingester over an existing index; it is documented on `Deps`. Without it a first Ingest has no stored refs either, so its walk is cold anyway; only a deepen/unshallow made between two runs of a Reader-less fresh Ingester is missed.
- A boundary change while staying shallow is detected only within one Ingester's lifetime.
