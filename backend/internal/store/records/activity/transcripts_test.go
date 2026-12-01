package activity_test

import (
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/activity"
	schema "plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/storetest"
)

func openTranscriptLog(t *testing.T) (*activity.Log, *infra.DB) {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "activity.sqlite"), infra.KindActivity, infra.OpenOptions{
		Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond},
	})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	log, err := activity.New(db, clk)
	storetest.NoErr(t, err, "New")
	return log, db
}

func TestTranscriptStoreImportOnce(t *testing.T) {
	t.Parallel()
	log, _ := openTranscriptLog(t)
	ctx := t.Context()
	tr := &activity.TranscriptRow{ID: "tr_a", RepoID: "r1", Agent: "Claude Code", AgentVersion: "2.0.0", SessionID: "s1",
		WorktreePath: "/work/x", Branch: "main", StartedAt: 1000, EndedAt: 5000, SourcePath: "/tmp/s1.jsonl",
		ContentSHA256: "abc", Adapter: "claude-code@1", KeptCopy: true, Redactions: 2, ImportedAt: 9000}
	events := make([]activity.TranscriptEvent, 0, 250) // more than one insert batch
	for i := 1; i <= 250; i++ {
		events = append(events, activity.TranscriptEvent{Idx: i, At: int64(1000 + i), Role: "assistant", Type: "message", Text: "t"})
	}
	events[2] = activity.TranscriptEvent{Idx: 3, At: 1003, Role: "assistant", Type: "tool_call", Tool: "Read",
		Paths: []activity.PathRange{{Path: "docs/a.md", LineStart: 45, LineEnd: 52}}}
	reads := []activity.ContextRead{
		{EventIdx: 3, Path: "docs/a.md", RevisionCommitOID: "c1", ContentOID: "b1", LineStart: 45, LineEnd: 52, TokensEst: 80, Resolution: "rev_list_before"},
		{EventIdx: 3, Path: "docs/a.md", Resolution: "rev_list_before"}, // the same read twice in one turn: one row
		{EventIdx: 7, Path: "/etc/hosts", Resolution: "working_tree_unknown"},
	}
	id, already, err := log.ImportTranscript(ctx, tr, events, reads)
	if err != nil || id != "tr_a" || already {
		t.Fatalf("first import = %q %v %v", id, already, err)
	}
	again := *tr
	again.ID = "tr_b"
	id, already, err = log.ImportTranscript(ctx, &again, events[:1], nil)
	if err != nil || id != "tr_a" || !already {
		t.Fatalf("same content again = %q %v %v, want tr_a already", id, already, err)
	}
	other := *tr
	other.ID, other.RepoID = "tr_c", "r2"
	if id, already, err = log.ImportTranscript(ctx, &other, events[:1], nil); err != nil || id != "tr_c" || already {
		t.Fatalf("same content in another repository = %q %v %v", id, already, err)
	}

	list, err := log.Transcripts(ctx, "r1")
	storetest.NoErr(t, err, "Transcripts")
	if len(list) != 1 {
		t.Fatalf("transcripts = %+v", list)
	}
	want := activity.TranscriptSummary{TranscriptRow: *tr, Turns: 250, Reads: 2}
	if !reflect.DeepEqual(list[0], want) {
		t.Errorf("summary = %+v\nwant %+v", list[0], want)
	}
	got, ok, err := log.Transcript(ctx, "tr_a")
	if err != nil || !ok || !reflect.DeepEqual(got, want) {
		t.Errorf("Transcript = %+v %v %v", got, ok, err)
	}
	if _, ok, err := log.Transcript(ctx, "tr_none"); ok || err != nil {
		t.Errorf("missing transcript = %v %v", ok, err)
	}

	evs, err := log.TranscriptEvents(ctx, "tr_a")
	storetest.NoErr(t, err, "TranscriptEvents")
	if len(evs) != 250 || !reflect.DeepEqual(evs[2], events[2]) {
		t.Errorf("event 3 = %+v", evs[2])
	}
	crs, err := log.ContextReads(ctx, "tr_a")
	storetest.NoErr(t, err, "ContextReads")
	if len(crs) != 2 || !reflect.DeepEqual(crs[0], reads[0]) || !reflect.DeepEqual(crs[1], reads[2]) {
		t.Errorf("reads = %+v", crs)
	}
}

func TestTranscriptStoreHookReadOIDs(t *testing.T) {
	t.Parallel()
	log, db := openTranscriptLog(t)
	ctx := t.Context()
	err := db.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO session_file_touches(session_id, path, change, is_doc, first_at, last_at, content_oid_at_first, content_oid_at_last)
 VALUES ('s1','docs/a.md','read',1,1,2,'o1','o1'), ('s1','docs/b.md','read',1,1,2,'o1','o2'), ('s1','docs/c.md','modified',1,1,2,'o3','o3'),
 ('s2','docs/a.md','read',1,1,2,'o9','o9')`)
		return err
	})
	storetest.NoErr(t, err, "seed")
	got, err := log.HookReadOIDs(ctx, "s1")
	storetest.NoErr(t, err, "HookReadOIDs")
	if !reflect.DeepEqual(got, map[string]string{"docs/a.md": "o1"}) {
		t.Errorf("hook oids = %v", got)
	}
}
