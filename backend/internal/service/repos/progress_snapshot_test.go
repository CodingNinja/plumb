package repos

import (
	"context"
	"log/slog"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type fakeRepo struct {
	kit.Repo
	st kit.Status
}

func (f fakeRepo) ID() repo.RepoID    { return repo.RepoID{} }
func (f fakeRepo) Status() kit.Status { return f.st }

type fakeListener struct{ ch chan kit.Event }

func (f fakeListener) C() <-chan kit.Event { return f.ch }
func (fakeListener) Lost() bool            { return false }
func (fakeListener) Close()                {}

type fakeRuntime struct {
	kit.Runtime
	r fakeRepo
}

func (f fakeRuntime) Repos(context.Context, store.Page) ([]kit.Repo, store.Cursor, error) {
	return []kit.Repo{f.r}, "", nil
}
func (f fakeRuntime) Repo(context.Context, string) (kit.Repo, error) { return f.r, nil }
func (fakeRuntime) Logger() *slog.Logger                             { return slog.New(slog.DiscardHandler) }
func (f fakeRuntime) Events() kit.Events                             { return fakeEvents{} }

type fakeEvents struct{ kit.Events }

func (fakeEvents) Listen(gen.Topic, string) kit.Listener { return fakeListener{make(chan kit.Event)} }

func progressSnapshot(t *testing.T, st kit.Status) *gen.IndexProgressSnapshot {
	t.Helper()
	src := progressTopic(fakeRuntime{r: fakeRepo{st: st}})
	stream, err := src.Subscribe(t.Context(), &session.TopicRequest{Topic: gen.TopicIndexProgress, Params: &gen.IndexProgressTopicParams{}})
	if err != nil {
		t.Fatalf("subscribe: %v", err)
	}
	defer stream.Release()
	snap, ok := stream.Snapshot.(*gen.IndexProgressSnapshot)
	if !ok {
		t.Fatalf("snapshot is %T", stream.Snapshot)
	}
	return snap
}

// A client that subscribes while a repository is being indexed starts from its current phase and counts.
func TestProgressSnapshotCarriesTheCurrentCounts(t *testing.T) {
	t.Parallel()
	snap := progressSnapshot(t, kit.Status{State: kit.StateIndexing, Phase: string(gen.IndexPhaseParse), Done: 412, Total: 2300})
	if len(snap.Running) != 1 {
		t.Fatalf("running = %+v, want the one indexing repository", snap.Running)
	}
	if got := snap.Running[0]; got.Phase != gen.IndexPhaseParse || got.Done != 412 || got.Total != 2300 {
		t.Fatalf("running[0] = %+v, want parse 412 of 2300", got)
	}
}

// A job phase that is not a protocol phase (the job names, "cold") reads as identify; an idle repository is not listed.
func TestProgressSnapshotNamesUnknownPhasesAndSkipsIdle(t *testing.T) {
	t.Parallel()
	snap := progressSnapshot(t, kit.Status{State: kit.StateIndexing, Phase: "cold"})
	if len(snap.Running) != 1 || snap.Running[0].Phase != gen.IndexPhaseIdentify || snap.Running[0].Total != 0 {
		t.Fatalf("running = %+v, want identify with an unknown total", snap.Running)
	}
	if idle := progressSnapshot(t, kit.Status{State: kit.StateIdle}); len(idle.Running) != 0 {
		t.Fatalf("an idle repository is listed: %+v", idle.Running)
	}
}
