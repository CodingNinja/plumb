// Package knowledgesearch serves knowledge.search (APP_DESIGN §12.2.1): exact search over the repository's
// documents and sections, with the target snapshot's documents as the visibility filter. The projection it reads
// is content-addressed and shared by every snapshot (AM1 S2), so which hits a snapshot may see is decided here, in
// Go, never in the index. Before a query the projection is caught up with the snapshot's contents (indexer/searchproj,
// bounded per call).
package knowledgesearch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/searchproj"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

const (
	version      = "1"
	defaultLimit = 10
	// overfetch is how many hits are asked of the index per hit wanted: some belong to documents the snapshot does
	// not have and are dropped by the visibility filter.
	overfetch = 4
)

// Contributions are the constructors service.Register takes: knowledge.search, knowledge.recordPick and knowledge.understand.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodKnowledgeSearch, Handler: searchOp}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodKnowledgeRecordPick, Handler: recordPickOp}
		},
		func() kit.Contribution {
			return kit.Op{Pack: kit.CorePack, Version: version, Method: gen.MethodKnowledgeUnderstand, Handler: understandOp}
		},
	}
}

func searchOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeSearchParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if !strings.ContainsFunc(p.Query, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }) {
		return nil, fmt.Errorf("%w: query needs at least one word", gen.ErrInvalidParams)
	}
	limit := int(p.Limit)
	if limit == 0 {
		limit = defaultLimit
	}
	t, err := knowledge.Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	idx, err := searchIndexOf(t.Repo)
	if err != nil {
		return nil, err
	}
	v, err := viewOf(ctx, &t)
	if err != nil {
		return nil, err
	}
	cn := namesOf(t.Repo.ID().String())
	if err := v.catchUp(ctx, projectorDeps(&t, idx, call), cn, call); err != nil {
		return nil, err
	}
	picks := picksFor(ctx, call, t.Repo.ID().String(), p.Query)
	results, err := run(ctx, &t, v, cn, idx, &p, limit, picks)
	if err != nil {
		return nil, err
	}
	markRefuted(ctx, call, &t, results)
	res := &gen.KnowledgeSearchResult{
		Index: knowledge.Envelope(&t), Trust: gen.TrustNotice, ModeUsed: gen.KnowledgeSearchModeExact, Results: results,
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// searchIndexOf finds the repository's search projection: the index handle itself when it is one (kit.As), else
// the one the repository's index file opens.
func searchIndexOf(r kit.Repo) (store.SearchIndex, error) {
	if s, ok := kit.As[store.SearchIndex](r.Index()); ok {
		return s, nil
	}
	if f, ok := kit.As[interface{ IndexFile() *files.IndexFile }](r); ok {
		return recindex.NewSearch(f.IndexFile().DB())
	}
	return nil, fmt.Errorf("%w: this repository has no search index", store.ErrNotFound)
}

func projectorDeps(t *knowledge.Target, idx store.SearchIndex, call *kit.Call) *searchproj.Deps {
	worktree := ""
	if k := t.Snapshot.Key.Kind; k == store.SnapshotWorktree || k == store.SnapshotFolder {
		worktree = t.WorktreeRoot
	}
	return &searchproj.Deps{
		Key: t.Repo.ID().String(), Index: idx, Contents: t.Repo.Readers().Contents,
		Blobs: searchproj.FromSource(t.Repo.Source(), worktree), Clock: call.Runtime.Clock(), Log: call.Log,
	}
}

// snapshotDocs lists the documents the target's snapshot has (a tombstone has none). The provisional documents of a
// first scan are left out until the full extraction replaces them: their content is a 4 KB preview (size 0) that is
// never projected, so the catch-up would read each blob on every search only to skip it, and a hit on the same
// content elsewhere would name a p_ id that is about to be replaced.
func snapshotDocs(ctx context.Context, t *knowledge.Target) ([]store.SnapshotDocumentRecord, error) {
	var out []store.SnapshotDocumentRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := t.Repo.Readers().Documents.SnapshotDocuments(ctx, t.Snapshot.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if rows[i].Status == store.FileTombstone || rows[i].Content.IsZero() {
				continue
			}
			prov, err := provisional(ctx, t.Repo.Readers().Contents.Content, &rows[i])
			if err != nil {
				return nil, err
			}
			if !prov {
				out = append(out, rows[i])
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// provisional reports whether row is a first scan's provisional document: a p_ document whose content is still the
// preview row (content.PreviewAdapter, size 0). Only p_ rows cost a lookup; an untracked file's p_ document has a
// fully extracted content and stays.
func provisional(ctx context.Context, contentOf func(context.Context, core.ContentOID) (store.ContentRecord, error), row *store.SnapshotDocumentRecord) (bool, error) {
	if row.Doc.Kind() != core.DocProvisional {
		return false, nil
	}
	rec, err := contentOf(ctx, row.Content)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return false, nil // the projection skips it too
	case err != nil:
		return false, err
	}
	return rec.AdapterID == content.PreviewAdapter && rec.ByteSize == 0, nil
}

func sectionsOf(ctx context.Context, t *knowledge.Target, oid core.ContentOID) ([]store.SectionRecord, error) {
	var out []store.SectionRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := t.Repo.Readers().Contents.Sections(ctx, oid, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}
