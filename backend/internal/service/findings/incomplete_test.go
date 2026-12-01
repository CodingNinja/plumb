package findings

import (
	"context"
	"slices"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/m2env"
)

type incRepo struct {
	kit.Repo
	id    repo.RepoID
	st    kit.Status
	snaps []store.Snapshot
}

func (r *incRepo) ID() repo.RepoID { return r.id }
func (r *incRepo) Record() store.Repository {
	return store.Repository{ID: r.id, DisplayName: "telltale"}
}
func (r *incRepo) Status() kit.Status       { return r.st }
func (r *incRepo) Index() store.IndexReader { return incIndex{r: r} }

type incIndex struct {
	store.IndexReader
	r *incRepo
}

func (x incIndex) Snapshots(context.Context, store.Page) ([]store.Snapshot, store.Cursor, error) {
	return x.r.snaps, "", nil
}

// A repository whose default snapshot's checks did not all run is reported, with a plain reason, and the empty
// queue's headline says Plumb could not finish instead of "Nothing needs you today." (b2-36). Another snapshot's
// failure (a worktree Today does not read) is not reported.
func TestChecksIncompleteNamesTheDefaultSnapshot(t *testing.T) {
	main := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/main"}
	wt := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: "/Users/x/www/telltale-wt"}
	r := &incRepo{id: m2env.NewID(), snaps: []store.Snapshot{{Key: main, Default: true}, {Key: wt}}}

	r.st.ChecksIncomplete = map[string][]string{wt.ViewID(): {"claimstates"}}
	got, err := checksIncomplete(t.Context(), []kit.Repo{r})
	if err != nil || len(got) != 0 {
		t.Fatalf("worktree-only failure: %+v, %v; want nothing (Today reads main)", got, err)
	}

	r.st.ChecksIncomplete = map[string][]string{main.ViewID(): {"claimstates", "findings", "attention"}}
	got, err = checksIncomplete(t.Context(), []kit.Repo{r})
	if err != nil || len(got) != 1 {
		t.Fatalf("checksIncomplete = %+v, %v; want main", got, err)
	}
	c := got[0]
	if c.Snapshot != "main" || c.RepoName != "telltale" || !slices.Equal(c.Engines, []string{"claimstates", "findings", "attention"}) ||
		c.Reason == "" {
		t.Errorf("entry %+v", c)
	}
	if err := c.Validate(); err != nil {
		t.Errorf("entry does not validate: %v", err)
	}
	h := incompleteHeadline(got)
	if h.Template != gen.HeadlineTemplateChecksIncomplete || h.Text != "Plumb couldn't finish checking main." {
		t.Errorf("headline %+v", h)
	}
}
