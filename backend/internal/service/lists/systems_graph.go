package lists

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/sysgraph"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

// The states of systems.graph (SystemsGraphResult.state).
const (
	graphReady         = "ready"
	graphNotComputed   = "not_computed"
	graphNoConnections = "no_connections"
)

const (
	textNotComputed = "Connections between systems haven't been worked out yet. They appear once Plumb has finished reading this repository."
	textNone        = "No connections found. Plumb looks for documents of one system that point at another system's documents or files, and for code that imports another system's code (Go, Swift, TypeScript, JavaScript and Python), and found none."
	textReady       = "Connections come from documents of one system that point at another system's documents or files, and from code that imports another system's code (Go, Swift, TypeScript, JavaScript and Python)."
)

// viewReader opens the reader of the derived views over the repository's index database; nil when the repository
// serves no index file (the demo), where nothing was computed.
func viewReader(r kit.Repo) store.ViewReader {
	f, ok := r.(indexFiler)
	if !ok {
		return nil
	}
	v, err := recindex.NewViews(f.IndexFile().DB(), r.ID().String())
	if err != nil {
		return nil
	}
	return v
}

// decisionCounts reads the per-system decision counts worked out while indexing; nil when none were computed.
func decisionCounts(ctx context.Context, call *kit.Call, r kit.Repo, key store.SnapshotKey) map[string]int {
	v := viewReader(r)
	if v == nil {
		return nil
	}
	raw, err := v.SystemDecisionCounts(ctx, key)
	if err != nil {
		if !errors.Is(err, store.ErrNotFound) && call.Log != nil {
			call.Log.WarnContext(ctx, "lists: system decision counts", "err", err)
		}
		return nil
	}
	var m map[string]int
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	return m
}

// systemsGraphOp serves systems.graph: the systems and the connections stored while indexing. It does no derivation.
func systemsGraphOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SystemsGraphParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	sr, err := subsystemReader(r)
	if err != nil {
		return nil, err
	}
	var recs []store.SubsystemRecord
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := sr.Subsystems(ctx, snap.Key, page)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	out := &gen.SystemsGraphResult{
		Systems: make([]gen.SystemGraphNode, 0, len(recs)), Edges: []gen.SystemGraphEdge{},
		State: graphNotComputed, StateText: textNotComputed, Meta: meta,
	}
	index := make(map[string]int, len(recs))
	for i := range recs {
		index[recs[i].Key] = i
		out.Systems = append(out.Systems, gen.SystemGraphNode{Key: recs[i].Key, Title: recs[i].Title, Kind: recs[i].Kind, ParentKey: recs[i].ParentKey})
	}
	if v := viewReader(r); v != nil {
		rec, err := v.SystemGraph(ctx, snap.Key)
		switch {
		case errors.Is(err, store.ErrNotFound):
		case err != nil:
			return nil, err
		default:
			if err := fillGraph(out, &rec, index); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// fillGraph sets the edges and the state from the stored graph. Edges of a system that is no longer listed are left
// out (an override changed the systems after the graph was made; the next pass makes it again).
func fillGraph(out *gen.SystemsGraphResult, rec *store.SystemGraphRecord, index map[string]int) error {
	var g struct {
		Edges []sysgraph.Edge `json:"edges"`
		More  int             `json:"more"`
	}
	if err := json.Unmarshal(rec.Graph, &g); err != nil {
		return fmt.Errorf("lists: stored system graph: %w", err)
	}
	out.ComputedAt = rec.BuiltAt.UnixMilli()
	out.MoreEdges = int64(g.More)
	for i := range g.Edges {
		e := &g.Edges[i]
		from, ok1 := index[e.From]
		to, ok2 := index[e.To]
		if !ok1 || !ok2 {
			continue
		}
		ge := gen.SystemGraphEdge{
			From: e.From, To: e.To, Label: e.Label, Basis: e.Basis, Kind: cmp.Or(e.Kind, sysgraph.EdgeKindDoc), Count: int64(e.Count), Strength: e.Strength,
			Evidence: make([]gen.SystemGraphEvidence, len(e.Evidence)),
		}
		for j, ev := range e.Evidence {
			ge.Evidence[j] = gen.SystemGraphEvidence{
				Kind: ev.Kind, Text: ev.Text, DocUID: ev.DocUID, DocPath: ev.DocPath, Line: int64(ev.Line),
				TargetPath: ev.TargetPath, TargetDocUID: ev.TargetDocUID,
			}
		}
		out.Edges = append(out.Edges, ge)
		out.Systems[from].ConnectionsOut++
		out.Systems[to].ConnectionsIn++
	}
	if len(out.Edges) == 0 {
		out.State, out.StateText = graphNoConnections, textNone
		return nil
	}
	out.State, out.StateText = graphReady, textReady
	return nil
}

// firstSentence is the first sentence of a paragraph on one line, cut at 200 characters; "" for an empty paragraph.
func firstSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	for i := 0; i+1 < len(s); i++ {
		if (s[i] == '.' || s[i] == '!' || s[i] == '?') && s[i+1] == ' ' {
			s = s[:i+1]
			break
		}
	}
	if utf8.RuneCountInString(s) > 200 {
		r := []rune(s)
		s = strings.TrimSpace(string(r[:199])) + "…"
	}
	return s
}
