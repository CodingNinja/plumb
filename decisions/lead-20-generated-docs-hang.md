# lead-20: TestM3bGeneratedDocs "hang" under -race is a quadratic DELETE, not a deadlock

## Context
TestM3bGeneratedDocs (backend/tests/integration/m3b_snapshots_edge_test.go) timed out after 6 min under
`-race` (log /tmp/m3b26-TestM3bGeneratedDocs.log). The dump looked like a deadlock: the idle Lane.run goroutines and
the test goroutine sat in `select` for 5 min.

## Finding
It is not a deadlock. The test goroutine (5) waits in `Lane.Update` (infra/lane.go:126) on the index lane `0xc000194230`.
That lane's own goroutine (141) is **`[runnable]` inside SQLite**, serving that request:

    TestM3bGeneratedDocs -> coldEnv (m3b_links_test.go:33) -> Pipeline.Cold (pipeline.go:149) -> Pipeline.run (run.go:49)
    -> content.(*Pass).Ingest (pass.go:169) -> batch (pass.go:220) -> process (pass.go:441)
    -> records/index.(*Contents).Update (content.go:111) -> infra.DB.Update -> Lane.Update (lane.go:126)   [goroutine 5]
    Lane.run (lane.go:180) -> apply -> transact (lane.go:259) -> runUnit -> Contents.Update.func1.func1 (content.go:96)
    -> contentRecorder.PutContent.func1 (content.go:199) -> putContent -> unit.exec (content.go:245)
    -> `DELETE FROM minhash_bands WHERE content_id = ?` (SQL string length 0x2e = 46 bytes)        [goroutine 141, runnable]

The other Lane.run goroutines are the other databases' lanes, idle as expected.

Root cause: on every content upsert, `putContent` (backend/internal/store/records/index/content.go:241-247) runs
`DELETE FROM links WHERE content_id = ?` and `DELETE FROM minhash_bands WHERE content_id = ?`, and neither column
has an index:
- `minhash_bands` (backend/internal/store/schema/index/index.sql:156-158) is `WITHOUT ROWID` with
  `PRIMARY KEY (band, bucket, content_id)`, so `content_id` is the third key column and cannot be used for the lookup.
- `links` (index.sql:236-247) has only `links_target ON links(target_path)`.

Each DELETE is therefore a full table scan, and the cold run costs O(n^2): generatedDocs has 3,015 documents
x 32 MinHash bands, about 96k band rows at the end, so about 145M rows are visited across the run. (`sections` is fine:
`UNIQUE (content_id, ordinal)` covers it.)

Measured (this worktree, rebased on master at 54ce2eb):
- Without -race: the test passes in 18.0 s. CPU profile: the three DELETEs at content.go:245 take 5.10 s of 13.21 s
  of samples (39 % of the whole test; the INSERTs on the same tables take 0.49 s).
- With -race, as is: the test **passes in 572.5 s (9.5 min)**. modernc.org/sqlite is transpiled C, so the race
  detector instruments every B-tree step (about 21-30x slower). The lead's 6 min timeout was simply too short;
  nothing ever blocks.
- With -race and the two indexes added to the test's own index.sqlite before Cold (an uncommitted diagnostic test,
  no production change): Cold finishes in **236.5 s** (2.4x faster). Without -race and with the indexes: 11.3 s
  (18.0 s before), and the profile is flat (no quadratic hot spot left; 13 % is SQLite re-parsing SQL in
  `_yy_reduce`, because `Tx.Exec` prepares each statement every time: a statement cache is a second, optional win).
- In the 12 min land gate, the unfixed test (9.5 min) plus the other three (about 95 s) leaves almost no margin at
  the load agents run at, so it is deferred rather than landed.

It is also a production problem, not only a test one: a cold index of a repository with 10k documents does about 11x
the work of this fixture, and every re-parse of one content scans both tables.

## Decision
The test is correct and proves what m3b-26 meant it to prove; it is not changed or weakened. The fix belongs in
production code that m3b-27 holds, so lead-20 does not make it. lead-20 lands the three passing tests and keeps
TestM3bGeneratedDocs out of the test package until the fix lands: its file is saved, unchanged and inert (not compiled),
as decisions/lead-20-generated-docs-test.go.txt. task-land refuses an unclean tree, so an untracked .go file cannot
stay in the worktree. Restore it with
`git mv decisions/lead-20-generated-docs-test.go.txt backend/tests/integration/m3b_generated_docs_test.go`.

## Proposed fix (for m3b-27 or whoever the lead routes it to)
In backend/internal/store/schema/index/index.sql (and the spec copy schema/sql/index.sql, APP_DESIGN §9.2):
- after line 158: `CREATE INDEX minhash_bands_content ON minhash_bands(content_id);`
- after line 247: `CREATE INDEX links_content ON links(content_id);`
- bump `Epoch` in backend/internal/store/schema/index/index.go:19 (index.sqlite is rebuilt, not migrated, §9.1),
  or add a v2 migration if the epoch policy says so.
These indexes also serve the `ON DELETE CASCADE` from contents to both tables, which has the same full scan.
Then re-run TestM3bGeneratedDocs with -race (the land-gate command below) and move it back into
m3b_snapshots_edge_test.go.

## Revisit if
The m3b-27 rework of link and content storage changes how child rows are replaced (for example no DELETE per
upsert). Then check the new path for the same unindexed lookup.
