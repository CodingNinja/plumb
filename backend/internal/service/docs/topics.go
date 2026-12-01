package docs

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"sync/atomic"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/live"
	"plumb.app/backend/internal/store"
)

// The index feed's entities these topics follow (store/records/index: EntityDocument, EntitySnapshotDocument,
// EntitySnapshot). A document row changes in its snapshot's view; the document's own record (paths, revisions) in
// the primary view.
const (
	entityDocument         = "document"
	entitySnapshotDocument = "snapshot_document"
	entitySnapshot         = "snapshot"
	primaryView            = "primary"
)

// catalogueCell holds the finished catalogue for a topic source, which is made before the catalogue exists
// (kit.Topic.OnBind sets it).
type catalogueCell struct{ p atomic.Pointer[kit.Catalogue] }

func (c *catalogueCell) bind(cat *kit.Catalogue) { c.p.Store(cat) }
func (c *catalogueCell) get() *kit.Catalogue     { return c.p.Load() }

func detailTopic() kit.Topic {
	cell := &catalogueCell{}
	return kit.Topic{
		Pack: kit.CorePack, Version: version, Topic: gen.TopicDocumentsDetail, OnBind: cell.bind,
		Source: func(rt kit.Runtime) session.TopicSource {
			return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
				p, ok := req.Params.(*gen.DocumentDetailTopicParams)
				if !ok {
					return nil, fmt.Errorf("%w: params %T", gen.ErrInvalidParams, req.Params)
				}
				uid, err := parseDoc(p.DocUID)
				if err != nil {
					return nil, err
				}
				r, err := rt.Repo(ctx, p.Scope.RepoID)
				if err != nil {
					return nil, err
				}
				w := &detailWatch{cat: cell.get(), r: r, scope: p.Scope, uid: uid}
				return w.topic().Source().Subscribe(ctx, req)
			})
		},
	}
}

func listTopic() kit.Topic {
	cell := &catalogueCell{}
	return kit.Topic{
		Pack: kit.CorePack, Version: version, Topic: gen.TopicDocumentsList, OnBind: cell.bind,
		Source: func(rt kit.Runtime) session.TopicSource {
			return session.TopicSourceFunc(func(ctx context.Context, req *session.TopicRequest) (*session.TopicStream, error) {
				p, ok := req.Params.(*gen.DocumentsListTopicParams)
				if !ok {
					return nil, fmt.Errorf("%w: params %T", gen.ErrInvalidParams, req.Params)
				}
				r, err := rt.Repo(ctx, p.Scope.RepoID)
				if err != nil {
					return nil, err
				}
				w := &listWatch{cat: cell.get(), r: r, scope: p.Scope}
				return w.topic().Source().Subscribe(ctx, req)
			})
		},
	}
}

// viewOf is the change-feed view the snapshot's rows are emitted in.
func viewOf(snap *store.Snapshot) string {
	if snap.Default {
		return primaryView
	}
	return snap.Key.ViewID()
}

// deletedIn is the commit named by a deletion event: the snapshot's tip, or "uncommitted" for a snapshot without
// one (a folder).
func deletedIn(snap *store.Snapshot) string {
	if snap.Tip.IsZero() {
		return "uncommitted"
	}
	return snap.Tip.String()
}

// detailWatch serves one documents.detail subscription: the snapshot is documents.get's result, and a change to the
// document's row, record or snapshot becomes document.content_changed (new content), document.updated (the detail
// changed otherwise) or document.deleted. It keeps the last detail it sent, so a change that alters nothing the
// detail shows sends nothing.
type detailWatch struct {
	cat   *kit.Catalogue
	r     kit.Repo
	scope gen.Scope
	uid   core.DocUID

	last *gen.DocumentDetail // nil while the document is not in the snapshot
	gone bool
	// now is the real document a provisional uid (p_) was replaced by, once a read found it (b2-19): the watch then
	// follows that document's changes too, so the subscription outlives the first scan's swap.
	now core.DocUID
}

// is reports whether a feed entity id names the watched document.
func (w *detailWatch) is(id string) bool {
	return id == w.uid.String() || !w.now.IsZero() && id == w.now.String()
}

func (w *detailWatch) topic() *live.FeedTopic {
	return &live.FeedTopic{
		Feed:     func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return w.r.Readers().Feed, nil },
		Key:      func(gen.TopicParams) (live.Filter, error) { return live.Filter{RepoID: w.r.ID().String()}, nil },
		Snapshot: w.snapshot,
		Map:      w.mapChange,
	}
}

// read builds the document's detail in its scope's current snapshot.
func (w *detailWatch) read(ctx context.Context) (*gen.DocumentDetail, error) {
	snap, err := kit.ResolveScope(ctx, w.r, w.scope)
	if err != nil {
		return nil, err
	}
	rec, err := byUID(ctx, w.r, &snap, w.uid)
	if err != nil {
		return nil, err
	}
	if kit.Moved(w.uid, &rec) {
		w.now = rec.Doc
	}
	return buildDetail(ctx, w.cat, w.r, &snap, &w.scope, &rec)
}

func (w *detailWatch) snapshot(ctx context.Context, _ *session.TopicRequest) (gen.TopicSnapshot, error) {
	d, err := w.read(ctx)
	if err != nil {
		return nil, err
	}
	w.last = d
	return d, nil
}

func (w *detailWatch) mapChange(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	snap, err := kit.ResolveScope(ctx, w.r, w.scope)
	if err != nil {
		return live.Event{}, false, err
	}
	view := viewOf(&snap)
	switch c.EntityKind {
	case entitySnapshotDocument:
		if !w.is(c.EntityID) || c.ViewID != view {
			return live.Event{}, false, nil
		}
	case entityDocument:
		if !w.is(c.EntityID) {
			return live.Event{}, false, nil
		}
	case entitySnapshot:
		if c.ViewID != view {
			return live.Event{}, false, nil
		}
	default:
		return live.Event{}, false, nil
	}
	d, err := w.read(ctx)
	if errors.Is(err, store.ErrNotFound) {
		if w.gone {
			return live.Event{}, false, nil
		}
		w.gone, w.last = true, nil
		return live.Event{Kind: gen.EventKindDocumentDeletedV1, Data: &gen.DocumentDeleted{DocUID: w.uid.String(), Commit: deletedIn(&snap)}}, true, nil
	}
	if err != nil {
		return live.Event{}, false, err
	}
	prev := w.last
	w.gone, w.last = false, d
	switch {
	case prev != nil && prev.ContentOid != d.ContentOid:
		return live.Event{Kind: gen.EventKindDocumentContentChangedV1, Data: &gen.DocumentContentChanged{DocUID: d.DocUID, ContentOid: d.ContentOid}}, true, nil
	case prev == nil || !sameDetail(prev, d):
		return live.Event{Kind: gen.EventKindDocumentUpdatedV1, Data: d}, true, nil
	}
	return live.Event{}, false, nil
}

// sameDetail compares two details apart from their _meta (the generation moves with every index change).
func sameDetail(a, b *gen.DocumentDetail) bool {
	x, y := *a, *b
	x.Meta, y.Meta = gen.ResultMeta{}, gen.ResultMeta{}
	return reflect.DeepEqual(&x, &y)
}

// listWatch serves one documents.list subscription: the snapshot is the first page of documents.list, and a
// document row changing in the scope's snapshot becomes document.listed (the whole row) or document.removed.
type listWatch struct {
	cat   *kit.Catalogue
	r     kit.Repo
	scope gen.Scope
}

func (w *listWatch) topic() *live.FeedTopic {
	return &live.FeedTopic{
		Feed:     func(context.Context, *session.TopicRequest) (store.ChangeFeed, error) { return w.r.Readers().Feed, nil },
		Key:      func(gen.TopicParams) (live.Filter, error) { return live.Filter{RepoID: w.r.ID().String()}, nil },
		Snapshot: w.snapshot,
		Map:      w.mapChange,
	}
}

func (w *listWatch) snapshot(ctx context.Context, _ *session.TopicRequest) (gen.TopicSnapshot, error) {
	snap, err := kit.ResolveScope(ctx, w.r, w.scope)
	if err != nil {
		return nil, err
	}
	limit := store.DefaultLimit
	if w.cat != nil {
		if l, ok := w.cat.Limits(gen.MethodDocumentsList); ok {
			limit = l.Default
		}
	}
	items, next, err := listPage(ctx, w.cat, w.r, &snap, &gen.DocumentsListParams{Scope: w.scope}, store.Page{Limit: limit})
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, w.r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.DocumentsListResult{Items: items, NextCursor: kit.EncodeCursor(gen.MethodDocumentsList, next), Meta: meta}, nil
}

func (w *listWatch) mapChange(ctx context.Context, c *store.Change) (live.Event, bool, error) {
	if c.EntityKind != entitySnapshotDocument {
		return live.Event{}, false, nil
	}
	snap, err := kit.ResolveScope(ctx, w.r, w.scope)
	if err != nil {
		return live.Event{}, false, err
	}
	if c.ViewID != viewOf(&snap) {
		return live.Event{}, false, nil
	}
	removed := live.Event{Kind: gen.EventKindDocumentRemovedV1, Data: &gen.DocumentDeleted{DocUID: c.EntityID, Commit: deletedIn(&snap)}}
	if c.Op == store.OpDelete {
		return removed, true, nil
	}
	uid, err := core.ParseDocUID(c.EntityID)
	if err != nil {
		return live.Event{}, false, fmt.Errorf("feed entity %q: %w", c.EntityID, err)
	}
	rec, err := byUID(ctx, w.r, &snap, uid)
	if errors.Is(err, store.ErrNotFound) || err == nil && rec.Status == store.FileTombstone {
		return removed, true, nil
	}
	if err != nil {
		return live.Event{}, false, err
	}
	rows := make([]gen.DocumentRow, 1)
	if rows[0], err = newReader(w.r, &snap).row(ctx, &rec); err != nil {
		return live.Event{}, false, err
	}
	if err := enrichRows(ctx, w.cat, w.r, &snap, rows); err != nil {
		return live.Event{}, false, err
	}
	return live.Event{Kind: gen.EventKindDocumentListedV1, Data: &rows[0]}, true, nil
}
