package shell

import (
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo answers the index commands: stats with a size, a dump in pages, and prioritise with a queue place.
func TestIndexOps(t *testing.T) {
	r := newRig(t, &host.Config{})
	var repos gen.ReposListResult
	r.must(gen.MethodReposList, map[string]any{}, &repos)
	id := repos.Repos[0].RepoID

	var st gen.IndexStatsResult
	r.must(gen.MethodIndexStats, map[string]any{"repo_id": id}, &st)
	if st.Snapshots != 1 || st.SizeBytes == 0 || st.LedgerHash == "" {
		t.Fatalf("stats: %+v", st)
	}

	var first, second gen.IndexDumpResult
	r.must(gen.MethodIndexDump, map[string]any{"repo_id": id, "limit": 3}, &first)
	if len(first.Rows) != 3 || first.NextCursor == "" {
		t.Fatalf("dump page 1: %d rows, cursor %q", len(first.Rows), first.NextCursor)
	}
	r.must(gen.MethodIndexDump, map[string]any{"repo_id": id, "limit": 3, "cursor": first.NextCursor}, &second)
	if len(second.Rows) == 0 || second.Rows[0] == first.Rows[2] {
		t.Fatalf("dump page 2 repeats page 1: %+v", second.Rows)
	}

	var q gen.IndexPrioritiseResult
	r.must(gen.MethodIndexPrioritise, map[string]any{"repo_id": id, "path": "README.md", "_meta": r.writeMeta()}, &q)
	if q.Position != 1 {
		t.Fatalf("prioritise: %+v", q)
	}
}
