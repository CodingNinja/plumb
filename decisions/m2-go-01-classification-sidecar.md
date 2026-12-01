# m2-go-01: column classes live in a `<db>.classes` sidecar

**Context.** S42 says every stored column is tagged with a data class "in the schema files", and a test fails on an
untagged column. The schema SQL under internal/store/schema/sql is the spec's §9 SQL copied verbatim (a diff against
the spec must stay empty), so tags cannot be added inline as SQL comments without breaking that.

**Decision.** Each schema file gets a sidecar next to it, `<db>.classes` (for example `index.classes` beside
`index.sql`): one `table.column class` per line, `#` starts a comment (whole line or trailing after whitespace),
blank lines are ignored. Classes: code, doc, user, telemetry, secret_prone, derived. `classify.Parse(fs.FS, name)`
reads it (rejects unknown classes, malformed lines and duplicate tags); `classify.Check(ctx, db, tags)` applies the
migrations' real result: it lists every table in sqlite_master (skipping sqlite_* tables and FTS5 shadow tables, found
through pragma_table_list type `shadow`; FTS5 virtual tables themselves are tagged) and every column through
pragma_table_info, and returns a `*Mismatch` naming each untagged column and each stale tag, sorted.

**Why.** Checking the migrated database rather than parsing SQL text covers every column the migrations really
create, including AM1 additions (org_id, actor_id) and later migrations. A plain line format diffs well and needs no
parser dependency. Names match exactly (SQLite is case-insensitive, our schema is all lowercase).

**Revisit if** the schema stops being a verbatim spec copy (then tags could go inline), or a second backend needs
classes for non-SQL stores (then the sidecar keys become logical field names).
