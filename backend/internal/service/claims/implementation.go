package claims

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	implementationDefault, implementationMax = 50, 200
	// peekLines is how many lines of a file the first items carry; peekItems how many items get one.
	peekLines, peekItems = 8, 20
	peekMaxBytes         = 256 << 10
)

// implementationOp is documents.implementation, the Thread: the source files (and symbols) the document or one of its
// sections points at, ranked by how often it does, then the subsystem the document sits in.
func implementationOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsImplementationParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	offset, err := strconv.Atoi(string(page.Cursor))
	if page.Cursor != "" && (err != nil || offset < 0) {
		return nil, fmt.Errorf("%w: cursor", store.ErrInvalidCursor)
	}
	uid, err := core.ParseDocUID(p.DocUID)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, docUIDField, err)
	}
	rec, err := docIn(ctx, r, &snap, uid)
	if err != nil {
		return nil, err
	}
	items, _, err := implementationOf(ctx, r, &snap, &rec, p.Anchor, true)
	if err != nil {
		return nil, err
	}
	if offset > len(items) {
		return nil, fmt.Errorf("%w: cursor is beyond the end of the implementation", store.ErrInvalidCursor)
	}
	end := min(offset+page.Limit, len(items))
	res := &gen.ImplementationResult{Anchor: p.Anchor, Items: items[offset:end]}
	if end < len(items) {
		res.NextCursor = call.Next(store.Cursor(strconv.Itoa(end)))
	}
	for i := range res.Items {
		if i < peekItems {
			addPeek(ctx, r, &snap, &res.Items[i])
		}
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}

// tally is how often the document points at one file or symbol, and the blocks that do.
type tally struct {
	path, symbol string
	n            int
	offsets      []int
}

// implementationOf lists the items of the document, or of the section the anchor names, ranked from 1 (with the ids of the blocks that point at each, when withBlocks); "known"
// is false when no engine has produced anything the list could be built from (no resolved links and no subsystems),
// so a caller must not present its length as a count.
func implementationOf(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord, anchor string, withBlocks bool) (items []gen.ImplementationItem, known bool, err error) {
	items = []gen.ImplementationItem{}
	cs := r.Readers().Contents
	links, err := allPages(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) { return cs.Links(ctx, rec.Content, p) })
	if err != nil {
		return nil, false, err
	}
	ress, err := allPages(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return r.Readers().Resolutions.ResolutionsFor(ctx, snap.Key, rec.Content, p)
	})
	if err != nil {
		return nil, false, err
	}
	byOrdinal := map[int]*store.LinkResolution{}
	for i := range ress {
		byOrdinal[ress[i].Link.Ordinal] = &ress[i]
	}
	inSection, err := sectionFilter(ctx, cs, rec.Content, anchor)
	if err != nil {
		return nil, false, err
	}
	var order []*tally
	index := map[[2]string]*tally{}
	for i := range links {
		l := &links[i]
		res := byOrdinal[l.Key.Ordinal]
		if res == nil || l.IsExternal || !inSection(l.SectionOrdinal) {
			continue
		}
		path, symbol, ok := targetOf(res)
		if !ok {
			continue
		}
		k := [2]string{path, symbol}
		t := index[k]
		if t == nil {
			t = &tally{path: path, symbol: symbol}
			index[k] = t
			order = append(order, t)
		}
		t.n++
		t.offsets = append(t.offsets, l.StartByte)
	}
	slices.SortStableFunc(order, func(a, b *tally) int {
		if a.n != b.n {
			return b.n - a.n
		}
		return strings.Compare(a.path+"\x00"+a.symbol, b.path+"\x00"+b.symbol)
	})
	var rd *rendered
	if withBlocks && len(order) > 0 {
		// The block ids are an extra: a document that does not render still lists its files.
		if rd, err = render(ctx, r, snap, rec); err != nil {
			rd = nil
		}
	}
	for _, t := range order {
		it := gen.ImplementationItem{
			Rank: int64(len(items) + 1), TargetKind: gen.TargetKindFile, Path: t.path, Symbol: t.symbol, Tier: gen.RelationshipTierDirect,
			Basis: gen.BasisObserved, ChangedHunks: []gen.DiffHunk{}, BlockIds: []string{},
			Derivation: &gen.Derivation{Basis: gen.BasisObserved, RuleID: "link.resolved", RuleVersion: 1, Inputs: []string{rec.Path.String()}},
		}
		if t.symbol != "" {
			it.TargetKind = gen.TargetKindSymbol
		}
		if rd != nil {
			for _, off := range t.offsets {
				if id := rd.blockAtOffset(off); id != "" && !slices.Contains(it.BlockIds, id) {
					it.BlockIds = append(it.BlockIds, id)
				}
			}
		}
		items = append(items, it)
	}
	known = len(links) > 0
	if anchor == "" {
		sub, ok, err := subsystemItem(ctx, r, snap, rec)
		if err != nil {
			return nil, false, err
		}
		if ok {
			sub.Rank = int64(len(items) + 1)
			items = append(items, sub)
			known = true
		}
	}
	return items, known, nil
}

// targetOf is the file (and symbol) a resolved link points at: a source file that exists, not a document or a URL.
func targetOf(res *store.LinkResolution) (path, symbol string, ok bool) {
	if res.Status != store.LinkOK && res.Status != store.LinkOKNotCheckedOut {
		return "", "", false
	}
	if res.TargetSymbolKey != "" {
		if i := strings.LastIndex(res.TargetSymbolKey, "::"); i > 0 {
			return res.TargetSymbolKey[:i], res.TargetSymbolKey[i+2:], true
		}
	}
	if res.TargetFile.IsZero() || !res.TargetDoc.IsZero() {
		return "", "", false
	}
	return res.TargetFile.String(), "", true
}

// sectionFilter reports whether a link's section ordinal lies in the section the anchor names or below it; every
// link passes when the anchor is empty. An anchor the document does not have is invalid_params.
func sectionFilter(ctx context.Context, cs store.ContentReader, content core.ContentOID, anchor string) (func(int) bool, error) {
	if anchor == "" {
		return func(int) bool { return true }, nil
	}
	secs, err := allPages(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) { return cs.Sections(ctx, content, p) })
	if err != nil {
		return nil, err
	}
	parent := map[int]int{}
	target, found := -1, false
	for i := range secs {
		parent[secs[i].Ordinal] = secs[i].ParentOrdinal
		if !found && secs[i].Anchor == anchor {
			target, found = secs[i].Ordinal, true
		}
	}
	if !found {
		return nil, fmt.Errorf("%w: anchor: the document has no section %q", gen.ErrInvalidParams, anchor)
	}
	return func(ord int) bool {
		for hops := 0; hops <= len(secs); hops++ {
			if ord == target {
				return true
			}
			next, ok := parent[ord]
			if !ok || next == ord {
				return false
			}
			ord = next
		}
		return false
	}, nil
}

// subsystemItem is the subsystem whose root holds the document, as an item at the subsystem's first root.
func subsystemItem(ctx context.Context, r kit.Repo, snap *store.Snapshot, rec *store.SnapshotDocumentRecord) (gen.ImplementationItem, bool, error) {
	sr, err := subsystemReader(r)
	if err != nil {
		return gen.ImplementationItem{}, false, err
	}
	sub, ok, err := sr.SubsystemOf(ctx, snap.Key, rec.Path.String())
	if err != nil || !ok || len(sub.RootPaths) == 0 {
		return gen.ImplementationItem{}, false, err
	}
	reasons := append([]string{"subsystem " + sub.Title}, sub.Derivation.Reasons...)
	return gen.ImplementationItem{
		TargetKind: gen.TargetKindFile, Path: sub.RootPaths[0], Tier: gen.RelationshipTierStructural, Basis: gen.BasisInferred,
		ChangedHunks: []gen.DiffHunk{}, BlockIds: []string{},
		Derivation: &gen.Derivation{Basis: gen.BasisInferred, RuleID: sub.Derivation.Rule, RuleVersion: 1, Inputs: reasons},
	}, true, nil
}

// addPeek gives a file item its first lines (a symbol item the lines from its name on), when the file can be read.
// A peek is an extra: any failure leaves the item without one.
func addPeek(ctx context.Context, r kit.Repo, snap *store.Snapshot, it *gen.ImplementationItem) {
	rp, err := core.ParseRepoPath(it.Path)
	if err != nil {
		return
	}
	data, av, err := r.Source().ReadFile(ctx, snap.Key.Name, rp)
	if err != nil || av != repo.Present || len(data) > peekMaxBytes || bytes.IndexByte(data, 0) >= 0 {
		return
	}
	lines := strings.Split(string(data), "\n")
	first := 0
	if it.Symbol != "" {
		for i, l := range lines {
			if strings.Contains(l, it.Symbol) {
				first = max(i-1, 0)
				break
			}
		}
	}
	last := min(first+peekLines, len(lines))
	it.Peek = &gen.CodeLines{Path: it.Path, StartLine: int64(first + 1), Lines: lines[first:last]}
}
