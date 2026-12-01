package findings

import (
	"context"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/m2env"
)

// TestAboutFile covers the path filter of findings.list (b2-43, b2-48): a file path matches the finding whose subject
// is that file, or whose evidence names it; a path ending in "/" is a folder and matches anything under it; a
// folder never matches a sibling whose name only starts the same.
func TestAboutFile(t *testing.T) {
	onFile := &store.FindingRecord{Subject: engine.Subject{Kind: engine.NodeFile, ID: "src/a.go", Path: "src/a.go"}}
	onDoc := &store.FindingRecord{
		Subject:  engine.Subject{Kind: engine.NodeDoc, ID: "doc-uid-1", Path: "docs/guide.md"},
		Evidence: []engine.Evidence{{Path: "docs/guide.md"}, {Path: "src/b.go"}},
	}
	cases := []struct {
		name string
		rec  *store.FindingRecord
		path string
		want bool
	}{
		{"subject file", onFile, "src/a.go", true},
		{"other file", onFile, "src/b.go", false},
		{"a document finding is matched by evidence naming the path", onDoc, "docs/guide.md", true}, // its evidence names it
		{"evidence names the file", onDoc, "src/b.go", true},
		{"unrelated file", onDoc, "src/c.go", false},
		{"folder holding the subject", onFile, "src/", true},
		{"folder holding a document finding", onDoc, "docs/", true},
		{"folder holding only the evidence", onDoc, "src/", true},
		{"folder that merely starts the same", onDoc, "doc/", false},
		{"sibling folder with a longer name", onFile, "src2/", false},
		{"unrelated folder", onFile, "docs/", false},
	}
	for _, c := range cases {
		if got := aboutFile(c.rec, c.path); got != c.want {
			t.Errorf("%s: aboutFile(%q) = %v, want %v", c.name, c.path, got, c.want)
		}
	}
}

// setRepo is an incRepo (incomplete_test.go) that also names its snapshots for the settled topic.
func newSettlingRepo(snaps ...store.Snapshot) *incRepo {
	return &incRepo{id: m2env.NewID(), snaps: snaps}
}

// TestSettlingIsTrueOnlyWhileTheDefaultSnapshotsChecksRun covers TodaySummary.settling (b2-46): Today shows the
// default snapshot, so only its checks running means "checking": another snapshot's checks, or none, do not.
func TestSettlingIsTrueOnlyWhileTheDefaultSnapshotsChecksRun(t *testing.T) {
	main := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	wt := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: "/Users/x/www/telltale-wt"}
	r := newSettlingRepo(store.Snapshot{Key: main, Default: true}, store.Snapshot{Key: wt})

	for _, c := range []struct {
		name  string
		views []string
		want  bool
	}{
		{"idle", nil, false},
		{"a worktree is being checked", []string{wt.ViewID()}, false},
		{"the default snapshot is being checked", []string{main.ViewID()}, true},
		{"both", []string{wt.ViewID(), main.ViewID()}, true},
	} {
		r.st.Settling = c.views
		got, err := settling(t.Context(), []kit.Repo{r})
		if err != nil || got != c.want {
			t.Errorf("%s: settling = %v, %v; want %v", c.name, got, err, c.want)
		}
	}

	// Several repositories: any one settling is enough; a repository with no snapshot yet is not an error.
	other := newSettlingRepo()
	r.st.Settling = []string{main.ViewID()}
	if got, err := settling(t.Context(), []kit.Repo{other, r}); err != nil || !got {
		t.Errorf("two repositories, one settling = %v, %v; want true", got, err)
	}
	other.st.Settling = []string{"branch:refs/heads/x"}
	r.st.Settling = nil
	if got, err := settling(t.Context(), []kit.Repo{other, r}); err != nil || got {
		t.Errorf("a repository with no snapshot yet and one idle = %v, %v; want false, no error", got, err)
	}
}

// fakeEvents and fakeListener stand in for the daemon's bus.
type fakeListener struct {
	ch     chan kit.Event
	closed bool
}

func (l *fakeListener) C() <-chan kit.Event { return l.ch }
func (l *fakeListener) Lost() bool          { return false }
func (l *fakeListener) Close()              { l.closed = true }

type fakeEvents struct {
	kit.Events
	listeners map[string]*fakeListener
}

func (e *fakeEvents) Listen(topic gen.Topic, key string) kit.Listener {
	l := &fakeListener{ch: make(chan kit.Event)}
	e.listeners[string(topic)+"/"+key] = l
	return l
}

type settledRuntime struct {
	kit.Runtime
	repos []*incRepo
	ev    *fakeEvents
}

func (r *settledRuntime) Repo(_ context.Context, id string) (kit.Repo, error) {
	for _, x := range r.repos {
		if x.id.String() == id {
			return x, nil
		}
	}
	return nil, store.ErrNotFound
}

func (r *settledRuntime) Repos(context.Context, store.Page) ([]kit.Repo, store.Cursor, error) {
	out := make([]kit.Repo, len(r.repos))
	for i := range r.repos {
		out[i] = r.repos[i]
	}
	return out, "", nil
}

func (r *settledRuntime) Events() kit.Events { return r.ev }

// TestSettledTopicSnapshot: the topic findings.settled starts with the snapshots being checked right now, for one
// repository or all, listens before it looks (no event between the two is lost), and lets go of its listeners when
// the subscription ends. A repository that does not exist is not_found.
func TestSettledTopicSnapshot(t *testing.T) {
	main := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	a := newSettlingRepo(store.Snapshot{Key: main, Default: true})
	a.st.Settling = []string{main.ViewID()}
	b := newSettlingRepo(store.Snapshot{Key: main, Default: true})
	rt := &settledRuntime{repos: []*incRepo{a, b}, ev: &fakeEvents{listeners: map[string]*fakeListener{}}}
	src := settledTopic(rt)

	open := func(p *gen.FindingsSettledTopicParams) (*session.TopicStream, error) {
		return src.Subscribe(t.Context(), &session.TopicRequest{Topic: gen.TopicFindingsSettled, Params: p})
	}
	st, err := open(&gen.FindingsSettledTopicParams{RepoID: a.id.String()})
	if err != nil {
		t.Fatal(err)
	}
	snap, ok := st.Snapshot.(*gen.FindingsSettledSnapshot)
	if !ok || len(snap.Settling) != 1 || snap.Settling[0].RepoID != a.id.String() || snap.Settling[0].Snapshot != "branch:refs/heads/main" {
		t.Fatalf("snapshot for one repository = %#v", st.Snapshot)
	}
	if err := snap.Validate(); err != nil {
		t.Error(err)
	}
	if len(rt.ev.listeners) != 1 {
		t.Errorf("listening to %d repositories, want 1", len(rt.ev.listeners))
	}
	st.Release()
	for k, l := range rt.ev.listeners {
		if !l.closed {
			t.Errorf("listener %s still open after release", k)
		}
	}

	// All repositories: the idle one adds nothing, the checking one is listed; the list is never null.
	rt.ev.listeners = map[string]*fakeListener{}
	all, err := open(&gen.FindingsSettledTopicParams{})
	if err != nil {
		t.Fatal(err)
	}
	if s := all.Snapshot.(*gen.FindingsSettledSnapshot); len(s.Settling) != 1 || len(rt.ev.listeners) != 2 {
		t.Errorf("all repositories: %d settling, %d listeners; want 1 and 2", len(s.Settling), len(rt.ev.listeners))
	}
	a.st.Settling = nil
	idle, _ := open(&gen.FindingsSettledTopicParams{})
	if s := idle.Snapshot.(*gen.FindingsSettledSnapshot); s.Settling == nil || len(s.Settling) != 0 {
		t.Errorf("an idle snapshot lists %#v, want an empty (not null) list", s.Settling)
	}

	if _, err := open(&gen.FindingsSettledTopicParams{RepoID: m2env.NewID().String()}); err == nil {
		t.Error("an unknown repository was accepted")
	}
}
