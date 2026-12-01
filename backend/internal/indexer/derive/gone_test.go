package derive

import (
	"context"
	"fmt"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/store"
)

// goneRepo is a three-commit history (3 -> 2 -> 1) of one document, docs/spec.md, that mentions src/gone.go (deleted
// by commit 2) and core/units.py (never in history). Its fakes implement only what goneHistory reads and count the
// commits read.
type goneRepo struct {
	store.IndexReader
	store.DocumentReader
	store.ContentReader
	store.LinkResolutionReader

	key     store.SnapshotKey
	tip     core.ObjectID
	doc     store.SnapshotDocumentRecord
	commits map[core.ObjectID]store.StoredCommit
	files   map[core.ObjectID][]store.CommitFile
	reads   int
}

func mustOID(t *testing.T, n int) core.ObjectID {
	t.Helper()
	o, err := core.ParseObjectID(fmt.Sprintf("%040x", n))
	if err != nil {
		t.Fatal(err)
	}
	return o
}

func newGoneRepo(t *testing.T) *goneRepo {
	t.Helper()
	p, err := core.ParseRepoPath("docs/spec.md")
	if err != nil {
		t.Fatal(err)
	}
	content, err := core.ParseContentOID(fmt.Sprintf("%040x", 0xc0de))
	if err != nil {
		t.Fatal(err)
	}
	gone, err := core.ParseRepoPath("src/gone.go")
	if err != nil {
		t.Fatal(err)
	}
	r := &goneRepo{
		key:     store.SnapshotKey{Kind: store.SnapshotBranch, Name: "main"},
		tip:     mustOID(t, 3),
		doc:     store.SnapshotDocumentRecord{Doc: core.CommittedDocUID(mustOID(t, 1).String(), p), Path: p, Content: content},
		commits: map[core.ObjectID]store.StoredCommit{},
		files:   map[core.ObjectID][]store.CommitFile{mustOID(t, 2): {{FileChange: repo.FileChange{Status: repo.Deleted, Path: gone}}}},
	}
	for n := 1; n <= 3; n++ {
		c := repo.Commit{OID: mustOID(t, n), CommittedAt: time.Date(2026, 10, n, 0, 0, 0, 0, time.UTC)}
		if n > 1 {
			c.Parents = []core.ObjectID{mustOID(t, n-1)}
		}
		r.commits[c.OID] = store.StoredCommit{Commit: c}
	}
	return r
}

func (r *goneRepo) Snapshots(context.Context, store.Page) ([]store.Snapshot, store.Cursor, error) {
	return []store.Snapshot{{Key: r.key, Tip: r.tip}}, "", nil
}

// Worktrees: the repository of this test has no checked-out copy on disk, so nothing is kept out of git here.
func (r *goneRepo) Worktrees(context.Context, store.Page) ([]repo.Worktree, store.Cursor, error) {
	return nil, "", nil
}

func (r *goneRepo) Commit(_ context.Context, oid core.ObjectID) (store.StoredCommit, error) {
	r.reads++
	c, ok := r.commits[oid]
	if !ok {
		return store.StoredCommit{}, store.ErrNotFound
	}
	return c, nil
}

func (r *goneRepo) CommitFiles(_ context.Context, oid core.ObjectID, _ store.Page) ([]store.CommitFile, store.Cursor, error) {
	return r.files[oid], "", nil
}

func (r *goneRepo) SnapshotDocuments(context.Context, store.SnapshotKey, store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
	return []store.SnapshotDocumentRecord{r.doc}, "", nil
}

func (r *goneRepo) Links(context.Context, core.ContentOID, store.Page) ([]store.LinkRecord, store.Cursor, error) {
	return []store.LinkRecord{
		{Key: store.LinkKey{Ordinal: 0}, Kind: "path_mention", Raw: "`src/gone.go`", TargetPath: "src/gone.go", Line: 3},
		{Key: store.LinkKey{Ordinal: 1}, Kind: "path_mention", Raw: "`core/units.py`", TargetPath: "core/units.py", Line: 4},
	}, "", nil
}

func (r *goneRepo) ResolutionsFor(context.Context, store.SnapshotKey, core.ContentOID, store.Page) ([]store.LinkResolution, store.Cursor, error) {
	gone, _ := core.ParseRepoPath("src/gone.go")
	units, _ := core.ParseRepoPath("core/units.py")
	return []store.LinkResolution{
		{Link: store.LinkKey{Ordinal: 0}, Status: store.LinkMissingFile, TargetFile: gone},
		{Link: store.LinkKey{Ordinal: 1}, Status: store.LinkMissingFile, TargetFile: units},
	}, "", nil
}

func (r *goneRepo) env() Env {
	return Env{Key: r.key, Index: r, Documents: r, Contents: r, Links: r}
}

// goneProbe is an engine that asks what is gone, as integrity, validity, freshness and instrules do.
type goneProbe struct {
	name string
	got  **integrity.Tree
}

func (p goneProbe) Spec() engine.Spec {
	return engine.Spec{Name: p.name, Pack: engine.PackCore, Version: 1, Layer: engine.L1, Reads: withGoneReads()}
}

func (p goneProbe) Run(ctx context.Context, env *Env) error {
	t, err := goneHistory(ctx, env)
	*p.got = t
	return err
}

// One history walk per derive run (greenfield WP2 2b): four engines ask, history is read once; the next run walks
// again (a working copy changes without its tip changing), and the answer is what history says.
func TestOneHistoryWalkPerRun(t *testing.T) {
	r := newGoneRepo(t)
	trees := make([]*integrity.Tree, 4)
	var cat []Engine
	for i, n := range []string{"integrityprobe", "validityprobe", "freshnessprobe", "instrulesprobe"} {
		cat = append(cat, goneProbe{name: n, got: &trees[i]})
	}
	run, err := New(Deps{Catalogue: cat, Clock: clock.Fixed(time.Date(2026, 11, 1, 0, 0, 0, 0, time.UTC))})
	if err != nil {
		t.Fatal(err)
	}
	in := &Input{Env: r.env(), Mode: Full, Layers: OnlyL1}
	if _, err := run.Run(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	// The walk reads commit 3, then 2 (which deleted src/gone.go), then 1 and its missing parent: core/units.py is
	// never found, so the walk goes to the root once.
	if r.reads != 3 {
		t.Errorf("one run read %d commits, want 3 (one walk shared by four engines)", r.reads)
	}
	for i := range trees {
		if trees[i] == nil || trees[i] != trees[0] {
			t.Fatalf("engine %d got another tree: %p vs %p", i, trees[i], trees[0])
		}
	}
	if in.Env.gone != nil {
		t.Error("the run kept its history answer after it ended")
	}
	if _, ok := trees[0].DeletedPath("src/gone.go"); !ok {
		t.Error("src/gone.go is not deleted")
	}
	if _, ok := trees[0].DeletedPath("core/units.py"); ok {
		t.Error("core/units.py, which never existed, is deleted")
	}
	if _, err := run.Run(t.Context(), in); err != nil {
		t.Fatal(err)
	}
	if r.reads != 6 {
		t.Errorf("two runs read %d commits, want 6 (the answer is not kept across runs)", r.reads)
	}

	// Outside a run (an engine driven directly) every call walks.
	env := r.env()
	for range 2 {
		if _, err := goneHistory(t.Context(), &env); err != nil {
			t.Fatal(err)
		}
	}
	if r.reads != 12 {
		t.Errorf("two calls outside a run read %d commits in all, want 12", r.reads)
	}
}

// The wanted set takes any link kind with a missing file, so a real Markdown link in an instruction file is looked
// up too.
func TestGoneHistoryLooksUpLinks(t *testing.T) {
	r := newGoneRepo(t)
	gone, _ := core.ParseRepoPath("src/gone.go")
	docs := []integrity.Doc{{Intent: integrity.IntentAgentInstructions, Links: []integrity.Link{
		{Kind: "inline", Written: "../src/gone.go", Status: integrity.StatusMissingFile, TargetFile: gone.String()},
	}}}
	env := r.env()
	paths, _, err := integrityHistory(t.Context(), &env, docs)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := paths["src/gone.go"]; !ok {
		t.Errorf("a Markdown link's deleted target was not looked up: %v", paths)
	}
}
