package knowledgesearch

import (
	"context"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

// authorityOrder is the order min_authority speaks of, strongest first (the catalogue's words).
var authorityOrder = []gen.AuthorityLabel{
	gen.AuthorityLabelSourceOfTruth, gen.AuthorityLabelCurrent, gen.AuthorityLabelProposal,
	gen.AuthorityLabelWorkingNotes, gen.AuthorityLabelHistorical, gen.AuthorityLabelSuperseded,
}

// authorityReader is what the score store offers for one document's authority label.
type authorityReader interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}

// docFilter answers whether a document of the view passes the intent and min_authority parameters. Both absent: it
// is nil and nothing is filtered. A system, decision or idea is not a document with an intent or an authority, so
// it passes only when neither parameter is given (as with path_prefix).
type docFilter struct {
	v       *view
	intents map[string]bool
	allowed []bool // per view document; filled once for min_authority
}

// newDocFilter builds the filter for p, or nil when p asks for neither. Authority labels are read once per search,
// and only when min_authority is given. A document the engines have not labelled is of unknown authority and does
// not pass a minimum.
func newDocFilter(ctx context.Context, t *knowledge.Target, v *view, p *gen.KnowledgeSearchParams) (*docFilter, error) {
	minRank := slices.Index(authorityOrder, p.MinAuthority) // -1: absent or "unknown"
	if len(p.Intent) == 0 && minRank < 0 {
		return nil, nil
	}
	f := &docFilter{v: v}
	if len(p.Intent) > 0 {
		f.intents = make(map[string]bool, len(p.Intent))
		for _, in := range p.Intent {
			f.intents[string(in)] = true
		}
	}
	if minRank < 0 {
		return f, nil
	}
	f.allowed = make([]bool, len(v.docs))
	lr, ok := authorityReaderOf(t.Repo)
	if !ok {
		return f, nil // no labels to read: nothing is known to be trusted enough
	}
	// Labels may be derived for the default branch's snapshot only: a working copy without labels of its own reads
	// the default copy's.
	keys := []store.SnapshotKey{t.Snapshot.Key}
	if t.Snapshot.Key.Kind != store.SnapshotBranch {
		if def, err := kit.ResolveScope(ctx, t.Repo, gen.Scope{RepoID: t.Repo.ID().String(), Kind: gen.ScopeKindDefault}); err == nil && def.Key != keys[0] {
			keys = append(keys, def.Key)
		}
	}
	for i := range v.docs {
		var l store.AuthorityLabel
		var found bool
		for _, key := range keys {
			var err error
			if l, found, err = lr.AuthorityLabelOf(ctx, key, v.docs[i].Doc); err != nil {
				return nil, err
			} else if found {
				break
			}
		}
		if found {
			if r := slices.Index(authorityOrder, gen.AuthorityLabel(l.Label)); r >= 0 && r <= minRank {
				f.allowed[i] = true
			}
		}
	}
	return f, nil
}

// keep reports whether the document with the view index doc passes (-1: not a document).
func (f *docFilter) keep(doc int) bool {
	if f == nil {
		return true
	}
	if doc < 0 || doc >= len(f.v.docs) {
		return false
	}
	if f.intents != nil && !f.intents[f.v.docs[doc].Intent] {
		return false
	}
	return f.allowed == nil || f.allowed[doc]
}

// authorityReaderOf finds the repository's authority labels: the score store the index file opens, or the index handle
// itself when it reads them.
func authorityReaderOf(r kit.Repo) (authorityReader, bool) {
	if lr, ok := kit.As[authorityReader](r.Index()); ok {
		return lr, true
	}
	if f, ok := kit.As[interface{ IndexFile() *files.IndexFile }](r); ok {
		if s, err := recindex.NewScores(f.IndexFile().DB(), r.ID().String()); err == nil {
			return s, true
		}
	}
	return nil, false
}
