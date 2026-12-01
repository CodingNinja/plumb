# m3b-05: where the first-seen time of an uncommitted path is kept

## Context
A provisional document's uid is `p_` + digest(repo, path, first-seen Unix milliseconds) (§9.1). The first-seen time must
survive incremental runs, or the uid would change on every run. The schema has no column for it, and this task may not
change the schema.

## Decision
`RecordFirstSeen(path, at)` writes an `fs_observations` row with `change = 'created'`, `content_oid` NULL and
`observed_at` the time in Unix milliseconds. It keeps the earliest: if a 'created' row for the path exists, nothing is
written. `ForgetFirstSeen(path)` deletes the path's 'created' rows. `FirstSeen(path)` is the MIN(observed_at) of them.
No feed rows.

## Why
It reuses a table that already exists and is keyed by (repo, path, time). DEVIATION from the table's comment "plain-folder
mode only": git repositories also use it, for paths git does not track. Nothing else writes the table yet (no plain-folder
observer exists), so the two uses cannot collide; when one does, it must not write 'created' rows for paths that have a
provisional document, or must use another `change` value.

## Revisit if
The plain-folder observer lands (give first-seen its own table in a schema change), or provisional uids move to a
content-derived recipe.
