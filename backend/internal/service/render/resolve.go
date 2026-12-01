package render

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/suggest"
	"plumb.app/backend/internal/store"
)

// maxCandidates is the protocol's limit on a resolution's candidate paths.
const maxCandidates = 20

// resolutions reads the stored resolutions of a content's links in the snapshot, by link ordinal. An overlay stores
// only the resolutions written for it, so a content it does not hold is read from its base.
func resolutions(ctx context.Context, r kit.Repo, snap *store.Snapshot, oid core.ContentOID) (map[int]store.LinkResolution, error) {
	keys := []store.SnapshotKey{snap.Key}
	if snap.Base != nil {
		keys = append(keys, *snap.Base)
	}
	for _, key := range keys {
		out := map[int]store.LinkResolution{}
		for page := (store.Page{}).Normalize(); ; {
			rs, next, err := r.Readers().Resolutions.ResolutionsFor(ctx, key, oid, page)
			if errors.Is(err, store.ErrNotFound) { // the snapshot has stored no resolutions
				break
			}
			if err != nil {
				return nil, fmt.Errorf("link resolutions: %w", err)
			}
			for i := range rs {
				out[rs[i].Link.Ordinal] = rs[i]
			}
			if next == "" {
				break
			}
			page.Cursor = next
		}
		if len(out) > 0 {
			return out, nil
		}
	}
	return map[int]store.LinkResolution{}, nil
}

// resolver maps each link the parser found to the stored resolution of the link with the same ordinal (the index
// stores a content's links in the parser's order). A link with no stored resolution (the index has not resolved it
// yet) shows as unchecked, which draws no underline, rather than as a broken one.
func resolver(d *doc.ParsedDocument, res map[int]store.LinkResolution, probable probableFunc) func(*doc.Link) gen.LinkResolution {
	ordinal := make(map[*doc.Link]int, len(d.Links))
	for i := range d.Links {
		ordinal[&d.Links[i]] = i
	}
	return func(l *doc.Link) gen.LinkResolution {
		i, ok := ordinal[l]
		if !ok {
			return unchecked(l)
		}
		sr, ok := res[i]
		if !ok {
			return unchecked(l)
		}
		out := resolutionOf(l, &sr)
		if probable != nil && wantsProbable(l, &out) {
			out.Probable = probable(l.Destination)
		}
		return out
	}
}

// probableFunc ranks the files an unresolved link target probably means; nil when none comes close.
type probableFunc func(target string) *gen.LinkSuggestion

// probableFor is the render's probable-file ranker for one document (b2-41): the snapshot's name index plus the
// document's other resolved links, without co-change or surrounding text (links.suggest adds those on hover). A
// failure leaves links without a suggestion rather than failing the render.
func probableFor(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord, res map[int]store.LinkResolution) probableFunc {
	linked := suggest.LinkedFrom(res)
	return func(target string) *gen.LinkSuggestion {
		cands, err := suggest.Rank(ctx, r, snap, &suggest.Request{Doc: *rec, Target: target, Linked: linked})
		if err != nil || len(cands) == 0 {
			return nil
		}
		s := suggest.Suggestion(&cands[0], suggest.DocAt(ctx, r, snap, cands[0].Path))
		return &s
	}
}

// wantsProbable reports whether a resolution is a file link Plumb could not place: missing (and not renamed) or
// ambiguous, and not a symbol or command mention.
func wantsProbable(l *doc.Link, out *gen.LinkResolution) bool {
	if l.IsExternal || l.Kind == doc.LinkSymbolMention || l.Kind == doc.LinkURLMention ||
		l.Kind == doc.LinkCommandMention || out.Symbol != "" {
		return false
	}
	return out.Status == gen.LinkStatusMissingFile || out.Status == gen.LinkStatusAmbiguous
}

func unchecked(l *doc.Link) gen.LinkResolution {
	out := gen.LinkResolution{Status: gen.LinkStatusExternalUnchecked}
	if l.IsExternal {
		out.URL = l.Destination
	}
	return out
}

// resolutionOf is the protocol form of a stored resolution: a missing file whose lineage knows a new path is
// renamed, and the external outcomes (which Plumb does not check) are all external_unchecked.
func resolutionOf(l *doc.Link, sr *store.LinkResolution) gen.LinkResolution {
	out := gen.LinkResolution{Status: gen.LinkStatus(sr.Status), Symbol: sr.TargetSymbolKey, Anchor: l.TargetAnchor}
	switch sr.Status {
	case store.LinkExternalUnchecked, store.LinkExternalOK, store.LinkExternalBroken:
		out.Status, out.Anchor = gen.LinkStatusExternalUnchecked, ""
		if l.IsExternal {
			out.URL = l.Destination
		}
	case store.LinkMissingFile:
		if !sr.RenamedTo.IsZero() {
			out.Status, out.RenamedTo = gen.LinkStatusRenamed, sr.RenamedTo.String()
		}
	case store.LinkOK, store.LinkOKNotCheckedOut, store.LinkMissingAnchor, store.LinkCaseMismatch, store.LinkAmbiguous,
		store.LinkOutsideRepo, store.LinkIgnoredTarget, store.LinkMissingSymbol, store.LinkMissingCommand:
	}
	if !sr.TargetDoc.IsZero() {
		out.DocUID = sr.TargetDoc.String()
	}
	if !sr.TargetFile.IsZero() {
		out.Path = sr.TargetFile.String()
	}
	if len(sr.Candidates) > 0 {
		out.Candidates = append([]string(nil), sr.Candidates[:min(len(sr.Candidates), maxCandidates)]...)
	}
	return out
}
