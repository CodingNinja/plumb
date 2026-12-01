package derive

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ideas"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/engines/sysgraph"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(ideasEngine{}) }

// ideasEngine is the L1 ideas engine (APP_DESIGN §10.10, engines/ideas): it finds the ideas each document parked
// (alternatives, deferred and rejected items, open questions, the non-chosen options of its decisions, the unchecked
// tasks of a completed plan, TODO/FIXME comments) and writes the ideas table through the DecisionStore, one replace
// per source content. A dirty run re-derives the dirty documents only; the abandoned rule reads the tip's commit
// time and whether anything links to the source at the time the document is derived.
type ideasEngine struct{}

// Spec implements Engine.
func (ideasEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "ideas", Pack: engine.PackCore, Version: 6, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.lifecycle_base",
			"commits.oid", "commits.committer_time",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.rule_id",
			// the systems and their member documents attribute each idea to a system (version 2).
			"subsystems.key", "subsystems.root_paths", "subsystems.status", "entity_members.owner_kind",
			"entity_members.owner_id", "entity_members.member_kind", "entity_members.member_id", "entity_members.weight",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"ideas.key", "ideas.title", "ideas.summary", "ideas.status", "ideas.source_content_id", "ideas.source_doc_id",
			"ideas.source_anchor", "ideas.source_line", "ideas.source_commit_oid", "ideas.reasoning", "ideas.why_not",
			"ideas.revisit_condition", "ideas.related_decision_key", "ideas.subsystem_key", "ideas.related_paths", "ideas.extractor", "ideas.basis",
		},
	}
}

// Run implements Engine.
func (ideasEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Extractor == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: ideas needs the Documents, Extractor and IndexDB", ErrInput)
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("ideas: documents: %w", err)
	}
	ds, err := recindex.NewDecisions(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("ideas: store: %w", err)
	}
	shared, err := defaultContents(ctx, env)
	if err != nil {
		return err
	}
	ctxs := &ideasContext{env: env, ctx: ctx, docs: docs, commits: map[core.ObjectID]time.Time{}}
	type replace struct {
		oid  core.ContentOID
		rows []store.IdeaRecord
	}
	var writes []replace
	var stored map[core.ContentOID][]store.IdeaRecord
	seen := map[core.ContentOID]bool{}
	for i := range docs {
		d := &docs[i]
		// A content the default shows is the default's to derive (fp-67), and one this snapshot shows alone is
		// re-derived every run, so a content that left the default does not keep the default's version.
		if seen[d.Content] || shared[d.Content] {
			continue
		}
		dirty := env.Dirty.HasDoc(d.Doc)
		if !dirty && env.Key == env.Default {
			continue
		}
		seen[d.Content] = true
		rows, err := ctxs.derive(d)
		if err != nil {
			return err
		}
		if !dirty {
			if stored == nil {
				if stored, err = storedIdeas(ctx, env, ds); err != nil {
					return err
				}
			}
			if sameIdeas(rows, stored[d.Content]) {
				continue
			}
		}
		writes = append(writes, replace{d.Content, rows})
	}
	if len(writes) > 0 {
		err := ds.Update(ctx, func(tx store.DecisionTx) error {
			for _, w := range writes {
				if err := tx.ReplaceIdeasForContent(w.oid, slices.Values(w.rows)); err != nil {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
	}
	return attributeIdeas(ctx, env, ds, shared)
}

// defaultContents returns the contents the default snapshot shows, when the derived snapshot is another one. Ideas
// are stored per content, but derived in a snapshot's context (lifecycle, last change, tip, links): so that the
// stored ideas do not depend on which snapshot wrote them last (invariant 7, fp-67), a content the default shows is
// derived and attributed by the default only.
func defaultContents(ctx context.Context, env *Env) (map[core.ContentOID]bool, error) {
	if env.Key == env.Default || env.Default == (store.SnapshotKey{}) {
		return nil, nil
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Default, p)
	})
	switch {
	case errors.Is(err, store.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("ideas: default documents: %w", err)
	}
	out := make(map[core.ContentOID]bool, len(docs))
	for i := range docs {
		out[docs[i].Content] = true
	}
	return out, nil
}

// storedIdeas returns the ideas visible in the snapshot, by source content.
func storedIdeas(ctx context.Context, env *Env, ds store.DecisionStore) (map[core.ContentOID][]store.IdeaRecord, error) {
	visible, err := pageAll(func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return ds.Ideas(ctx, env.Key, store.IdeaFilter{}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("ideas: stored: %w", err)
	}
	out := map[core.ContentOID][]store.IdeaRecord{}
	for _, v := range visible {
		if !v.SourceContent.IsZero() {
			out[v.SourceContent] = append(out[v.SourceContent], v)
		}
	}
	return out, nil
}

// sameIdeas reports whether derived rows equal the stored ones, leaving out the columns other writers own.
func sameIdeas(derived, stored []store.IdeaRecord) bool {
	if len(derived) != len(stored) {
		return false
	}
	norm := func(rows []store.IdeaRecord) []store.IdeaRecord {
		out := slices.Clone(rows)
		for i := range out {
			out[i].Subsystem, out[i].AICacheKey = "", ""
		}
		slices.SortFunc(out, func(a, b store.IdeaRecord) int {
			if c := strings.Compare(a.Key, b.Key); c != 0 {
				return c
			}
			return a.SourceLine - b.SourceLine
		})
		return out
	}
	return slices.Equal(norm(derived), norm(stored))
}

// maxIdeaPlacePaths is how many of an idea's related paths are tried when its own document is in no system.
const maxIdeaPlacePaths = 3

// attributeIdeas writes ideas.subsystem_key for every idea visible in the snapshot (pp-06, the rule of
// decisions/sys-map-backend.md as the decisions engine applies it): the strongest member system of the idea's source
// document, else the system whose root holds that document's path, else the one holding the first of its related
// code paths. An idea with none is left without a system, and one whose system left the snapshot is cleared. It runs
// every time, even when no document changed, since the systems may have.
func attributeIdeas(ctx context.Context, env *Env, ds store.DecisionStore, shared map[core.ContentOID]bool) error {
	in, err := loadPlacement(ctx, env)
	if err != nil {
		return fmt.Errorf("ideas: systems: %w", err)
	}
	visible, err := pageAll(func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return ds.Ideas(ctx, env.Key, store.IdeaFilter{}, p)
	})
	if err != nil {
		return fmt.Errorf("ideas: visible: %w", err)
	}
	// The ideas of a content the default shows are the default's to attribute (fp-67).
	visible = slices.DeleteFunc(visible, func(v store.IdeaRecord) bool { return shared[v.SourceContent] })
	for i := range visible {
		v := &visible[i]
		in.Decisions = append(in.Decisions, sysgraph.Decision{Key: v.Key, DocID: v.SourceDocID})
		for _, p := range relatedPlacePaths(v.RelatedPaths) {
			in.Decisions = append(in.Decisions, sysgraph.Decision{Key: v.Key, Path: p})
		}
	}
	of := sysgraph.Attribute(in)
	var rows []store.DecisionSystem
	seen := map[string]bool{}
	for i := range visible {
		k := visible[i].Key
		if seen[k] {
			continue
		}
		seen[k] = true
		if of[k] != visible[i].Subsystem {
			rows = append(rows, store.DecisionSystem{Key: k, System: of[k]})
		}
	}
	if len(rows) == 0 {
		return nil
	}
	if err := ds.Update(ctx, func(tx store.DecisionTx) error { return tx.SetIdeaSystems(rows) }); err != nil {
		return fmt.Errorf("ideas: write systems: %w", err)
	}
	return nil
}

// relatedPlacePaths returns the first few paths of the related_paths column (a JSON array).
func relatedPlacePaths(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	out, _, _ = ideas.DecodeRelated(out)
	out = slices.DeleteFunc(out, func(p string) bool { return p == "" })
	if len(out) > maxIdeaPlacePaths {
		out = out[:maxIdeaPlacePaths]
	}
	return out
}

// ideasContext holds what is looked up at most once per run.
type ideasContext struct {
	env *Env
	ctx context.Context

	tipDone  bool
	tip      time.Time
	linkDone bool
	linked   map[string]bool
	commits  map[core.ObjectID]time.Time

	docs       []store.SnapshotDocumentRecord
	msDone     bool
	milestones map[string]ideas.Milestone
}

// maxMilestoneDocs bounds how many plan documents are read to name a milestone.
const maxMilestoneDocs = 60

// milestone names the milestone id ("M4b") from the repository's plans: the documents under a plans folder or named
// roadmap (the roadmap first). They are read once per run, and only when an idea's revisit condition names one.
func (c *ideasContext) milestone(id string) (ideas.Milestone, bool) {
	if !c.msDone {
		c.msDone = true
		c.milestones = map[string]ideas.Milestone{}
		var plans []string
		byPath := map[string]*store.SnapshotDocumentRecord{}
		for i := range c.docs {
			p := c.docs[i].Path.String()
			lp := strings.ToLower(p)
			if strings.Contains(lp, "plans/") || strings.Contains(lp, "roadmap") {
				plans = append(plans, p)
				byPath[p] = &c.docs[i]
			}
		}
		slices.SortStableFunc(plans, func(a, b string) int {
			ra, rb := strings.Contains(strings.ToLower(a), "roadmap"), strings.Contains(strings.ToLower(b), "roadmap")
			switch {
			case ra && !rb:
				return -1
			case rb && !ra:
				return 1
			}
			return strings.Compare(a, b)
		})
		if len(plans) > maxMilestoneDocs {
			plans = plans[:maxMilestoneDocs]
		}
		for _, p := range plans {
			b, avail, err := docRead(c.ctx, c.env, byPath[p])
			if err != nil || avail != repo.Present {
				continue
			}
			for mid, name := range ideas.FindMilestones(string(b)) {
				if _, ok := c.milestones[mid]; !ok {
					c.milestones[mid] = ideas.Milestone{ID: mid, Name: name, Path: p}
				}
			}
		}
	}
	m, ok := c.milestones[id]
	return m, ok
}

// derive returns the idea rows of one document's content.
func (c *ideasContext) derive(d *store.SnapshotDocumentRecord) ([]store.IdeaRecord, error) {
	out, avail, err := docOutput(c.ctx, c.env, d)
	if err != nil {
		return nil, fmt.Errorf("ideas: %s: output: %w", d.Path, err)
	}
	if avail != repo.Present {
		return nil, nil
	}
	in := &ideas.Doc{Path: d.Path.String(), Sections: out.Sections, Lifecycle: d.LifecycleBase, Milestones: c.milestone}
	for i := range out.Decisions {
		dec := &out.Decisions[i]
		for _, o := range dec.Options {
			in.Options = append(in.Options, ideas.Option{
				DecisionKey: dec.Key, Title: o.Title, Outcome: string(o.Outcome), Reason: o.Reason,
				Anchor: dec.SourceAnchor, Line: dec.SourceRange.StartLine,
			})
		}
	}
	for i := range out.Ideas {
		in.Extracted = append(in.Extracted, fromRecord(&out.Ideas[i]))
	}
	// The text is read only when a heading or a completed plan's tasks can give ideas.
	if needsText(in.Sections, d.LifecycleBase, &out.Content) {
		b, avail, err := docRead(c.ctx, c.env, d)
		if err != nil {
			return nil, fmt.Errorf("ideas: %s: bytes: %w", d.Path, err)
		}
		if avail == repo.Present {
			in.Text = string(b)
		}
	}
	if in.Text == "" && len(in.Options) == 0 && len(in.Extracted) == 0 {
		return nil, nil
	}
	if in.LastChange, err = c.commitTime(d.LastChanged); err != nil {
		return nil, err
	}
	if in.Linked, err = c.isLinked(d.Doc.String()); err != nil {
		return nil, err
	}
	tip, err := c.tipTime()
	if err != nil {
		return nil, err
	}
	found := ideas.Derive(in, tip)
	rows := make([]store.IdeaRecord, 0, len(found))
	for i := range found {
		rows = append(rows, toRecord(&found[i], d))
	}
	return rows, nil
}

func needsText(secs []doc.Section, lifecycle string, c *adapter.Content) bool {
	return ideas.WantsText(secs, lifecycle == "completed" && c.TasksTotal > c.TasksChecked)
}

func (c *ideasContext) commitTime(oid core.ObjectID) (time.Time, error) {
	if oid.IsZero() || c.env.Index == nil {
		return time.Time{}, nil
	}
	if t, ok := c.commits[oid]; ok {
		return t, nil
	}
	sc, err := c.env.Index.Commit(c.ctx, oid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		c.commits[oid] = time.Time{}
		return time.Time{}, nil
	case err != nil:
		return time.Time{}, fmt.Errorf("ideas: commit %s: %w", oid, err)
	}
	c.commits[oid] = sc.Commit.CommittedAt
	return sc.Commit.CommittedAt, nil
}

// tipTime is the commit time of the derived snapshot's tip (zero for a folder or an unknown tip).
func (c *ideasContext) tipTime() (time.Time, error) {
	if c.tipDone || c.env.Index == nil {
		return c.tip, nil
	}
	c.tipDone = true
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return c.env.Index.Snapshots(c.ctx, p)
	})
	if err != nil {
		return time.Time{}, fmt.Errorf("ideas: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == c.env.Key {
			c.tip, err = c.commitTime(snaps[i].Tip)
			return c.tip, err
		}
	}
	return c.tip, nil
}

// isLinked reports whether another document links to doc (links@1 doc-to-doc edges).
func (c *ideasContext) isLinked(doc string) (bool, error) {
	if !c.linkDone {
		c.linkDone = true
		c.linked = map[string]bool{}
		if c.env.Graph != nil {
			edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
				return c.env.Graph.Edges(c.ctx, c.env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}, p)
			})
			if err != nil {
				return false, fmt.Errorf("ideas: links: %w", err)
			}
			for i := range edges {
				e := &edges[i].Edge
				if e.Src.Kind == engine.NodeDoc && e.Dst.Kind == engine.NodeDoc && e.Src.ID != e.Dst.ID {
					c.linked[e.Dst.ID] = true
				}
			}
		}
	}
	return c.linked[doc], nil
}

func fromRecord(r *adapter.IdeaRecord) ideas.Idea {
	i := ideas.Idea{
		Key: r.Key, Title: r.Title, Summary: r.Summary, Status: ideas.Status(r.Status), Anchor: r.SourceAnchor,
		Line: r.SourceRange.StartLine, Reasoning: r.Reasoning, WhyNot: r.WhyNot, RevisitCondition: r.RevisitCondition,
		RelatedDecisionKey: r.RelatedDecisionKey, Extractor: r.Extractor, Basis: engine.Basis(r.Basis),
	}
	for _, p := range r.RelatedPaths {
		i.RelatedPaths = append(i.RelatedPaths, p.String())
	}
	return i
}

func toRecord(i *ideas.Idea, d *store.SnapshotDocumentRecord) store.IdeaRecord {
	rec := store.IdeaRecord{
		Key: i.Key, Title: i.Title, Summary: i.Summary, Status: store.IdeaStatus(i.Status), SourceContent: d.Content,
		SourceDocID: d.Doc.String(), SourceAnchor: i.Anchor, SourceLine: i.Line, SourceCommit: d.LastChanged,
		Reasoning: i.Reasoning, WhyNot: i.WhyNot, RevisitWhen: i.RevisitCondition, RelatedDecision: i.RelatedDecisionKey,
		Extractor: i.Extractor, Basis: i.Basis,
	}
	if all := append(slices.Clone(i.RelatedPaths), ideas.EncodeRelated(i.Documents, i.Milestone)...); len(all) > 0 {
		if b, err := json.Marshal(all, json.Deterministic(true)); err == nil {
			rec.RelatedPaths = string(b)
		}
	}
	return rec
}
