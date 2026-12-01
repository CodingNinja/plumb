package timeline

import (
	"context"
	"errors"
	"fmt"
	"reflect"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/live"
	"plumb.app/backend/internal/store"
)

// The index feed's entities repo.changes follows (store/records/index): a commit row per new or changed commit,
// and the rows of the documents of a snapshot.
const (
	entityCommit           = "commit"
	entityDocument         = "document"
	entitySnapshotDocument = "snapshot_document"
	entitySnapshot         = "snapshot"
	entityBurst            = "burst"
)

const (
	// maxPending bounds the commits waiting for their document records.
	maxPending = 256
	// maxTries is how many document changes a waiting commit is retried after before it is dropped.
	maxTries = 50
)

func changesTopic() kit.Topic {
	return kit.Topic{
		Pack: kit.CorePack, Version: version, Topic: gen.TopicRepoChanges,
		Source: func(rt kit.Runtime) session.TopicSource {
			return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
				p, ok := req.Params.(*gen.TimelineTopicParams)
				if !ok {
					return nil, fmt.Errorf("%w: params %T", gen.ErrInvalidParams, req.Params)
				}
				r, err := rt.Repo(ctx, p.Scope.RepoID)
				if err != nil {
					return nil, err
				}
				w := &watch{r: r, scope: p.Scope, pending: map[core.ObjectID]int{}}
				return w.topic().Source().Subscribe(ctx, req)
			})
		},
	}
}

// watch serves one repo.changes subscription. Its snapshot is the first page of timeline.list; a new commit that
// touches documents becomes a timeline.entry.added event of kind commit, and a change of the working tree's
// uncommitted documents one of kind working_tree (the same entry id each time, so a client replaces it; an entry
// with no documents says the working tree is clean again).
type watch struct {
	r     kit.Repo
	scope gen.Scope

	// lastWT is the working-tree docs last sent (or in the snapshot); nil while there are none.
	lastWT []gen.TimelineDocChange
	// pending are commits whose document records were not there yet, with the retries they have had.
	pending map[core.ObjectID]int
	order   []core.ObjectID
}

func (w *watch) topic() *live.FeedTopic {
	return &live.FeedTopic{
		Feed:     func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return w.r.Readers().Feed, nil },
		Key:      func(gen.TopicParams) (live.Filter, error) { return live.Filter{RepoID: w.r.ID().String()}, nil },
		Snapshot: w.snapshot,
		Map:      w.mapChange,
	}
}

func (w *watch) snapshot(ctx context.Context, _ *session.TopicRequest) (gen.TopicSnapshot, error) {
	snap, err := kit.ResolveScope(ctx, w.r, w.scope)
	if err != nil {
		return nil, err
	}
	limit := 50
	entries, next, err := listPage(ctx, w.r, core.DocUID{}, store.Page{Limit: limit})
	if err != nil {
		return nil, err
	}
	w.lastWT = nil
	if len(entries) > 0 && entries[0].Kind == kindWorkingTree {
		w.lastWT = entries[0].Docs
	}
	meta, err := kit.MetaOf(ctx, w.r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.TimelineListResult{Entries: entries, NextCursor: kit.EncodeCursor(gen.MethodTimelineList, next), Meta: meta}, nil
}

// mapChange turns one feed change into at most one event. A change of document records first retries the commits
// that were waiting for them.
func (w *watch) mapChange(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	switch c.EntityKind {
	case entityCommit:
		return w.commit(ctx, c)
	case entitySnapshotDocument, entitySnapshot:
		if ev, ok, err := w.workingTree(ctx, c); ok || err != nil {
			return ev, ok, err
		}
		return w.retry(ctx)
	case entityDocument, entityBurst:
		return w.retry(ctx)
	default:
		return live.Event{}, false, nil
	}
}

func (w *watch) commit(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	oid, err := core.ParseObjectID(c.EntityID)
	if err != nil {
		return live.Event{}, false, fmt.Errorf("feed entity %q: %w", c.EntityID, err)
	}
	return w.entry(ctx, oid)
}

// entry sends the commit's entry once every knowledge file of it maps to a document; until then the commit waits.
func (w *watch) entry(ctx context.Context, oid core.ObjectID) (live.Event, bool, error) {
	sc, err := w.r.Readers().Index.Commit(ctx, oid)
	if errors.Is(err, store.ErrNotFound) || err == nil && (!sc.Reachable || !sc.TouchesKnowledge) {
		w.forget(oid)
		return live.Event{}, false, nil
	}
	if err != nil {
		return live.Event{}, false, err
	}
	docs, complete, err := newReader(w.r).commitDocs(ctx, &sc)
	if err != nil {
		return live.Event{}, false, err
	}
	if !complete {
		w.wait(oid)
		return live.Event{}, false, nil
	}
	w.forget(oid)
	if len(docs) == 0 {
		return live.Event{}, false, nil
	}
	e := commitEntry(&sc, docs)
	return live.Event{Kind: gen.EventKindTimelineEntryAddedV1, Data: &e}, true, nil
}

// retry tries the waiting commits, oldest first, and sends the first that is complete now (the rest stay waiting
// and are tried on the next change).
func (w *watch) retry(ctx context.Context) (live.Event, bool, error) {
	for _, oid := range append([]core.ObjectID(nil), w.order...) {
		if w.pending[oid] >= maxTries {
			w.forget(oid)
			continue
		}
		w.pending[oid]++
		if ev, ok, err := w.entry(ctx, oid); ok || err != nil {
			return ev, ok, err
		}
	}
	return live.Event{}, false, nil
}

func (w *watch) wait(oid core.ObjectID) {
	if _, ok := w.pending[oid]; ok {
		return
	}
	if len(w.order) >= maxPending {
		w.forget(w.order[0])
	}
	w.pending[oid] = 0
	w.order = append(w.order, oid)
}

func (w *watch) forget(oid core.ObjectID) {
	if _, ok := w.pending[oid]; !ok {
		return
	}
	delete(w.pending, oid)
	for i, o := range w.order {
		if o == oid {
			w.order = append(w.order[:i], w.order[i+1:]...)
			break
		}
	}
}

// workingTree sends the working tree's entry when a change of the active worktree's snapshot altered its documents.
func (w *watch) workingTree(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	snap, err := kit.ResolveScope(ctx, w.r, gen.Scope{RepoID: w.r.ID().String(), Kind: gen.ScopeKindWorkingTree})
	if errors.Is(err, store.ErrNotFound) {
		return live.Event{}, false, nil
	}
	if err != nil {
		return live.Event{}, false, err
	}
	if c.ViewID != viewOf(&snap) {
		return live.Event{}, false, nil
	}
	e, ok, err := newReader(w.r).workingTree(ctx, core.DocUID{})
	if err != nil {
		return live.Event{}, false, err
	}
	if !ok {
		if len(w.lastWT) == 0 {
			return live.Event{}, false, nil
		}
		w.lastWT = nil
		e = gen.TimelineEntry{EntryID: workingTreeID, Kind: kindWorkingTree, At: snap.IndexedAt.UTC(), Docs: []gen.TimelineDocChange{}}
		return live.Event{Kind: gen.EventKindTimelineEntryAddedV1, Data: &e}, true, nil
	}
	if reflect.DeepEqual(w.lastWT, e.Docs) {
		return live.Event{}, false, nil
	}
	w.lastWT = e.Docs
	return live.Event{Kind: gen.EventKindTimelineEntryAddedV1, Data: &e}, true, nil
}

// viewOf is the change-feed view of the snapshot's rows.
func viewOf(snap *store.Snapshot) string {
	if snap.Default {
		return "primary"
	}
	return snap.Key.ViewID()
}
