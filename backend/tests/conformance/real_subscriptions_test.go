package conformance

import (
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestRealSubscriptions runs documents.detail, documents.list, repo.changes and repos.summary against the real
// service on a live sandbox: the snapshot, a delta after an edit made as a user would (30 s deadline, returns early),
// a reconnect with the cursor from before the edit (replay, feed topics), and a cursor the feed cannot continue
// (sub.reset cursor_expired). The sandbox's tree hash is the same before and after, apart from the test's own edits.
func TestRealSubscriptions(t *testing.T) {
	r := openReal(t, true)
	g := guardTree(t, r.env.Root)
	wt := map[string]any{"repo_id": r.repo, "kind": "working_tree"}
	readme := r.ok(gen.MethodDocumentsGet, map[string]any{"scope": wt, "path": "README.md"})
	uid := asStr(readme, "doc_uid")
	if uid == "" {
		t.Fatalf("documents.get README.md: %v", readme)
	}
	topics := []struct {
		topic  string
		params map[string]any
		kinds  []string // the delta kinds the edit must produce
		feed   bool     // the topic replays from a cursor
	}{
		{string(gen.TopicDocumentsDetail), map[string]any{"scope": wt, "doc_uid": uid}, []string{string(gen.EventKindDocumentContentChangedV1)}, true},
		{string(gen.TopicDocumentsList), map[string]any{"scope": wt}, []string{string(gen.EventKindDocumentListedV1)}, true},
		{string(gen.TopicRepoChanges), map[string]any{"scope": wt}, []string{string(gen.EventKindTimelineEntryAddedV1)}, true},
		{string(gen.TopicReposSummary), map[string]any{"scope": wt}, []string{string(gen.EventKindRepoSummaryUpdatedV1)}, false},
	}

	// Snapshots, then the edit: a changed README and a new document, written as a user would.
	s := r.serve()
	subs := make([]realFrame, len(topics))
	for i, tp := range topics {
		subs[i] = s.subscribe(tp.topic, tp.params, "")
		if subs[i].Result["snapshot"] == nil || asStr(subs[i].Result, "sub") == "" {
			t.Fatalf("%s: subscribe answered %v", tp.topic, subs[i].Result)
		}
	}
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(r.env.Root, "README.md"), []byte("# Edited while watched\n\nA new paragraph, so the content differs.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(r.env.Root, "REAL_NOTE.md"), []byte("# A new note\n\nWritten while subscribed.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.accept()

	// Deltas: each topic reports the edit; seq counts up by one per subscription.
	for i, tp := range topics {
		sub := asStr(subs[i].Result, "sub")
		ev := s.waitFor(sub, gen.MethodSubEvent, tp.kinds...)
		if ev.Params.Seq != 1 {
			t.Errorf("%s: first event seq %d, want 1", tp.topic, ev.Params.Seq)
		}
		if ev.Params.Data == nil {
			t.Errorf("%s: event %s has no data", tp.topic, ev.Params.Kind)
		}
	}

	// Resume: a new session subscribes with the cursor from before the edit. The history is still retained, so the
	// cursor is accepted as it is (no sub.reset); a replay of changes the new snapshot already shows is suppressed
	// by the topics (they keep what they sent), so the proof that the resumed subscription runs is a second edit,
	// which it must report with a cursor of its own.
	s2 := r.serve()
	resumed := map[string]string{}
	for i, tp := range topics {
		if !tp.feed {
			continue
		}
		cursor := asStr(subs[i].Result, "cursor")
		if cursor == "" {
			t.Fatalf("%s: the subscribe reply has no cursor", tp.topic)
		}
		f := s2.subscribe(tp.topic, tp.params, cursor)
		if got := asStr(f.Result, "cursor"); got != cursor {
			t.Errorf("%s: resumed at %q, asked for %q", tp.topic, got, cursor)
		}
		resumed[tp.topic] = asStr(f.Result, "sub")
	}
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(r.env.Root, "README.md"), []byte("# Edited again\n\nA third version of the paragraph.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	//plumblint:ignore repowrite the test edits its own sandbox repository, as a user would
	if err := os.WriteFile(filepath.Join(r.env.Root, "REAL_NOTE_2.md"), []byte("# A second new note\n\nWritten after the resume.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	g.accept()
	for _, tp := range topics {
		if sub, ok := resumed[tp.topic]; ok {
			if ev := s2.waitFor(sub, gen.MethodSubEvent, tp.kinds...); ev.Params.Cursor == "" {
				t.Errorf("%s: the event after the resume has no cursor", tp.topic)
			}
		}
	}
	for _, f := range s2.pending {
		if f.Method == gen.MethodSubReset {
			t.Errorf("sub.reset %q on a resumed subscription", f.Params.Reason)
		}
	}
	// repos.summary has no history to replay: resuming still answers a valid snapshot.
	if f := s2.subscribe(string(gen.TopicReposSummary), map[string]any{"scope": wt}, asStr(subs[3].Result, "cursor")); f.Result["snapshot"] == nil {
		t.Errorf("repos.summary resume: no snapshot in %v", f.Result)
	}

	// A cursor the feed cannot continue (another epoch, as after a rebuild of the index, or never issued) is
	// sub.reset cursor_expired; the client then subscribes again without it.
	for _, tp := range topics {
		if !tp.feed {
			continue
		}
		f := s2.subscribe(tp.topic, tp.params, "c0-from-before-a-rebuild")
		reset := s2.waitFor(asStr(f.Result, "sub"), gen.MethodSubReset)
		if reset.Params.Reason != string(gen.SubResetReasonCursorExpired) {
			t.Errorf("%s: sub.reset reason %q, want cursor_expired", tp.topic, reset.Params.Reason)
		}
		if again := s2.subscribe(tp.topic, tp.params, ""); again.Result["snapshot"] == nil {
			t.Errorf("%s: resubscribe after the reset has no snapshot", tp.topic)
		}
	}
}
