package scores

import (
	"context"
	"errors"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// graphID is the id of the graph's connection provider.
const graphID = "core/graph"

// linksRule is the rule id of the references engine's edges. documents.connections already serves those through
// "core/links", which also knows each link's text and resolution status; the graph holds a derived copy of the same
// edges, so this provider leaves them out and the two never list one edge twice.
const linksRule = "links@1"

// graphConnections is the "core/graph" ConnectionProvider: the graph's edges of a document, outbound then inbound.
type graphConnections struct{ kit.Provider }

func newGraphConnections() *graphConnections {
	return &graphConnections{kit.Provider{Pack: kit.CorePack, Version: version, Kind: kit.KindConnectionProvider, ID: graphID}}
}

// Connections lists the edges of the document node (every edge type, as the string the rule wrote), at most
// page.Limit, with a cursor "o:<cursor>" while the outbound edges last and "i:<cursor>" for the inbound ones. A
// repository without a graph has none.
func (*graphConnections) Connections(ctx context.Context, r kit.Repo, snap store.Snapshot, uid core.DocUID, page store.Page) ([]gen.Connection, store.Cursor, error) { //nolint:gocritic // hugeParam: the kit.ConnectionProvider signature
	g, ok := graphStoreOf(r)
	if !ok {
		return nil, "", nil
	}
	dir, inner, err := splitCursor(page.Cursor)
	if err != nil {
		return nil, "", err
	}
	self := engine.Node{Kind: engine.NodeDoc, ID: uid.String()}
	out := []gen.Connection{}
	for {
		var recs []store.EdgeRecord
		var next store.Cursor
		p := store.Page{Cursor: inner, Limit: page.Limit - len(out)}
		if dir == gen.EdgeDirectionOut {
			recs, next, err = g.Outbound(ctx, snap.Key, self, p)
		} else {
			recs, next, err = g.Inbound(ctx, snap.Key, self, p)
		}
		if err != nil {
			return nil, "", err
		}
		for i := range recs {
			if recs[i].Rule == linksRule {
				continue
			}
			c, ok, err := connectionOf(ctx, r, &snap, &recs[i], dir)
			if err != nil {
				return nil, "", err
			}
			if ok {
				out = append(out, c)
			}
		}
		switch {
		case next != "":
			return out, joinCursor(dir, next), nil
		case dir == gen.EdgeDirectionOut:
			dir, inner = gen.EdgeDirectionIn, ""
			if len(out) >= page.Limit {
				return out, joinCursor(dir, ""), nil
			}
		default:
			return out, "", nil
		}
	}
}

func joinCursor(dir gen.EdgeDirection, c store.Cursor) store.Cursor {
	return store.Cursor(string(dir)[:1] + ":" + string(c))
}

func splitCursor(c store.Cursor) (gen.EdgeDirection, store.Cursor, error) {
	switch {
	case c == "":
		return gen.EdgeDirectionOut, "", nil
	case strings.HasPrefix(string(c), "o:"):
		return gen.EdgeDirectionOut, c[2:], nil
	case strings.HasPrefix(string(c), "i:"):
		return gen.EdgeDirectionIn, c[2:], nil
	}
	return "", "", store.ErrInvalidCursor
}

// connectionKinds maps the edge types the protocol has a word for; every other type is "related" and keeps its own
// name in Label, so a new edge type needs no change here (S56).
var connectionKinds = map[engine.EdgeType]gen.ConnectionKind{
	engine.EdgeReferences: gen.ConnectionKindLink, engine.EdgeMentions: gen.ConnectionKindMention,
	engine.EdgeSupersedes: gen.ConnectionKindSupersedes, engine.EdgeDuplicates: gen.ConnectionKindDuplicate,
	engine.EdgeMemberOf: gen.ConnectionKindSameSubsystem, engine.EdgeImplements: gen.ConnectionKindImplements,
	engine.EdgeDecides: gen.ConnectionKindDecision, engine.EdgeProposes: gen.ConnectionKindDecision,
	engine.EdgeRejects: gen.ConnectionKindDecision,
}

// connectionOf turns one edge of the document into a connection, seen from the document: for an outbound edge the
// other end is the destination, for an inbound one the source. ok is false for an end the protocol cannot name
// (only documents, files and symbols are targets).
func connectionOf(ctx context.Context, r kit.Repo, snap *store.Snapshot, e *store.EdgeRecord, dir gen.EdgeDirection) (gen.Connection, bool, error) {
	kind, known := connectionKinds[e.Edge.Type]
	if !known {
		kind = gen.ConnectionKindRelated
	}
	c := gen.Connection{
		Direction: dir, Kind: kind, Label: string(e.Edge.Type), Tier: gen.RelationshipTier(e.Edge.Tier.String()), Basis: tierBasis(e.Edge.Tier),
	}
	other := e.Edge.Dst
	if dir == gen.EdgeDirectionIn {
		other = e.Edge.Src
	}
	switch other.Kind {
	case engine.NodeDoc:
		uid, err := core.ParseDocUID(other.ID)
		if err != nil {
			return c, false, nil
		}
		ref, err := docRef(ctx, r, uid, snap)
		if errors.Is(err, store.ErrNotFound) {
			return c, false, nil
		}
		if err != nil {
			return c, false, err
		}
		c.TargetKind, c.Doc, c.Path = gen.TargetKindDocument, &ref, ref.Path
	case engine.NodeFile:
		c.TargetKind, c.Path = gen.TargetKindFile, other.ID
	case engine.NodeSymbol:
		c.TargetKind, c.Symbol = gen.TargetKindSymbol, other.ID
	default:
		return c, false, nil
	}
	return c, true, nil
}

// tierBasis is how an edge of a tier is known: direct edges are observed in the text, structural ones inferred by
// rule, and semantic ones are an AI's hypothesis.
func tierBasis(t engine.Tier) gen.Basis {
	switch t {
	case engine.Direct:
		return gen.BasisObserved
	case engine.Structural:
		return gen.BasisInferred
	case engine.Semantic:
		return gen.BasisHypothesis
	}
	return gen.BasisUnknown
}

// docRef names a document by its path in snap. A provisional uid the first scan replaced names the real document
// now at its path (kit.DocumentIn).
func docRef(ctx context.Context, r kit.Repo, uid core.DocUID, snap *store.Snapshot) (gen.DocRef, error) {
	at, err := kit.DocumentIn(ctx, r.Readers().Documents, snap.Key, uid)
	if err != nil {
		return gen.DocRef{}, err
	}
	return gen.DocRef{DocUID: at.Doc.String(), Path: at.Path.String()}, nil
}
