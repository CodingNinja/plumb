package derive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/decay"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(decayEngine{})
	Register(decayScoresEngine{})
}

// decayEngine is the L1 engine of the decay statistics (§10.11, engines/decay): per document and scope (member
// subsystem, direct file dependency) it writes cochange_stats from the default snapshot's first-parent history.
// The history is windowed to decay.MaxWindowCommits commits from the tip, so a repository with millions of commits
// costs the same as one with five thousand; the counts are recomputed over that window each run (the rows carry
// through_commit_oid, so a reader knows how fresh they are). The decisions are in decisions/m5-24-decay.md.
type decayEngine struct{}

// Spec implements Engine.
func (decayEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: decay.EngineStats, Pack: engine.PackCore, Version: 1, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshots.tip_commit_id", "commits.oid", "commits.parent_oids", "commits.committer_time",
			"commit_files.commit_id", "commit_files.path",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent", "documents.id",
			"subsystems.key", "subsystems.root_paths", "entity_members.owner_kind", "entity_members.owner_id",
			"entity_members.member_kind", "entity_members.member_id",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"cochange_stats.doc_id", "cochange_stats.scope_kind", "cochange_stats.scope_id",
			"cochange_stats.scope_changes", "cochange_stats.co_updates", "cochange_stats.missed_since_doc_change",
			"cochange_stats.p_update", "cochange_stats.lift", "cochange_stats.through_commit_oid",
		},
	}
}

// Run implements Engine. cochange_stats is per repository, so only the default snapshot derives it.
func (decayEngine) Run(ctx context.Context, env *Env) error {
	if env.Index == nil || env.Documents == nil || env.Graph == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: decay needs the Index, Documents, Graph and IndexDB", ErrInput)
	}
	if env.Key != env.Default {
		return nil
	}
	tip, err := snapshotTip(ctx, env)
	if err != nil || tip.IsZero() {
		return err
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("decay: documents: %w", err)
	}
	docPaths := make(map[string]bool, len(snap))
	for i := range snap {
		docPaths[snap[i].Path.String()] = true
	}
	commits, err := firstParentWindow(ctx, env, tip)
	if err != nil {
		return err
	}
	hist := decay.NewHistory(commits, docPaths)
	subs, err := docSubsystemScopes(ctx, env)
	if err != nil {
		return err
	}
	files, err := docFileScopes(ctx, env)
	if err != nil {
		return err
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("decay: views: %w", err)
	}
	// A doc that left the default snapshot keeps no co-change rows: a cold index never wrote them (§15.3 #7).
	if err := dropDepartedCochange(ctx, env, views, snap); err != nil {
		return err
	}
	through := tip.String()
	for i := range snap {
		d := &snap[i]
		uid := d.Doc.String()
		scopes := slices.Concat(subs[uid], files[uid])
		stats := hist.Stats(d.Path.String(), d.Intent, scopes, docPaths)
		rows := make([]store.CochangeRecord, 0, len(stats))
		for _, st := range stats {
			rows = append(rows, store.CochangeRecord{
				DocID: uid, ScopeKind: store.CochangeScope(st.Kind), ScopeID: st.ID,
				ScopeChanges: st.N, CoUpdates: st.K, MissedSinceDocChange: st.M,
				PUpdate: st.P, Lift: st.Lift, ThroughCommitOID: through,
			})
		}
		if err := views.Update(ctx, func(tx store.ViewTx) error {
			return tx.ReplaceCochange(uid, slices.Values(rows))
		}); err != nil {
			return fmt.Errorf("decay: write %s: %w", d.Path, err)
		}
	}
	return nil
}

// dropDepartedCochange clears the co-change rows of the docs that are not in the default snapshot: in a dirty run
// the dirty docs it no longer holds (a doc that left is dirty), in a full run every known doc it does not hold.
func dropDepartedCochange(ctx context.Context, env *Env, views *recindex.Views, snap []store.SnapshotDocumentRecord) error {
	held := make(map[core.DocUID]bool, len(snap))
	for i := range snap {
		held[snap[i].Doc] = true
	}
	candidates := env.Dirty.Docs()
	if env.Dirty.Full() {
		all, err := pageAll(func(p store.Page) ([]store.DocumentRecord, store.Cursor, error) { return env.Documents.Documents(ctx, p) })
		if err != nil {
			return fmt.Errorf("decay: documents: %w", err)
		}
		for i := range all {
			candidates = append(candidates, all[i].UID)
		}
	}
	var gone []string
	for _, d := range candidates {
		if !held[d] {
			gone = append(gone, d.String())
		}
	}
	if len(gone) == 0 {
		return nil
	}
	return views.Update(ctx, func(tx store.ViewTx) error {
		for _, uid := range gone {
			if err := tx.ReplaceCochange(uid, slices.Values([]store.CochangeRecord(nil))); err != nil {
				return err
			}
		}
		return nil
	})
}

// snapshotTip returns the tip commit of env.Key's snapshot.
func snapshotTip(ctx context.Context, env *Env) (core.ObjectID, error) {
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return core.ObjectID{}, fmt.Errorf("decay: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == env.Key {
			return snaps[i].Tip, nil
		}
	}
	return core.ObjectID{}, nil
}

// firstParentWindow walks the first-parent chain from tip, at most decay.MaxWindowCommits commits deep, and
// returns it oldest first. It reads the index only (never git).
func firstParentWindow(ctx context.Context, env *Env, tip core.ObjectID) ([]decay.Commit, error) {
	var newest []decay.Commit
	for next := tip; !next.IsZero() && len(newest) < decay.MaxWindowCommits; {
		c, err := env.Index.Commit(ctx, next)
		if errors.Is(err, store.ErrNotFound) {
			break
		}
		if err != nil {
			return nil, fmt.Errorf("decay: commit %s: %w", next, err)
		}
		files, err := pageAll(func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
			return env.Index.CommitFiles(ctx, next, p)
		})
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, fmt.Errorf("decay: files of %s: %w", next, err)
		}
		dc := decay.Commit{Time: c.Commit.CommittedAt.Unix(), Paths: make([]string, 0, len(files))}
		for j := range files {
			dc.Paths = append(dc.Paths, files[j].Path.String())
		}
		newest = append(newest, dc)
		next = core.ObjectID{}
		if len(c.Commit.Parents) > 0 {
			next = c.Commit.Parents[0]
		}
	}
	slices.Reverse(newest)
	return newest, nil
}

// docSubsystemScopes returns, per document uid, the subsystem scopes it is a member of (scope id = subsystem key,
// prefixes = the subsystem's root paths), sorted by key.
func docSubsystemScopes(ctx context.Context, env *Env) (map[string][]decay.Scope, error) {
	ss, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, fmt.Errorf("decay: subsystems: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return ss.Subsystems(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("decay: subsystems: %w", err)
	}
	out := map[string][]decay.Scope{}
	for i := range recs {
		r := &recs[i]
		owner := store.OwnerRef{Kind: store.OwnerSubsystem, Key: r.Key}
		mem, err := pageAll(func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
			return ss.Members(ctx, env.Key, owner, p)
		})
		if err != nil {
			return nil, fmt.Errorf("decay: members of %s: %w", r.Key, err)
		}
		sc := decay.Scope{Kind: decay.ScopeSubsystem, ID: r.Key, Prefixes: r.RootPaths}
		for j := range mem {
			if mem[j].MemberKind == store.MemberDoc {
				out[mem[j].MemberID] = append(out[mem[j].MemberID], sc)
			}
		}
	}
	for _, v := range out {
		slices.SortFunc(v, func(a, b decay.Scope) int { return cmp.Compare(a.ID, b.ID) })
	}
	return out, nil
}

// docFileScopes returns, per document uid, its direct file dependencies (outbound references, documents and
// describes edges to files), sorted by path and capped at decay.MaxFileScopes.
func docFileScopes(ctx context.Context, env *Env) (map[string][]decay.Scope, error) {
	recs, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{
			Types:  []engine.EdgeType{engine.EdgeReferences, engine.EdgeDocuments, engine.EdgeDescribes},
			Layers: []engine.Layer{engine.L1},
		}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("decay: edges: %w", err)
	}
	paths := map[string][]string{}
	for i := range recs {
		e := &recs[i].Edge
		if e.Src.Kind == engine.NodeDoc && e.Dst.Kind == engine.NodeFile {
			paths[e.Src.ID] = append(paths[e.Src.ID], e.Dst.ID)
		}
	}
	out := make(map[string][]decay.Scope, len(paths))
	for uid, ps := range paths {
		slices.Sort(ps)
		ps = slices.Compact(ps)
		if len(ps) > decay.MaxFileScopes {
			ps = ps[:decay.MaxFileScopes]
		}
		for _, p := range ps {
			// A prefix covers the file itself and, when the reference names a directory ("Sources/EngineTrim/"),
			// every file under it.
			out[uid] = append(out[uid], decay.Scope{Kind: decay.ScopeFile, ID: p, Prefixes: []string{p}})
		}
	}
	return out, nil
}

// decayScoresEngine is the L2 engine of the decay scores (§10.11): from the stored statistics it sets
// doc_scores.decay_sensitivity (the highest p over the document's scopes, or its intent prior) and decay_risk (the
// highest reported risk, nil when no scope has n >= 5 and lift >= 1.5). Decay never enters the freshness score.
type decayScoresEngine struct{}

// Spec implements Engine.
func (decayScoresEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: decay.EngineScores, Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.intent",
			"cochange_stats.doc_id", "cochange_stats.scope_kind", "cochange_stats.scope_id",
			"cochange_stats.scope_changes", "cochange_stats.co_updates", "cochange_stats.missed_since_doc_change",
			"cochange_stats.p_update", "cochange_stats.lift",
		},
		Writes: []engine.Column{"doc_scores.decay_sensitivity", "doc_scores.decay_risk"},
	}
}

// Run implements Engine.
func (decayScoresEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: decay_scores is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Scores == nil || env.IndexDB == nil {
		return fmt.Errorf("%w: decay_scores needs the Documents, Scores and IndexDB", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("decay_scores: documents: %w", err)
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("decay_scores: views: %w", err)
	}
	out := make([]store.DecayScore, 0, len(snap))
	for i := range snap {
		d := &snap[i]
		rows, err := pageAll(func(p store.Page) ([]store.CochangeRecord, store.Cursor, error) {
			return views.Cochange(ctx, d.Doc.String(), p)
		})
		if err != nil {
			return fmt.Errorf("decay_scores: %s: %w", d.Path, err)
		}
		stats := make([]decay.Stat, len(rows))
		for j := range rows {
			r := &rows[j]
			stats[j] = decay.Stat{
				Kind: string(r.ScopeKind), ID: r.ScopeID, N: r.ScopeChanges, K: r.CoUpdates,
				M: r.MissedSinceDocChange, P: r.PUpdate, Lift: r.Lift,
			}
		}
		ds := store.DecayScore{Doc: d.Doc}
		if v, ok := decay.Sensitivity(stats, d.Intent); ok {
			ds.DecaySensitivity = &v
		}
		if r, _, ok := decay.MaxRisk(stats); ok {
			ds.DecayRisk = &r
		}
		out = append(out, ds)
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		return tx.SetDecay(env.Key, slices.Values(out))
	}); err != nil {
		return fmt.Errorf("decay_scores: write: %w", err)
	}
	return nil
}
