package links

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// coreLinksID is the id of the provider this package registers.
const coreLinksID = "core/links"

func connectionsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsConnectionsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	uid, err := parseDoc(p.DocUID)
	if err != nil {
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
	providers := kit.All[kit.ConnectionProvider](call.Catalogue)
	edges, next, err := gather(ctx, providers, r, &snap, uid, p.Direction, page)
	if err != nil {
		return nil, err
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.ConnectionsResult{Edges: edges, NextCursor: call.Next(next), Meta: meta}, nil
}

// gather fills a page with the edges of dir from the providers in key order. Its cursor is "<provider
// index>:<that provider's cursor>", so a page can end inside a provider.
func gather(ctx context.Context, providers []kit.ConnectionProvider, r kit.Repo, snap *store.Snapshot, uid core.DocUID, dir gen.ConnectionDirection, page store.Page) ([]gen.Connection, store.Cursor, error) {
	idx, inner := 0, store.Cursor("")
	if page.Cursor != "" {
		head, tail, ok := strings.Cut(string(page.Cursor), ":")
		n, err := strconv.Atoi(head)
		if !ok || err != nil || n < 0 || n > len(providers) {
			return nil, "", store.ErrInvalidCursor
		}
		idx, inner = n, store.Cursor(tail)
	}
	out := []gen.Connection{}
	for idx < len(providers) {
		want := page.Limit - len(out)
		es, next, err := providers[idx].Connections(ctx, r, *snap, uid, store.Page{Cursor: inner, Limit: want})
		if err != nil {
			return nil, "", fmt.Errorf("connection provider %s: %w", providers[idx].Key().ID, err)
		}
		for i := range es {
			if dir == gen.ConnectionDirectionBoth || string(es[i].Direction) == string(dir) {
				out = append(out, es[i])
			}
		}
		if next != "" {
			inner = next
		} else {
			idx, inner = idx+1, ""
		}
		if len(out) >= page.Limit {
			if idx >= len(providers) {
				return out, "", nil
			}
			return out, store.Cursor(fmt.Sprintf("%d:%s", idx, inner)), nil
		}
	}
	return out, "", nil
}

// coreLinks is the "core/links" provider: the links a document holds and the links that resolve to it.
type coreLinks struct{ kit.Provider }

func newCoreLinks() coreLinks {
	return coreLinks{kit.Provider{Pack: kit.CorePack, Version: version, Kind: kit.KindConnectionProvider, ID: coreLinksID}}
}

// Connections lists the outbound links of the document's content, then the inbound ones, in document order.
func (coreLinks) Connections(ctx context.Context, r kit.Repo, snap store.Snapshot, uid core.DocUID, page store.Page) ([]gen.Connection, store.Cursor, error) { //nolint:gocritic // hugeParam: the kit.ConnectionProvider signature
	self, err := locate(ctx, r, &snap, uid)
	if err != nil {
		return nil, "", err
	}
	out, err := outbound(ctx, r, &snap, &self)
	if err != nil {
		return nil, "", err
	}
	in, err := inbound(ctx, r, &snap, &self)
	if err != nil {
		return nil, "", err
	}
	return slicePage(append(out, in...), page)
}

func outbound(ctx context.Context, r kit.Repo, snap *store.Snapshot, self *store.SnapshotDocumentRecord) ([]gen.Connection, error) {
	rd := r.Readers()
	links, err := allLinks(ctx, rd.Contents, self.Content)
	if err != nil {
		return nil, err
	}
	res, err := resolutionsByOrdinal(ctx, rd.Resolutions, snap.Key, self.Content)
	if err != nil {
		return nil, err
	}
	var out []gen.Connection
	for i := range links {
		l := &links[i]
		resolved, has := res[l.Key.Ordinal]
		c, ok, err := outEdge(ctx, rd.Documents, l, &resolved, has)
		if err != nil {
			return nil, err
		}
		if ok {
			out = append(out, c)
		}
	}
	return out, nil
}

// outEdge turns one link and its resolution into an edge; ok is false for a link with no target (an anchor in the
// same document).
func outEdge(ctx context.Context, docs store.DocumentReader, l *store.LinkRecord, res *store.LinkResolution, has bool) (gen.Connection, bool, error) {
	c := gen.Connection{
		Direction: gen.EdgeDirectionOut, Kind: connectionKind(l.Kind), Tier: gen.RelationshipTierDirect,
		Basis: gen.BasisObserved, Label: linkLabel(l),
	}
	if has {
		c.Status = linkStatus(res)
	}
	switch {
	case l.IsExternal:
		c.TargetKind, c.URL = gen.TargetKindURL, l.TargetPath
		if c.URL == "" {
			c.URL = l.Raw
		}
	case has && !res.TargetDoc.IsZero():
		ref, err := docRef(ctx, docs, res.TargetDoc, res.TargetFile)
		if err != nil {
			return c, false, err
		}
		c.TargetKind, c.Doc, c.Path = gen.TargetKindDocument, &ref, ref.Path
	case has && res.TargetSymbolKey != "":
		c.TargetKind, c.Symbol = gen.TargetKindSymbol, res.TargetSymbolKey
	case has && !res.TargetFile.IsZero():
		c.TargetKind, c.Path = gen.TargetKindFile, res.TargetFile.String()
	case l.TargetPath == "":
		return c, false, nil
	case strings.HasSuffix(l.Kind, "symbol_mention") || strings.HasSuffix(l.Kind, "command_mention"):
		c.TargetKind, c.Symbol = gen.TargetKindSymbol, l.TargetPath
	default:
		c.TargetKind, c.Path = gen.TargetKindFile, strings.TrimPrefix(l.TargetPath, "/")
	}
	return c, true, nil
}

func inbound(ctx context.Context, r kit.Repo, snap *store.Snapshot, self *store.SnapshotDocumentRecord) ([]gen.Connection, error) {
	edges, err := inboundTo(ctx, r, snap, self.Path.String(), self.Doc)
	if err != nil {
		return nil, err
	}
	out := make([]gen.Connection, len(edges))
	for i := range edges {
		out[i] = edges[i].conn
	}
	return out, nil
}

// inboundEdge is one document's link to a path: the connection, and where in which content it is written.
type inboundEdge struct {
	conn    gen.Connection
	content core.ContentOID
	line    int
}

// inboundTo lists the links and mentions of other documents that resolve to the path (a document or any file),
// by the holder's path. self is the document at the path, skipped as its own holder; zero for a file that is not
// one.
func inboundTo(ctx context.Context, r kit.Repo, snap *store.Snapshot, path string, self core.DocUID) ([]inboundEdge, error) {
	rd := r.Readers()
	var sources []core.ContentOID
	for page := (store.Page{}).Normalize(); ; {
		oids, next, err := rd.Resolutions.InboundSources(ctx, snap.Key, path, page)
		if err != nil {
			return nil, err
		}
		sources = append(sources, oids...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if len(sources) == 0 {
		return nil, nil
	}
	holders, err := documentsByContent(ctx, rd.Documents, snap.Key, sources)
	if err != nil {
		return nil, err
	}
	var out []inboundEdge
	for _, oid := range sources {
		res, err := resolutionsByOrdinal(ctx, rd.Resolutions, snap.Key, oid)
		if err != nil {
			return nil, err
		}
		links, err := allLinks(ctx, rd.Contents, oid)
		if err != nil {
			return nil, err
		}
		for i := range links {
			l := &links[i]
			x, ok := res[l.Key.Ordinal]
			toSelf := !self.IsZero() && x.TargetDoc == self
			if !ok || !toSelf && !strings.EqualFold(x.TargetFile.String(), path) {
				continue
			}
			for j := range holders[oid] {
				h := &holders[oid][j]
				if h.Doc == self {
					continue
				}
				out = append(out, inboundEdge{content: oid, line: l.Line, conn: gen.Connection{
					Direction: gen.EdgeDirectionIn, Kind: connectionKind(l.Kind), Tier: gen.RelationshipTierDirect,
					Basis: gen.BasisObserved, TargetKind: gen.TargetKindDocument,
					Doc:  &gen.DocRef{DocUID: h.Doc.String(), Path: h.Path.String()},
					Path: h.Path.String(), Status: linkStatus(&x), Label: linkLabel(l),
				}})
			}
		}
	}
	slices.SortStableFunc(out, func(a, b inboundEdge) int { return strings.Compare(a.conn.Path, b.conn.Path) })
	return out, nil
}

// documentsByContent maps each of oids to the snapshot's documents that hold it.
func documentsByContent(ctx context.Context, docs store.DocumentReader, key store.SnapshotKey, oids []core.ContentOID) (map[core.ContentOID][]store.SnapshotDocumentRecord, error) {
	want := make(map[core.ContentOID]bool, len(oids))
	for _, o := range oids {
		want[o] = true
	}
	out := map[core.ContentOID][]store.SnapshotDocumentRecord{}
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			if want[rows[i].Content] {
				out[rows[i].Content] = append(out[rows[i].Content], rows[i])
			}
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func allLinks(ctx context.Context, cr store.ContentReader, oid core.ContentOID) ([]store.LinkRecord, error) {
	var out []store.LinkRecord
	for page := (store.Page{}).Normalize(); ; {
		ls, next, err := cr.Links(ctx, oid, page)
		if err != nil {
			return nil, err
		}
		out = append(out, ls...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func resolutionsByOrdinal(ctx context.Context, rr store.LinkResolutionReader, key store.SnapshotKey, oid core.ContentOID) (map[int]store.LinkResolution, error) {
	out := map[int]store.LinkResolution{}
	for page := (store.Page{}).Normalize(); ; {
		rs, next, err := rr.ResolutionsFor(ctx, key, oid, page)
		if err != nil {
			return nil, err
		}
		for i := range rs {
			out[rs[i].Link.Ordinal] = rs[i]
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// docRef names a document by its current path in the snapshot (hint, when the resolution gave one) or its newest path.
func docRef(ctx context.Context, docs store.DocumentReader, uid core.DocUID, hint core.RepoPath) (gen.DocRef, error) {
	path := hint.String()
	if hint.IsZero() {
		rec, err := docs.Document(ctx, uid)
		if err != nil {
			return gen.DocRef{}, err
		}
		if len(rec.Paths) == 0 {
			return gen.DocRef{}, fmt.Errorf("document %s has no path", uid)
		}
		path = rec.Paths[len(rec.Paths)-1].Path.String()
	}
	return gen.DocRef{DocUID: uid.String(), Path: path}, nil
}

// connectionKind: the structural mentions are mentions; every written link is a link.
func connectionKind(kind string) gen.ConnectionKind {
	if strings.HasSuffix(kind, "_mention") {
		return gen.ConnectionKindMention
	}
	return gen.ConnectionKindLink
}

// linkStatus maps the stored resolution to the protocol's status words: a missing file with a known successor is
// "renamed", and the external checks of a later milestone map to the nearest word.
func linkStatus(res *store.LinkResolution) gen.LinkStatus {
	switch res.Status {
	case store.LinkMissingFile:
		if !res.RenamedTo.IsZero() {
			return gen.LinkStatusRenamed
		}
		return gen.LinkStatusMissingFile
	case store.LinkExternalOK:
		return gen.LinkStatusOk
	case store.LinkExternalBroken:
		return gen.LinkStatusMissingFile
	default:
		return gen.LinkStatus(res.Status)
	}
}

// linkLabel is the link text of a markdown link ("[text](target)"), else the raw source.
func linkLabel(l *store.LinkRecord) string {
	raw := strings.TrimSpace(l.Raw)
	if rest, ok := strings.CutPrefix(raw, "["); ok {
		if text, _, ok := strings.Cut(rest, "]"); ok && text != "" {
			return text
		}
	}
	return raw
}
