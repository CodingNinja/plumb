package knowledge_test

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// TestGetAuthoritativeWorktreeFallsBackToDefault is fp-27d (audit B3). Subsystems are derived for the default
// branch's snapshot only, so an agent in a worktree snapshot (the main checkout's own, or a linked worktree with
// edits) asked get_authoritative for a subsystem and got "no subsystem ... in this snapshot". It must get the
// default copy's answer, by subsystem name and by a source path under one, exactly as get_context does.
//
// The telltale fixture's main checkout answers from a worktree snapshot with no subsystem rows (asserted below as
// the precondition), so its own calls are the case under test; the expected answer is built from the default
// branch's snapshot directly: its subsystems, its documents under each one's roots, and its scores.
// authorityMax is the largest limit get_authoritative takes.
const authorityMax = 20

func TestGetAuthoritativeWorktreeFallsBackToDefault(t *testing.T) {
	h := newHarness(t)
	root := h.env.Root
	ctx := t.Context()
	id := h.env.Repo.ID()
	def, err := kit.ResolveScope(ctx, h.env.Repo, gen.Scope{RepoID: id.String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		t.Fatal(err)
	}
	f, ok := any(h.env.Repo).(interface{ IndexFile() *files.IndexFile })
	if !ok {
		t.Fatal("the test repository has no index file")
	}
	rd, err := query.OpenCapsuleReaders(f.IndexFile().DB(), id)
	if err != nil {
		t.Fatal(err)
	}
	scores, err := recindex.NewScores(f.IndexFile().DB(), id.String())
	if err != nil {
		t.Fatal(err)
	}

	// The precondition: the copy the agent is in answers from a worktree snapshot that has no subsystems.
	tg, err := knowledge.Resolve(ctx, h.env.Daemon, root)
	if err != nil {
		t.Fatal(err)
	}
	if tg.Snapshot.Key.Kind != store.SnapshotWorktree || tg.Snapshot.Key == def.Key {
		t.Fatalf("the main checkout answers from %+v, want a worktree snapshot of its own (default is %+v)", tg.Snapshot.Key, def.Key)
	}
	own, _, err := rd.Subsystems.Subsystems(ctx, tg.Snapshot.Key, store.Page{Limit: store.MaxLimit})
	if err != nil {
		t.Fatal(err)
	}

	// The default copy: its subsystems, its documents and its authority scores.
	subs, _, err := rd.Subsystems.Subsystems(ctx, def.Key, store.Page{Limit: store.MaxLimit})
	if err != nil || len(subs) == 0 {
		t.Fatalf("the telltale fixture's default snapshot has %d subsystems (%v); the test needs some", len(subs), err)
	}
	// When this test was written a checked-out copy had no subsystems at all, because its systems were derived from
	// the few files that differ from the default branch. They are derived from every file the copy shows now, so the
	// copy either has none (and the default copy's answer is used) or has the same systems as the default branch it
	// sits on. Either way the expected answer below, built from the default copy, is the right one.
	if len(own) != 0 {
		keys := func(rows []store.SubsystemRecord) []string {
			var out []string
			for i := range rows {
				out = append(out, rows[i].Key)
			}
			slices.Sort(out)
			return out
		}
		if got, want := keys(own), keys(subs); !slices.Equal(got, want) {
			t.Fatalf("the working copy's systems %v differ from the default branch's %v, though the copy sits on that branch", got, want)
		}
	}
	var docs []string
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := h.env.Repo.Readers().Documents.SnapshotDocuments(ctx, def.Key, page)
		if err != nil {
			t.Fatal(err)
		}
		for i := range rows {
			if rows[i].Status != store.FileTombstone && !rows[i].Content.IsZero() {
				docs = append(docs, rows[i].Path.String())
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	authority := map[string]int{}
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := scores.DocScores(ctx, def.Key, page)
		if err != nil {
			t.Fatal(err)
		}
		for i := range rows {
			authority[rows[i].Doc.String()] = max(0, min(100, rows[i].Authority))
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	under := func(roots []string) []string {
		var out []string
		for _, p := range docs {
			for _, r := range roots {
				if r == "" || p == r || strings.HasPrefix(p, r+"/") {
					out = append(out, p)
					break
				}
			}
		}
		slices.Sort(out)
		return out
	}

	ask := func(params map[string]any) gen.KnowledgeAuthoritativeResult {
		t.Helper()
		params["repo_path"], params["limit"] = root, authorityMax
		var res gen.KnowledgeAuthoritativeResult
		if err := h.call(gen.MethodKnowledgeGetAuthoritative, params, &res); err != nil {
			t.Fatalf("get_authoritative %v from the worktree: %v (want the default copy's answer)", params, err)
		}
		return res
	}
	check := func(what string, res *gen.KnowledgeAuthoritativeResult, s *store.SubsystemRecord) (scored int) {
		t.Helper()
		var got []string
		for _, c := range res.Candidates {
			got = append(got, c.Doc.Path)
			if a, ok := authority[c.Doc.DocID]; ok {
				scored++
				if int(c.Score) != a {
					t.Errorf("%s: %s scored %d, the default copy scores it %d", what, c.Doc.Path, c.Score, a)
				}
			}
		}
		for _, d := range res.Avoid {
			got = append(got, d.Doc.Path)
		}
		slices.Sort(got)
		// Every document under the subsystem is a candidate or one to avoid, unless the candidates hit the limit.
		want := under(s.RootPaths)
		inWant := !slices.ContainsFunc(got, func(p string) bool { _, ok := slices.BinarySearch(want, p); return !ok })
		if len(res.Candidates) < authorityMax && !slices.Equal(got, want) || !inWant {
			t.Errorf("%s: documents %v, the default copy has %v under %v", what, got, want, s.RootPaths)
		}
		if s.CanonicalDoc != "" && res.SourceOfTruth != nil && res.SourceOfTruth.DocID != s.CanonicalDoc &&
			slices.IndexFunc(res.Candidates, func(c gen.KnowledgeAuthorityCandidate) bool { return c.Label == gen.AuthorityLabelSourceOfTruth }) < 0 {
			t.Errorf("%s: source of truth %s, the default copy's canonical document is %s", what, res.SourceOfTruth.DocID, s.CanonicalDoc)
		}
		if res.Index.Worktree != root {
			t.Errorf("%s: the answer names the copy %q, want the one the agent is in, %q", what, res.Index.Worktree, root)
		}
		return scored
	}

	proven, scored := 0, 0
	for i := range subs {
		s := &subs[i]
		if len(under(s.RootPaths)) == 0 {
			continue
		}
		proven++
		bySub := ask(map[string]any{"subsystem": s.Key})
		scored += check("subsystem "+s.Key, &bySub, s)
		if r := s.RootPaths[0]; r != "" {
			// A path under the subsystem that is no document brings the same documents.
			byPath := ask(map[string]any{"path": r + "/fp-27d-not-a-document.swift"})
			check("path under "+s.Key, &byPath, s)
		}
	}
	if proven == 0 {
		t.Fatal("no subsystem of the default copy has a document under it: get_authoritative by subsystem is not proven")
	}
	if len(authority) > 0 && scored == 0 {
		t.Error("the default copy has authority scores but no answer from the worktree carried one")
	}
	t.Logf("%d subsystems answered from the worktree as in the default copy; %d candidates carried its scores", proven, scored)

	// A subsystem the repository does not have is still an error in the worktree, not an empty answer.
	var none gen.KnowledgeAuthoritativeResult
	if err := h.call(gen.MethodKnowledgeGetAuthoritative, map[string]any{"repo_path": root, "subsystem": "no-such-subsystem-fp27d"}, &none); err == nil {
		t.Errorf("unknown subsystem: answered %+v, want an error", none)
	}
}
