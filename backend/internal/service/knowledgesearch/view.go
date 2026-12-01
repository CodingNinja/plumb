package knowledgesearch

import (
	"context"
	"errors"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/searchproj"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
)

// item is a system, decision or idea of a snapshot: what a name hit of that kind opens.
type item struct {
	kind  nameKind
	key   string
	title string
	info  itemInfo // what knowledge.understand answers from (understand_vocab.go)
}

// view is what a search needs from one snapshot, read once per snapshot state instead of on every keystroke: its
// documents, their paths as names, its systems, decisions and ideas as names, and which projected contents it holds.
// It is keyed by the snapshot's key, tip, generation and index time, so any publish makes a new one.
type view struct {
	key    viewKey
	docs   []store.SnapshotDocumentRecord
	byOID  map[core.ContentOID]int // first document with the content
	exact  map[docKey]int          // the document with the content at the path
	paths  names                   // owner = document index
	items  []item
	itemNm names // owner = item index

	mu       sync.Mutex
	caughtUp bool            // the projection held every content when last caught up
	probe    core.ContentOID // one content that was projected then: if it is gone, the projection was cleared
	hasProbe bool

	vocabOnce sync.Once
	vocab     *vocab // knowledge.understand's vocabulary, built on first use from items (understand_vocab.go)
	capped    bool   // a list hit itemsCap or could not be read
}

type docKey struct {
	oid  core.ContentOID
	path string
}

type viewKey struct {
	repo      string
	snap      store.SnapshotKey
	tip       core.ObjectID
	gen       int64
	indexedAt int64
}

// views keeps the last few snapshot views (one per window or agent typically).
var views struct {
	sync.Mutex
	list []*view
}

const maxViews = 8

// itemsCap bounds the systems, decisions and ideas read per snapshot (the palette's catalog reads as many).
const itemsCap = 5000

func viewOf(ctx context.Context, t *knowledge.Target) (*view, error) {
	k := viewKey{
		repo: t.Repo.ID().String(), snap: t.Snapshot.Key, tip: t.Snapshot.Tip, gen: t.Snapshot.Generation,
		indexedAt: t.Snapshot.IndexedAt.UnixNano(),
	}
	views.Lock()
	for i, v := range views.list {
		if v.key == k {
			views.list = append(append([]*view{v}, views.list[:i]...), views.list[i+1:]...)
			views.Unlock()
			return v, nil
		}
	}
	views.Unlock()

	docs, err := snapshotDocs(ctx, t)
	if err != nil {
		return nil, err
	}
	v := &view{key: k, docs: docs, byOID: make(map[core.ContentOID]int, len(docs)), exact: make(map[docKey]int, len(docs))}
	for i := range docs {
		v.exact[docKey{docs[i].Content, docs[i].Path.String()}] = i
		if _, ok := v.byOID[docs[i].Content]; !ok {
			v.byOID[docs[i].Content] = i
		}
		v.paths.add(nkPath, docs[i].Path.String(), uint32(i), -1, 0)
	}
	v.items, v.capped = snapshotItems(ctx, t)
	for i, it := range v.items {
		v.itemNm.add(it.kind, it.title, uint32(i), -1, 0)
	}
	views.Lock()
	views.list = append([]*view{v}, views.list...)
	if len(views.list) > maxViews {
		views.list = views.list[:maxViews]
	}
	views.Unlock()
	return v, nil
}

// catchUp brings the projection and the repository's name index up to the view's documents. Once a catch-up has
// left nothing to project, later searches of the same view skip it, as long as the projection still holds the
// content that was checked then (one indexed lookup): a projection that was cleared meanwhile (searchproj.Rebuild)
// is projected again by the next search instead of answering from what little is left.
func (v *view) catchUp(ctx context.Context, deps *searchproj.Deps, cn *contentNames, call *kit.Call) error {
	v.mu.Lock()
	defer v.mu.Unlock()
	if v.caughtUp {
		if !v.hasProbe {
			return nil
		}
		have, err := deps.Index.Projected(ctx, []core.ContentOID{v.probe})
		if err != nil {
			return err
		}
		if have[v.probe] {
			return nil
		}
		v.caughtUp, v.hasProbe = false, false
	}
	list := make([]searchproj.Doc, 0, len(v.docs))
	oids := make([]core.ContentOID, 0, len(v.docs))
	for i := range v.docs {
		list = append(list, searchproj.Doc{Path: v.docs[i].Path, Content: v.docs[i].Content})
		oids = append(oids, v.docs[i].Content)
	}
	prog, err := searchproj.CatchUp(ctx, deps, list)
	if err != nil {
		return err
	}
	if prog.Remaining > 0 {
		// The result's index info has no field for it: the answer is what is projected so far (the next search goes on).
		call.Log.InfoContext(ctx, "knowledge.search: projection still catching up", "remaining", prog.Remaining)
	}
	if err := cn.ensure(ctx, deps.Index, oids, prog.Projected > 0); err != nil {
		return err
	}
	v.caughtUp = prog.Remaining == 0
	if v.caughtUp && !v.hasProbe && len(oids) > 0 {
		have, err := deps.Index.Projected(ctx, oids[:min(len(oids), store.MaxLimit)])
		if err != nil {
			return err
		}
		for _, oid := range oids[:min(len(oids), store.MaxLimit)] {
			if have[oid] {
				v.probe, v.hasProbe = oid, true
				break
			}
		}
	}
	return nil
}

// snapshotItems reads the snapshot's systems, decisions and ideas, when the repository serves them. A reader that
// fails leaves its kind out (the text search still answers); the palette's catalog shows the same rows.
func snapshotItems(ctx context.Context, t *knowledge.Target) (out []item, capped bool) {
	key := t.Snapshot.Key
	if sr, ok := kit.As[store.SubsystemReader](t.Repo.Index()); ok {
		capped = pages(ctx, func(p store.Page) (int, store.Cursor, error) {
			rows, next, err := sr.Subsystems(ctx, key, p)
			for i := range rows {
				out = append(out, item{kind: nkSystem, key: rows[i].Key, title: rows[i].Title, info: systemInfo(&rows[i])})
			}
			return len(rows), next, err
		}) != nil || capped
	}
	if dr, ok := kit.As[store.DecisionReader](t.Repo.Index()); ok {
		capped = pages(ctx, func(p store.Page) (int, store.Cursor, error) {
			rows, next, err := dr.Visible(ctx, key, store.DecisionFilter{}, p)
			for i := range rows {
				out = append(out, item{kind: nkDecision, key: rows[i].Key, title: rows[i].Title, info: decisionInfo(&rows[i])})
			}
			return len(rows), next, err
		}) != nil || capped
		capped = pages(ctx, func(p store.Page) (int, store.Cursor, error) {
			rows, next, err := dr.Ideas(ctx, key, store.IdeaFilter{}, p)
			for i := range rows {
				out = append(out, item{kind: nkIdea, key: rows[i].Key, title: rows[i].Title, info: ideaInfo(&rows[i])})
			}
			return len(rows), next, err
		}) != nil || capped
	}
	return out, capped
}

func pages(ctx context.Context, read func(store.Page) (int, store.Cursor, error)) error {
	page := (store.Page{}).Normalize()
	for n := 0; n < itemsCap; {
		got, next, err := read(page)
		if err != nil {
			return err
		}
		n += got
		if next == "" || ctx.Err() != nil {
			return ctx.Err()
		}
		page.Cursor = next
	}
	return errItemsCapped
}

// errItemsCapped says a list was cut at itemsCap (knowledge.understand then reports its counts as partial).
var errItemsCapped = errors.New("knowledgesearch: list cut at the item cap")
