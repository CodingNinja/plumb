package index

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
)

const listGraphEdges = "graph_edges"

var _ store.GraphReader = (*Graph)(nil)

func (g *Graph) snapshotID(ctx context.Context, key store.SnapshotKey) (int64, error) {
	s, ok, err := lookupSnapshot(func(q string, a ...any) scanner { return g.db.Readers().QueryRowContext(ctx, q, a...) }, g.repo, key)
	if err != nil {
		return 0, err
	}
	if !ok {
		return 0, notFound("snapshot " + string(key.Kind) + ":" + key.Name)
	}
	return s.id, nil
}

// scanEdge reads one row of edgeColumns.
func scanEdge(r interface{ Scan(...any) error }) (store.EdgeRecord, error) {
	var (
		rec                                        store.EdgeRecord
		srcKind, typ, dstKind, tier, layer         string
		evKind, path, content, commit, symbol, exc sql.NullString
		detail                                     sql.NullString
		startLine, endLine                         sql.NullInt64
	)
	d := &rec.Edge
	if err := r.Scan(&srcKind, &d.Src.ID, &typ, &dstKind, &d.Dst.ID, &tier, &d.Confidence, &rec.Rule, &layer,
		&evKind, &path, &content, &commit, &symbol, &startLine, &endLine, &exc, &detail); err != nil {
		return rec, err
	}
	t, err := engine.ParseTier(tier)
	if err != nil {
		return rec, err
	}
	d.Src.Kind, d.Dst.Kind, d.Type, d.Tier, rec.Layer = engine.NodeKind(srcKind), engine.NodeKind(dstKind), engine.EdgeType(typ), t, engine.Layer(layer)
	if evKind.Valid {
		ev := &engine.Evidence{
			Kind: engine.EvidenceKind(evKind.String), Path: path.String, ContentOID: content.String, CommitOID: commit.String,
			SymbolKey: symbol.String, StartLine: int(startLine.Int64), EndLine: int(endLine.Int64), Excerpt: exc.String,
		}
		if detail.Valid {
			ev.Detail = []byte(detail.String)
		}
		d.Evidence = ev
	}
	return rec, nil
}

// edgeWhere returns the conditions (each starting with " AND ") and arguments of f over relationships r.
func edgeWhere(f *store.EdgeFilter) (string, []any, error) {
	var sb strings.Builder
	var args []any
	node := func(col string, n *engine.Node) error {
		if n == nil {
			return nil
		}
		if err := checkNode(col, *n); err != nil {
			return err
		}
		fmt.Fprintf(&sb, " AND r.%s_kind = ? AND r.%s_id = ?", col, col)
		args = append(args, string(n.Kind), n.ID)
		return nil
	}
	if err := node("src", f.Src); err != nil {
		return "", nil, err
	}
	if err := node("dst", f.Dst); err != nil {
		return "", nil, err
	}
	in := func(col string, vals []string) {
		if len(vals) == 0 {
			return
		}
		fmt.Fprintf(&sb, " AND r.%s IN (%s)", col, strings.TrimSuffix(strings.Repeat("?,", len(vals)), ","))
		for _, v := range vals {
			args = append(args, v)
		}
	}
	var types, tiers, layers []string
	for _, t := range f.Types {
		if !t.Valid() {
			return "", nil, fmt.Errorf("index: unknown edge type %q", t)
		}
		types = append(types, string(t))
	}
	for _, t := range f.Tiers {
		if !t.Valid() {
			return "", nil, fmt.Errorf("index: invalid tier %d", t)
		}
		tiers = append(tiers, t.String())
	}
	for _, l := range f.Layers {
		if !l.Valid() {
			return "", nil, fmt.Errorf("index: unknown layer %q", l)
		}
		layers = append(layers, string(l))
	}
	in("type", types)
	in("tier", tiers)
	in("layer", layers)
	in("rule_id", f.Rules)
	return sb.String(), args, nil
}

// queryEdges returns the edges of snapshot snapID that match f in Edges order, after the sort key after (nil for
// the start), at most limit of them (all when limit is 0).
func (g *Graph) queryEdges(ctx context.Context, snapID int64, f *store.EdgeFilter, after []string, limit int) ([]store.EdgeRecord, error) {
	cond, args, err := edgeWhere(f)
	if err != nil {
		return nil, err
	}
	q := `SELECT ` + edgeColumns + ` FROM relationships r LEFT JOIN evidence e ON e.id = r.evidence_id WHERE r.snapshot_id = ?` + cond
	args = append([]any{snapID}, args...)
	if after != nil {
		q += ` AND (r.src_kind, r.src_id, r.type, r.dst_kind, r.dst_id, r.rule_id) > (?, ?, ?, ?, ?, ?)`
		for _, a := range after {
			args = append(args, a)
		}
	}
	q += ` ORDER BY ` + edgeOrder
	if limit > 0 {
		q += ` LIMIT ?`
		args = append(args, limit)
	}
	rows, err := g.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []store.EdgeRecord
	for rows.Next() {
		rec, err := scanEdge(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func relKey(e *store.EdgeRecord) []string {
	d := &e.Edge
	return []string{string(d.Src.Kind), d.Src.ID, string(d.Type), string(d.Dst.Kind), d.Dst.ID, e.Rule}
}

// Edges implements store.GraphReader.
//
//nolint:gocritic // hugeParam: the signature is store.GraphReader's.
func (g *Graph) Edges(ctx context.Context, key store.SnapshotKey, f store.EdgeFilter, page store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	after, err := decodeCursor(page.Cursor, listGraphEdges, 6)
	if err != nil {
		return nil, "", err
	}
	id, err := g.snapshotID(ctx, key)
	if err != nil {
		return nil, "", err
	}
	page = page.Normalize()
	got, err := g.queryEdges(ctx, id, &f, after, page.Limit+1)
	if err != nil {
		return nil, "", err
	}
	if len(got) <= page.Limit {
		return got, "", nil
	}
	got = got[:page.Limit]
	return got, encodeCursor(listGraphEdges, relKey(&got[page.Limit-1])...), nil
}

// Outbound implements store.GraphReader.
func (g *Graph) Outbound(ctx context.Context, key store.SnapshotKey, src engine.Node, page store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	return g.Edges(ctx, key, store.EdgeFilter{Src: &src}, page)
}

// Inbound implements store.GraphReader.
func (g *Graph) Inbound(ctx context.Context, key store.SnapshotKey, dst engine.Node, page store.Page) ([]store.EdgeRecord, store.Cursor, error) {
	return g.Edges(ctx, key, store.EdgeFilter{Dst: &dst}, page)
}

// inboundBatch is how many node ids one InboundCounts query names, well under SQLite's bound-variable limit.
const inboundBatch = 500

// InboundCounts returns how many edges of the snapshot arrive at each node (kind, id) of ids, keyed by id; an id
// with no inbound edge, or an empty id, is absent. It is len(Inbound(...)) for many nodes in a few queries: one
// covering-index lookup on rel_dst per batch of ids, where Inbound reads every edge row and sorts it (pf-07).
func (g *Graph) InboundCounts(ctx context.Context, key store.SnapshotKey, kind engine.NodeKind, ids []string) (map[string]int, error) {
	if !kind.Valid() {
		return nil, fmt.Errorf("index: dst node kind %q is not valid", kind)
	}
	snapID, err := g.snapshotID(ctx, key)
	if err != nil {
		return nil, err
	}
	want := make([]string, 0, len(ids))
	seen := make(map[string]bool, len(ids))
	for _, id := range ids {
		if id != "" && !seen[id] {
			seen[id] = true
			want = append(want, id)
		}
	}
	out := map[string]int{}
	for len(want) > 0 {
		n := min(len(want), inboundBatch)
		batch := want[:n]
		want = want[n:]
		args := make([]any, 0, n+2)
		args = append(args, snapID, string(kind))
		for _, id := range batch {
			args = append(args, id)
		}
		q := `SELECT r.dst_id, COUNT(*) FROM relationships r WHERE r.snapshot_id = ? AND r.dst_kind = ? AND r.dst_id IN (` +
			strings.TrimSuffix(strings.Repeat("?,", n), ",") + `) GROUP BY r.dst_id`
		if err := g.countRows(ctx, q, args, out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (g *Graph) countRows(ctx context.Context, q string, args []any, out map[string]int) error {
	rows, err := g.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return err
		}
		out[id] = n
	}
	return rows.Err()
}
