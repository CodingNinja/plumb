package repos

import (
	"context"
	"testing"
	"time"

	idpkg "plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type noSnapshots struct{ store.IndexReader }

func (noSnapshots) Snapshots(context.Context, store.Page) ([]store.Snapshot, store.Cursor, error) {
	return nil, "", nil
}

// activityRepo is a repository that keeps an activity model.
type activityRepo struct {
	kit.Repo
	st  kit.Status
	row gen.IndexActivityRepo
}

func (activityRepo) ID() repo.RepoID {
	id, _ := idpkg.Parse("0190a000-0000-7000-8000-000000000001")
	return id
}

func (activityRepo) Record() store.Repository          { return store.Repository{DisplayName: "plain"} }
func (activityRepo) Index() store.IndexReader          { return noSnapshots{} }
func (a activityRepo) Status() kit.Status              { return a.st }
func (a activityRepo) Activity() gen.IndexActivityRepo { return a.row }

type plainRepo struct{ activityRepo }

// Only plainRepo hides the method: embedding the struct would promote it, so shadow it with a different shape.
func (plainRepo) Activity() {}

type oneRepoRuntime struct {
	kit.Runtime
	r kit.Repo
}

func (o oneRepoRuntime) Repos(context.Context, store.Page) ([]kit.Repo, store.Cursor, error) {
	return []kit.Repo{o.r}, "", nil
}
func (o oneRepoRuntime) Repo(context.Context, string) (kit.Repo, error) { return o.r, nil }

func ask(t *testing.T, r kit.Repo) *gen.IndexActivityResult {
	t.Helper()
	call := &kit.Call{Runtime: oneRepoRuntime{r: r}, Catalogue: &kit.Catalogue{}}
	res, err := activityOp(t.Context(), call, func(any) error { return nil })
	if err != nil {
		t.Fatalf("index.activity: %v", err)
	}
	out, ok := res.(*gen.IndexActivityResult)
	if !ok {
		t.Fatalf("result is %T", res)
	}
	if err := out.Validate(); err != nil {
		t.Fatalf("the result breaks the schema: %v", err)
	}
	return out
}

// The op returns the repository's own stage list and events, and fills the time it was last indexed when the model has none.
func TestActivityOpReturnsTheModel(t *testing.T) {
	t.Parallel()
	at := time.Unix(5000, 0).UTC()
	row := gen.IndexActivityRepo{
		RepoID: "r1", Name: "plain", State: gen.IndexRunStateIndexing, StartedAt: at,
		Stages: []gen.IndexActivityStage{{ID: "history", Title: "Read history", Status: gen.IndexStageStatusDone, Count: 2171, Unit: "commits"}},
		Events: []gen.IndexActivityEvent{{At: at, Text: "Started indexing"}},
	}
	got := ask(t, activityRepo{row: row, st: kit.Status{State: kit.StateIndexing}})
	if len(got.Repos) != 1 || got.Repos[0].Stages[0].Count != 2171 || got.Repos[0].Events[0].Text != "Started indexing" {
		t.Fatalf("result %+v, want the model's stages and events", got.Repos)
	}
}

// A repository without a model still answers, with its state and empty lists (never null).
func TestActivityOpWithoutAModel(t *testing.T) {
	t.Parallel()
	for state, want := range map[kit.RepoState]gen.IndexRunState{
		kit.StateIdle: gen.IndexRunStateIdle, kit.StatePaused: gen.IndexRunStatePaused, kit.StateOffline: gen.IndexRunStateOffline,
		kit.StateFailed: gen.IndexRunStateFailed, kit.StateIndexing: gen.IndexRunStateIndexing,
	} {
		got := ask(t, plainRepo{activityRepo{st: kit.Status{State: state}}})
		r := got.Repos[0]
		if r.State != want || r.Stages == nil || r.Events == nil || r.Name != "plain" {
			t.Errorf("%s: %+v, want state %s with empty lists", state, r, want)
		}
	}
}
