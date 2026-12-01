package links

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/linkres"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

// Resolutions is the link-resolution store the pass writes, and reads to skip unchanged contents, find inbound
// sources and drop what no longer belongs.
type Resolutions interface {
	store.LinkResolutionWriter
	store.LinkResolutionReader
}

// Deps are the pass's collaborators.
type Deps struct {
	// Overlays gives the effective files of a snapshot (the tree oracle) and the snapshot rows.
	Overlays store.OverlayReader
	Content  store.ContentReader
	// Docs gives the documents at paths and the rename successors.
	Docs        store.DocumentReader
	Resolutions Resolutions
	// Ignore confirms, for worktree snapshots, that the on-disk files the index flagged as ignored still are. It
	// may be nil.
	Ignore repo.IgnoreOracle
	// Default is the default snapshot (for DefaultTreeHasExact and to tell a full snapshot from an overlay).
	Default store.SnapshotKey
	// SymbolsPending says that source symbols are still being indexed (a progressive first scan): a symbol mention that
	// matches no symbol yet is not known to be broken, so it is stored as external_unchecked (the status of a link
	// that was not checked) instead of missing_symbol, and no integrity finding or freshness gap follows from it. The
	// pass that runs once the last tier landed (false) resolves it for real.
	SymbolsPending bool
	Logger         *slog.Logger
}

type scopeKind int

const (
	scopeFull scopeKind = iota
	scopeOverlay
	scopePaths
)

// Scope says which contents a Run resolves.
type Scope struct {
	kind  scopeKind
	paths []core.RepoPath
}

// Full resolves every document of the snapshot and stores every resolution: the mode for the default snapshot and
// the active worktree (§10.2: findings computed fully there). Resolutions of contents the snapshot no longer shows
// are removed.
func Full() Scope { return Scope{kind: scopeFull} }

// Overlay resolves what an overlay shows differently (§10.2: incrementally for overlay paths elsewhere, inherited
// otherwise) and stores only the resolutions that differ from the base's; readers inherit the rest through
// recindex.EffectiveLinkResolutions. When every own row edits a knowledge file in place it resolves the documents of
// its own rows and the documents that link to one of its paths; otherwise (a path added, removed or renamed, a code,
// manifest or ignored file) it resolves every document, because case folding, stems, suffixes, symbols and commands
// can then move any link (decisions/lead-77-overlay-derive-reuse.md). On a snapshot that is not an overlay it is
// Full.
func Overlay() Scope { return Scope{kind: scopeOverlay} }

// Paths is reverse invalidation: the file or the anchor set at each path changed, so the documents at those
// paths and every document that links to one of them are re-resolved, and no other. In an overlay, as with
// Overlay, only resolutions that differ from the base's are stored.
func Paths(paths ...core.RepoPath) Scope { return Scope{kind: scopePaths, paths: paths} }

// Pass is the links pass of one repository. Runs are serialised.
type Pass struct {
	d   Deps
	log *slog.Logger
	mu  sync.Mutex
}

// New returns the pass.
func New(d *Deps) (*Pass, error) {
	if d == nil || d.Overlays == nil || d.Content == nil || d.Docs == nil || d.Resolutions == nil {
		return nil, errors.New("links: Overlays, Content, Docs and Resolutions are required")
	}
	p := &Pass{d: *d, log: d.Logger}
	if p.log == nil {
		p.log = slog.New(slog.DiscardHandler)
	}
	return p, nil
}

// Run resolves the scope's contents against the snapshot key and writes the resolutions that changed. A rerun
// with nothing changed writes nothing. It reads no disk and no git: the tree is the snapshot's effective files.
func (p *Pass) Run(ctx context.Context, key store.SnapshotKey, scope Scope) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	base, err := p.baseOf(ctx, key)
	if err != nil {
		return err
	}
	o, err := newOracle(ctx, &p.d, key, base)
	if err != nil {
		return fmt.Errorf("links: tree of %s: %w", key.ViewID(), err)
	}
	oids, sweep, err := p.plan(ctx, o, scope)
	if err != nil {
		return err
	}
	if sweep {
		if err := p.sweep(ctx, o, oids); err != nil {
			return err
		}
	}
	// An overlay outside the Full scope holds only what differs from its base (§10.2: inherited by fingerprint).
	diff := o.base != nil && scope.kind != scopeFull
	written := 0
	for chunk := range slices.Chunk(oids, store.ContentUnitRows) {
		n, err := p.batch(ctx, o, chunk, diff)
		if err != nil {
			return err
		}
		written += n
	}
	p.log.DebugContext(ctx, "links pass", "snapshot", key.ViewID(), "contents", len(oids), "written", written)
	return nil
}

// baseOf returns the snapshot an overlay overlays, nil for a full snapshot.
func (p *Pass) baseOf(ctx context.Context, key store.SnapshotKey) (*store.SnapshotKey, error) {
	if key.Kind == store.SnapshotFolder {
		return nil, nil // a plain folder's snapshot is a full one (its empty name is also below every list cursor)
	}
	page := store.Page{Limit: store.MaxLimit}
	for {
		snaps, next, err := p.d.Overlays.SnapshotsByKind(ctx, key.Kind, page)
		if err != nil {
			return nil, err
		}
		for i := range snaps {
			if snaps[i].Key == key {
				return snaps[i].Base, nil
			}
		}
		if next == "" {
			return nil, fmt.Errorf("links: snapshot %s: %w", key.ViewID(), store.ErrNotFound)
		}
		page.Cursor = next
	}
}

// plan returns the contents to resolve, and whether the snapshot's resolutions of every other content are to be
// removed.
func (p *Pass) plan(ctx context.Context, o *oracle, scope Scope) ([]core.ContentOID, bool, error) {
	switch {
	case scope.kind == scopeFull, scope.kind == scopeOverlay && o.base == nil:
		return o.docOrder, true, nil
	case scope.kind == scopeOverlay:
		local, err := p.local(ctx, o)
		if err != nil || !local {
			return o.docOrder, true, err
		}
		set, err := p.overlaySet(ctx, o)
		return sortedOIDs(set), true, err
	default:
		set := map[core.ContentOID]struct{}{}
		for _, rp := range scope.paths {
			s := rp.String()
			if e, ok := o.files[s]; ok && e.knowledge && !e.oid.IsZero() {
				set[e.oid] = struct{}{}
			}
			if err := p.inbound(ctx, o, s, set); err != nil {
				return nil, false, err
			}
		}
		return sortedOIDs(set), false, nil
	}
}

// local reports whether an overlay's own rows can change only the resolutions of the documents at those paths and
// of the documents that link to them: every own row is a knowledge file that the base has at the same path, edited
// in place, the base's old content there is shown nowhere else in the overlay (its first path, which relative
// fragments resolve from, would move), and no file is flagged ignored on disk. Any other row can change what case
// folding, base names, stems, suffixes, symbols or commands answer for a link written anywhere.
func (p *Pass) local(ctx context.Context, o *oracle) (bool, error) {
	if o.anyIgnored {
		return false, nil
	}
	for _, own := range slices.Sorted(maps.Keys(o.own)) {
		if e, ok := o.files[own]; !ok || !e.knowledge || e.oid.IsZero() {
			return false, nil
		}
		rp, err := core.ParseRepoPath(own)
		if err != nil {
			return false, err
		}
		b, err := p.d.Overlays.EffectiveFile(ctx, *o.base, rp)
		switch {
		case errors.Is(err, store.ErrNotFound):
			return false, nil
		case err != nil:
			return false, fmt.Errorf("links: base file %s: %w", own, err)
		}
		if b.Kind != store.FileKnowledge || b.Status == store.FileTombstone || b.Content.IsZero() || b.IgnoredUntracked {
			return false, nil
		}
		if _, shown := o.docFirst[b.Content]; shown {
			return false, nil
		}
	}
	return true, nil
}

// overlaySet is what an overlay holds resolutions for: the documents at its own paths and the documents that link
// to one of them. Nothing else: what the overlay stored earlier for other base documents (inbound re-resolutions of
// a path since reverted) is swept, so the overlay holds what a cold run of the same state writes
// (decisions/m3b-27-path-independent-content.md); readers fall back to the base's resolutions.
func (p *Pass) overlaySet(ctx context.Context, o *oracle) (map[core.ContentOID]struct{}, error) {
	set := map[core.ContentOID]struct{}{}
	for _, own := range slices.Sorted(maps.Keys(o.own)) {
		if e, ok := o.files[own]; ok && e.knowledge && !e.oid.IsZero() {
			set[e.oid] = struct{}{}
		}
		if err := p.inbound(ctx, o, own, set); err != nil {
			return nil, err
		}
	}
	return set, nil
}

// inbound adds to set the documents of the snapshot that link to path: the sources with resolutions in the
// snapshot itself and in its base (an overlay holds resolutions only for what it wrote).
func (p *Pass) inbound(ctx context.Context, o *oracle, path string, set map[core.ContentOID]struct{}) error {
	keys := []store.SnapshotKey{o.key}
	if o.base != nil {
		keys = append(keys, *o.base)
	}
	for _, k := range keys {
		oids, err := all(func(pg store.Page) ([]core.ContentOID, store.Cursor, error) {
			return p.d.Resolutions.InboundSources(ctx, k, path, pg)
		})
		if err != nil {
			return fmt.Errorf("links: inbound sources of %s: %w", path, err)
		}
		for _, oid := range oids {
			if _, shown := o.docFirst[oid]; shown {
				set[oid] = struct{}{}
			}
		}
	}
	return nil
}

func sortedOIDs(set map[core.ContentOID]struct{}) []core.ContentOID {
	out := make([]core.ContentOID, 0, len(set))
	for oid := range set {
		out = append(out, oid)
	}
	slices.SortFunc(out, core.ContentOID.Compare)
	return out
}

// sweep removes the snapshot's resolutions of every content keep does not name: for a full snapshot the contents
// it no longer shows as documents, for an overlay also the base documents no own path puts in scope any more.
func (p *Pass) sweep(ctx context.Context, o *oracle, keep []core.ContentOID) error {
	kept := make(map[core.ContentOID]bool, len(keep))
	for _, oid := range keep {
		kept[oid] = true
	}
	var stale []core.ContentOID
	var last core.ContentOID
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := p.d.Resolutions.Resolutions(ctx, o.key, page)
		if err != nil {
			return fmt.Errorf("links: stored resolutions: %w", err)
		}
		for i := range rows {
			if oid := rows[i].Link.ContentOID; oid != last {
				last = oid
				if !kept[oid] {
					stale = append(stale, oid)
				}
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	for chunk := range slices.Chunk(stale, store.ContentUnitRows) {
		err := p.d.Resolutions.Update(ctx, func(tx store.LinkResolutionTx) error {
			for _, oid := range chunk {
				if err := tx.DeleteResolutions(o.key, oid); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return fmt.Errorf("links: drop stale resolutions: %w", err)
		}
	}
	return nil
}

type write struct {
	oid core.ContentOID
	res []store.LinkResolution
}

// batch resolves up to one write unit of contents and writes those whose resolutions differ from the stored ones.
// With diff (an overlay outside the Full scope) a content whose resolutions equal the base's holds none of its own:
// readers inherit the base's.
func (p *Pass) batch(ctx context.Context, o *oracle, oids []core.ContentOID, diff bool) (int, error) {
	var out []write
	for _, oid := range oids {
		res, err := p.resolveContent(ctx, o, oid)
		if errors.Is(err, store.ErrNotFound) {
			continue // not extracted yet: the content pass's next write brings it back here
		}
		if err != nil {
			return 0, err
		}
		stored, err := all(func(pg store.Page) ([]store.LinkResolution, store.Cursor, error) {
			return p.d.Resolutions.ResolutionsFor(ctx, o.key, oid, pg)
		})
		if err != nil {
			return 0, fmt.Errorf("links: stored resolutions of %s: %w", oid, err)
		}
		if diff && len(res) > 0 {
			inherited, err := all(func(pg store.Page) ([]store.LinkResolution, store.Cursor, error) {
				return p.d.Resolutions.ResolutionsFor(ctx, *o.base, oid, pg)
			})
			if err != nil {
				return 0, fmt.Errorf("links: base resolutions of %s: %w", oid, err)
			}
			if sameResolutions(res, inherited) {
				res = nil
			}
		}
		if !sameResolutions(res, stored) {
			out = append(out, write{oid, res})
		}
	}
	if o.err != nil { // a lookup failed: what was resolved from it is not to be trusted
		return 0, fmt.Errorf("links: oracle of %s: %w", o.key.ViewID(), o.err)
	}
	if len(out) == 0 {
		return 0, nil
	}
	err := p.d.Resolutions.Update(ctx, func(tx store.LinkResolutionTx) error {
		for _, w := range out {
			if err := tx.ReplaceResolutions(o.key, w.oid, w.res); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return 0, fmt.Errorf("links: write resolutions: %w", err)
	}
	return len(out), nil
}

func sameResolutions(a, b []store.LinkResolution) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		x, y := &a[i], &b[i]
		if x.Link != y.Link || x.Status != y.Status || x.TargetDoc != y.TargetDoc || x.TargetFile != y.TargetFile ||
			x.TargetSymbolKey != y.TargetSymbolKey || x.RenamedTo != y.RenamedTo || !slices.Equal(x.Candidates, y.Candidates) {
			return false
		}
	}
	return true
}

// resolveContent resolves every link of one content.
func (p *Pass) resolveContent(ctx context.Context, o *oracle, oid core.ContentOID) ([]store.LinkResolution, error) {
	links, err := all(func(pg store.Page) ([]store.LinkRecord, store.Cursor, error) { return p.d.Content.Links(ctx, oid, pg) })
	if err != nil {
		return nil, fmt.Errorf("links: links of %s: %w", oid, err)
	}
	from := o.docFirst[oid]
	res := make([]store.LinkResolution, 0, len(links))
	for i := range links {
		l := &links[i]
		r := linkres.Resolve(&linkres.Link{
			Kind: doc.LinkKind(l.Kind), Raw: l.Raw, Destination: destination(l), TargetPath: l.TargetPath,
			TargetAnchor: l.TargetAnchor, External: l.IsExternal, FromDocPath: from,
		}, o)
		if p.d.SymbolsPending && r.Status == linkres.MissingSymbol {
			r = linkres.Resolution{Status: linkres.ExternalUnchecked}
		}
		res = append(res, toStore(l.Key, &r))
	}
	return res, nil
}

// destination is the name a wikilink carries (the store keeps the raw text only): [[Page#Heading|alias]] is Page.
func destination(l *store.LinkRecord) string {
	if doc.LinkKind(l.Kind) != doc.LinkWikilink {
		return ""
	}
	s := strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(l.Raw, "!"), "[["), "]]")
	s, _, _ = strings.Cut(s, "|")
	s, _, _ = strings.Cut(s, "#")
	return strings.TrimSpace(s)
}

func toStore(k store.LinkKey, r *linkres.Resolution) store.LinkResolution {
	out := store.LinkResolution{Link: k, Status: store.LinkStatus(r.Status), TargetSymbolKey: r.TargetSymbolKey}
	if uid, err := core.ParseDocUID(r.TargetDoc); err == nil && r.TargetDoc != "" {
		out.TargetDoc = uid
	}
	// A path that climbs out of the root has no RepoPath; the status says so.
	out.TargetFile, _ = core.ParseRepoPath(r.TargetPath)
	out.RenamedTo, _ = core.ParseRepoPath(r.RenamedTo)
	if len(r.Candidates) > 0 {
		out.Candidates = r.Candidates
	}
	return out
}
