package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"iter"
	"maps"
	"math"
	"slices"
	"unicode/utf8"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityGraph is the feed entity kind of the graph store (S4): one row per replaced (snapshot, rule, layer), with the
// entity id "<rule id>/<layer>".
const EntityGraph = "graph"

// Graph is the SQLite implementation of store.GraphStore for one repository's index (tables relationships and
// evidence, §9.2).
type Graph struct {
	db   *infra.DB
	repo string
}

var _ store.GraphStore = (*Graph)(nil)

// NewGraph returns the graph store of repository repoID on db, which must be an opened index database with a writer
// lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewGraph(db *infra.DB, repoID string) (*Graph, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Graph{db: db, repo: repoID}, nil
}

// graphRecorder is the store.GraphTx handed to the caller's function. It checks what it can at call time and records
// the replaces, which Update applies one unit each: an edge count is unknown until its iterator has been read, and
// a replace is never split, so it is atomic for readers.
type graphRecorder struct {
	steps []func(*unit) error
	err   error
}

var _ store.GraphTx = (*graphRecorder)(nil)

func (r *graphRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.GraphWriter.
func (g *Graph) Update(ctx context.Context, fn func(store.GraphTx) error) error {
	rec := &graphRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	for _, step := range rec.steps {
		err := g.db.Update(ctx, func(tx *infra.Tx) error {
			return step(&unit{tx: tx, repo: g.repo, snapshots: map[store.SnapshotKey]snapshotRow{}})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func checkRuleLayer(key store.SnapshotKey, rule string, layer engine.Layer) error {
	switch {
	case !key.Kind.Valid():
		return fmt.Errorf("index: unknown snapshot kind %q", key.Kind)
	case rule == "":
		return errors.New("index: a graph replace needs a rule id")
	case !layer.Valid():
		return fmt.Errorf("index: unknown layer %q", layer)
	}
	return nil
}

func checkNode(what string, n engine.Node) error {
	if !n.Kind.Valid() || n.ID == "" {
		return fmt.Errorf("index: %s node %q %q is not a valid node", what, n.Kind, n.ID)
	}
	return nil
}

// checkEdge reports why e cannot be stored as an edge of (rule, layer).
func checkEdge(e *store.EdgeRecord, rule string, layer engine.Layer) error {
	d := &e.Edge
	label := fmt.Sprintf("edge %s %s %s", d.Src.ID, d.Type, d.Dst.ID)
	switch {
	case e.Rule != rule:
		return fmt.Errorf("index: %s has rule %q, want %q", label, e.Rule, rule)
	case e.Layer != "" && e.Layer != layer:
		return fmt.Errorf("index: %s has layer %q, want %q", label, e.Layer, layer)
	case !d.Type.Valid():
		return fmt.Errorf("index: %s has an unknown type", label)
	case !d.Tier.Valid():
		return fmt.Errorf("index: %s has an invalid tier", label)
	case d.Tier == engine.Semantic:
		return fmt.Errorf("index: %s is semantic: semantic edges are not stored before the AI layer exists", label)
	case d.AICacheKey != "":
		return fmt.Errorf("index: %s has an AI cache key but is not semantic", label)
	case math.IsNaN(d.Confidence) || d.Confidence < 0 || d.Confidence > 1:
		return fmt.Errorf("index: %s has confidence %v outside [0, 1]", label, d.Confidence)
	}
	if err := checkNode("source", d.Src); err != nil {
		return err
	}
	if err := checkNode("destination", d.Dst); err != nil {
		return err
	}
	if ev := d.Evidence; ev != nil {
		switch {
		case !ev.Kind.Valid():
			return fmt.Errorf("index: %s has evidence of unknown kind %q", label, ev.Kind)
		case utf8.RuneCountInString(ev.Excerpt) > engine.MaxExcerpt:
			return fmt.Errorf("index: %s has an evidence excerpt over %d characters", label, engine.MaxExcerpt)
		case ev.StartLine < 0 || ev.EndLine < 0:
			return fmt.Errorf("index: %s has a negative evidence line", label)
		}
	}
	return nil
}

// ReplaceRuleRows implements store.GraphTx.
func (r *graphRecorder) ReplaceRuleRows(key store.SnapshotKey, rule string, layer engine.Layer, edges iter.Seq[store.EdgeRecord]) error {
	if err := checkRuleLayer(key, rule, layer); err != nil {
		return r.fail(err)
	}
	r.steps = append(r.steps, func(u *unit) error { return replaceRuleRows(u, key, rule, layer, nil, edges) })
	return nil
}

// ReplaceRuleRowsFrom implements store.GraphTx.
func (r *graphRecorder) ReplaceRuleRowsFrom(key store.SnapshotKey, rule string, layer engine.Layer, srcs []engine.Node, edges iter.Seq[store.EdgeRecord]) error {
	if err := checkRuleLayer(key, rule, layer); err != nil {
		return r.fail(err)
	}
	set := make(map[engine.Node]bool, len(srcs))
	for _, n := range srcs {
		if err := checkNode("source", n); err != nil {
			return r.fail(err)
		}
		set[n] = true
	}
	r.steps = append(r.steps, func(u *unit) error { return replaceRuleRows(u, key, rule, layer, set, edges) })
	return nil
}

// replaceRuleRows is one unit: delete the rule's rows (all of them, or those with a source in srcs when srcs is not
// nil), write edges, and emit one feed row.
func replaceRuleRows(u *unit, key store.SnapshotKey, rule string, layer engine.Layer, srcs map[engine.Node]bool, edges iter.Seq[store.EdgeRecord]) error {
	snap, err := u.snapshot(key)
	if err != nil {
		return err
	}
	if err := deleteRuleRows(u, snap.id, rule, layer, srcs); err != nil {
		return err
	}
	type natural struct {
		src, dst engine.Node
		typ      engine.EdgeType
	}
	seen := map[natural]bool{}
	var werr error
	for e := range edges {
		if srcs != nil && !srcs[e.Edge.Src] {
			werr = fmt.Errorf("index: edge from %s %s is outside the replaced sources", e.Edge.Src.Kind, e.Edge.Src.ID)
		} else if werr = checkEdge(&e, rule, layer); werr == nil {
			n := natural{e.Edge.Src, e.Edge.Dst, e.Edge.Type}
			if seen[n] {
				werr = fmt.Errorf("index: two edges %s %s %s of rule %s", e.Edge.Src.ID, e.Edge.Type, e.Edge.Dst.ID, rule)
			}
			seen[n] = true
		}
		if werr == nil {
			werr = insertEdge(u, snap.id, rule, layer, &e.Edge)
		}
		if werr != nil {
			return werr
		}
	}
	hash, has, err := ruleHash(u, snap.id, rule, layer)
	if err != nil {
		return err
	}
	op := store.OpUpsert
	if !has {
		op = store.OpDelete
	}
	return u.emit(EntityGraph, rule+"/"+string(layer), feedView(key, snap.primary), op, hash)
}

// deleteRuleRows deletes the rule's relationships (those with a source in srcs when it is not nil) and the evidence
// rows they used.
func deleteRuleRows(u *unit, snapID int64, rule string, layer engine.Layer, srcs map[engine.Node]bool) error {
	where := `snapshot_id = ? AND rule_id = ? AND layer = ?`
	base := []any{snapID, rule, string(layer)}
	var lists [][]any
	if srcs == nil {
		lists = [][]any{base}
	} else {
		where += ` AND src_kind = ? AND src_id = ?`
		sorted := slices.SortedFunc(maps.Keys(srcs), compareNodes)
		for _, n := range sorted {
			lists = append(lists, append(append([]any{}, base...), string(n.Kind), n.ID))
		}
	}
	var evidence []int64
	for _, args := range lists {
		rows, err := u.tx.Query(`SELECT evidence_id FROM relationships WHERE `+where+` AND evidence_id IS NOT NULL`, args...)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return err
			}
			evidence = append(evidence, id)
		}
		if err := errors.Join(rows.Err(), rows.Close()); err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM relationships WHERE `+where, args...); err != nil {
			return err
		}
	}
	// Only this rule's own evidence goes, and never a row a finding cites (those belong to the FindingStore).
	for _, id := range evidence {
		if err := u.exec(`DELETE FROM evidence WHERE id = ? AND rule_id = ? AND layer = ?
			AND NOT EXISTS (SELECT 1 FROM finding_evidence f WHERE f.evidence_id = evidence.id)`,
			id, rule, string(layer)); err != nil {
			return err
		}
	}
	return nil
}

func insertEdge(u *unit, snapID int64, rule string, layer engine.Layer, e *engine.Edge) error {
	var evidenceID any
	if ev := e.Evidence; ev != nil {
		var detail any
		if ev.Detail != nil {
			detail = string(ev.Detail)
		}
		res, err := u.tx.Exec(`INSERT INTO evidence(kind, snapshot_id, path, content_oid, commit_oid, symbol_key,
				start_line, end_line, excerpt, detail, layer, rule_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			string(ev.Kind), snapID, nullStr(ev.Path), nullStr(ev.ContentOID), nullStr(ev.CommitOID), nullStr(ev.SymbolKey),
			nullLine(ev.StartLine), nullLine(ev.EndLine), nullStr(ev.Excerpt), detail, string(layer), rule)
		if err != nil {
			return err
		}
		if evidenceID, err = res.LastInsertId(); err != nil {
			return err
		}
	}
	return u.exec(`INSERT INTO relationships(snapshot_id, src_kind, src_id, type, dst_kind, dst_id, tier, confidence,
			rule_id, evidence_id, ai_cache_key, layer)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, NULL, ?)`,
		snapID, string(e.Src.Kind), e.Src.ID, string(e.Type), string(e.Dst.Kind), e.Dst.ID, e.Tier.String(), e.Confidence,
		rule, evidenceID, string(layer))
}

func nullLine(n int) any {
	if n <= 0 {
		return nil
	}
	return n
}

// ruleHash is the hash of the rule's rows in canonical order, and whether there are any.
func ruleHash(u *unit, snapID int64, rule string, layer engine.Layer) (hash string, anyRows bool, err error) {
	rows, err := u.tx.Query(`SELECT `+edgeColumns+` FROM relationships r LEFT JOIN evidence e ON e.id = r.evidence_id
		WHERE r.snapshot_id = ? AND r.rule_id = ? AND r.layer = ? ORDER BY `+edgeOrder, snapID, rule, string(layer))
	if err != nil {
		return "", false, err
	}
	defer func() { _ = rows.Close() }()
	h := sha256.New()
	for rows.Next() {
		rec, err := scanEdge(rows)
		if err != nil {
			return "", false, err
		}
		anyRows = true
		d := &rec.Edge
		_, _ = fmt.Fprintf(h, "%q %q %q %q %q %d %v %q\n", d.Src.Kind, d.Src.ID, d.Type, d.Dst.Kind, d.Dst.ID, d.Tier, d.Confidence, rec.Layer)
		if ev := d.Evidence; ev != nil {
			_, _ = fmt.Fprintf(h, "%q %q %q %q %q %d %d %q %s\n", ev.Kind, ev.Path, ev.ContentOID, ev.CommitOID, ev.SymbolKey,
				ev.StartLine, ev.EndLine, ev.Excerpt, ev.Detail)
		}
	}
	if err := rows.Err(); err != nil {
		return "", false, err
	}
	return hex.EncodeToString(h.Sum(nil)), anyRows, nil
}

// edgeColumns and edgeOrder are the select list and sort of every edge read, over relationships r and evidence e.
const (
	edgeColumns = `r.src_kind, r.src_id, r.type, r.dst_kind, r.dst_id, r.tier, r.confidence, r.rule_id, r.layer,
		e.kind, e.path, e.content_oid, e.commit_oid, e.symbol_key, e.start_line, e.end_line, e.excerpt, e.detail`
	edgeOrder = `r.src_kind, r.src_id, r.type, r.dst_kind, r.dst_id, r.rule_id`
)
