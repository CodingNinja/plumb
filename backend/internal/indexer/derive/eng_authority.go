package derive

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/authority"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/indexer/frontmatter"
	"plumb.app/backend/internal/store"
)

func init() { Register(authorityEngine{}) }

// authorityEngine is the L2 authority engine (APP_DESIGN §10.7, engines/authority): it scores every document 0..100
// from the terms the other engines wrote (validity, freshness, link edges, version families) and the human ledger,
// and writes doc_scores.authority with the term-by-term explanation. It always derives the whole snapshot (inbound
// counts and family winners are global). It reads lifecycle_base, never lifecycle_final (§8.6).
type authorityEngine struct{}

// Spec implements Engine.
func (authorityEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "authority", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.intent", "snapshot_documents.stance",
			"snapshot_documents.lifecycle_base", "contents.frontmatter", "commits.oid", "commits.committer_time",
			"commits.agent_kind",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			"evidence.detail",
			"doc_scores.validity", "doc_scores.freshness", "doc_scores.freshness_band",
			"ledger.doc_overrides",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks, families.RuleVersion},
		Writes:      []engine.Column{"doc_scores.authority"},
	}
}

// Run implements Engine.
func (authorityEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: authority is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Contents == nil || env.Graph == nil || env.Scores == nil {
		return fmt.Errorf("%w: authority needs the Index, Documents, Contents, Graph and Scores", ErrInput)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("authority: documents: %w", err)
	}
	links, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}, p)
	})
	if err != nil {
		return fmt.Errorf("authority: links: %w", err)
	}
	vers, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{families.RuleVersion.String()}}, p)
	})
	if err != nil {
		return fmt.Errorf("authority: version families: %w", err)
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("authority: doc scores: %w", err)
	}
	scoreOf := make(map[core.DocUID]*store.DocScoreRecord, len(scores))
	for i := range scores {
		scoreOf[scores[i].Doc] = &scores[i]
	}
	inbound, rootLinked := inboundLinks(docs, links, islandRoots(docs, links))
	losers, err := familyLosers(vers)
	if err != nil {
		return err
	}
	pins, superseded := ledgerOverrides(env.L2.Ledger)

	out := make([]store.AuthorityScore, 0, len(docs))
	for i := range docs {
		d := &docs[i]
		uid := d.Doc.String()
		in := authority.Input{
			Path: d.Path.String(), RootLinked: rootLinked[uid], Inbound: inbound[uid], FamilyLoser: losers[uid],
			Intent: d.Intent, Stance: d.Stance, LifecycleBase: d.LifecycleBase, Superseded: superseded[uid],
		}
		if p, ok := pins[uid]; ok {
			in.Pin, in.PinAtMs = p.AuthorityPin, p.At
		}
		if s := scoreOf[d.Doc]; s != nil {
			in.Validity, in.Freshness = string(s.Validity), s.Freshness
		}
		c, err := env.Contents.Content(ctx, d.Content)
		if err != nil {
			return fmt.Errorf("authority: content of %s: %w", d.Path, err)
		}
		in.Status = frontmatterStatus(c.Frontmatter)
		last, err := lastChange(ctx, env, d.LastChanged)
		if err != nil {
			return err
		}
		if last != nil {
			in.LastChangeMs = last.Commit.CommittedAt.UnixMilli()
			// commit_attribution (L2) is empty until M8: the L1 agent_kind alone says "an agent".
			in.HumanLastChange = last.Commit.AgentKind == ""
		}
		res := authority.Score(&in)
		expl, err := json.Marshal(res, json.Deterministic(true))
		if err != nil {
			return fmt.Errorf("authority: explanation of %s: %w", d.Path, err)
		}
		out = append(out, store.AuthorityScore{Doc: d.Doc, Authority: res.A, Explanation: string(expl)})
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		return tx.SetAuthority(env.Key, slices.Values(out))
	}); err != nil {
		return fmt.Errorf("authority: write: %w", err)
	}
	return nil
}

// inboundLinks counts, per document, the distinct other documents linking to it (links@1 doc-to-doc edges), and
// marks the documents some root document links to.
func inboundLinks(docs []store.SnapshotDocumentRecord, edges []store.EdgeRecord, roots map[string]bool) (count map[string]int, rooted map[string]bool) {
	known := make(map[string]bool, len(docs))
	for i := range docs {
		known[docs[i].Doc.String()] = true
	}
	seen := map[[2]string]bool{}
	count, rooted = map[string]int{}, map[string]bool{}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind != engine.NodeDoc || e.Dst.Kind != engine.NodeDoc || e.Src.ID == e.Dst.ID || !known[e.Dst.ID] {
			continue
		}
		pair := [2]string{e.Src.ID, e.Dst.ID}
		if seen[pair] {
			continue
		}
		seen[pair] = true
		count[e.Dst.ID]++
		if roots[e.Src.ID] {
			rooted[e.Dst.ID] = true
		}
	}
	return count, rooted
}

// familyLosers returns the documents that are the source of a version-family edge whose evidence says they lost.
func familyLosers(edges []store.EdgeRecord) (map[string]bool, error) {
	out := map[string]bool{}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind != engine.NodeDoc || e.Evidence == nil {
			continue
		}
		d, err := families.ParseDetail(e.Evidence.Detail)
		if err != nil {
			return nil, fmt.Errorf("authority: %w", err)
		}
		if d.ClusterKind == families.KindVersionFamily && d.Role == families.RoleSuperseded {
			out[e.Src.ID] = true
		}
	}
	return out, nil
}

// ledgerOverrides returns the human doc_overrides by document: the row itself (for its pin) and, per document, the
// latest supersession override, either "superseded by X" on the document or "supersedes it" on another row.
func ledgerOverrides(snap *ledgerview.Snapshot) (pins map[string]ledgerview.DocOverride, superseded map[string]authority.Override) {
	pins, superseded = map[string]ledgerview.DocOverride{}, map[string]authority.Override{}
	mark := func(doc string, at int64) {
		if o := superseded[doc]; !o.Present || at > o.AtMs {
			superseded[doc] = authority.Override{Present: true, AtMs: at}
		}
	}
	rows := snap.Human().Rows()
	for i := range rows.DocOverrides {
		o := rows.DocOverrides[i]
		if o.AuthorityPin != "" {
			pins[o.DocID] = o
		}
		if o.SupersededByDocID != "" {
			mark(o.DocID, o.At)
		}
		if o.SupersedesDocID != "" {
			mark(o.SupersedesDocID, o.At)
		}
	}
	return pins, superseded
}

// frontmatterStatus is the string value of the frontmatter's "status" key, "" for none or a frontmatter that is not
// an object (the parse error is the adapter's to report).
func frontmatterStatus(fm string) string { return frontmatter.String(fm, "status") }

// lastChange returns the stored last-change commit of a document, nil when it is zero or the index does not hold it.
func lastChange(ctx context.Context, env *Env, oid core.ObjectID) (*store.StoredCommit, error) {
	if oid.IsZero() {
		return nil, nil
	}
	c, err := env.Index.Commit(ctx, oid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("authority: commit %s: %w", oid, err)
	}
	return &c, nil
}
