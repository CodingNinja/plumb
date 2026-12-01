package index

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"hash"
	"iter"
	"math"
	"time"

	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityViews is the feed entity kind of the view store (S4): one row per call, with the entity id of the table
// written ("change_reports", "cochange/<doc id>", "capsules", "briefings", "health_reports").
const EntityViews = "views"

// Views is the SQLite implementation of store.ViewStore for one repository's index (tables change_reports,
// cochange_stats, capsules, briefings and health_reports, §9.2).
type Views struct {
	db   *infra.DB
	repo string
	x    *Index // serves the paged reads
}

var _ store.ViewStore = (*Views)(nil)

// NewViews returns the view store of repository repoID on db, which must be an opened index database with a writer
// lane; a read-only DB serves only the reader side.
func NewViews(db *infra.DB, repoID string) (*Views, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Views{db: db, repo: repoID, x: &Index{db: db, repo: repoID}}, nil
}

type viewRecorder struct {
	steps []func(*unit) error
	err   error
}

var _ store.ViewTx = (*viewRecorder)(nil)

func (r *viewRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.ViewWriter.
func (v *Views) Update(ctx context.Context, fn func(store.ViewTx) error) error {
	rec := &viewRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	for _, step := range rec.steps {
		err := v.db.Update(ctx, func(tx *infra.Tx) error {
			return step(&unit{tx: tx, repo: v.repo, snapshots: map[store.SnapshotKey]snapshotRow{}})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func ms(t time.Time) int64 { return t.UTC().UnixMilli() }

func validJSON(what string, b []byte) error {
	if !jsontext.Value(b).IsValid() {
		return fmt.Errorf("index: %s is not valid JSON", what)
	}
	return nil
}

func unitInterval(what string, f float64) error {
	if math.IsNaN(f) || f < 0 || f > 1 {
		return fmt.Errorf("index: %s %v is outside [0, 1]", what, f)
	}
	return nil
}

// viewHash accumulates the hash of what a unit wrote, for its feed row.
type viewHash struct {
	h hash.Hash
	n int
}

func newViewHash() *viewHash { return &viewHash{h: sha256.New()} }

func (v *viewHash) add(format string, a ...any) {
	v.n++
	_, _ = fmt.Fprintf(v.h, format+"\n", a...)
}

// emit writes the unit's feed row: a delete without a hash when nothing was written.
func (v *viewHash) emit(u *unit, id, view string) error {
	if v.n == 0 {
		return u.emit(EntityViews, id, view, store.OpDelete, "")
	}
	return u.emit(EntityViews, id, view, store.OpUpsert, hex.EncodeToString(v.h.Sum(nil)))
}

// PutChangeReports implements store.ViewTx.
func (r *viewRecorder) PutChangeReports(reports iter.Seq[store.ChangeReportRecord]) error {
	r.steps = append(r.steps, func(u *unit) error {
		h := newViewHash()
		for c := range reports {
			switch {
			case c.OldContentOID == "" || c.NewContentOID == "":
				return errors.New("index: a change report needs both content oids")
			case c.RuleVersion <= 0:
				return fmt.Errorf("index: change report rule version %d is not positive", c.RuleVersion)
			}
			if err := errors.Join(validJSON("a change report", c.Report), unitInterval("rewrite ratio", c.RewriteRatio)); err != nil {
				return err
			}
			if err := u.exec(`INSERT OR REPLACE INTO change_reports(old_content_oid, new_content_oid, rule_version, report, rewrite_ratio)
				VALUES (?, ?, ?, ?, ?)`, c.OldContentOID, c.NewContentOID, c.RuleVersion, string(c.Report), c.RewriteRatio); err != nil {
				return err
			}
			h.add("%q %q %d %s %v", c.OldContentOID, c.NewContentOID, c.RuleVersion, c.Report, c.RewriteRatio)
		}
		return h.emit(u, "change_reports", ViewPrimary)
	})
	return nil
}

// ReplaceCochange implements store.ViewTx.
func (r *viewRecorder) ReplaceCochange(docID string, rows iter.Seq[store.CochangeRecord]) error {
	if docID == "" {
		return r.fail(errors.New("index: a co-change replace needs a document id"))
	}
	r.steps = append(r.steps, func(u *unit) error {
		if err := u.exec(`DELETE FROM cochange_stats WHERE repo_id = ? AND doc_id = ?`, u.repo, docID); err != nil {
			return err
		}
		h := newViewHash()
		seen := map[[2]string]bool{}
		for c := range rows {
			k := [2]string{string(c.ScopeKind), c.ScopeID}
			switch {
			case !c.ScopeKind.Valid() || c.ScopeID == "":
				return fmt.Errorf("index: co-change row %q %q is not a valid scope", c.ScopeKind, c.ScopeID)
			case seen[k]:
				return fmt.Errorf("index: two co-change rows for scope %s %s", c.ScopeKind, c.ScopeID)
			case c.ScopeChanges < 0 || c.CoUpdates < 0 || c.MissedSinceDocChange < 0:
				return fmt.Errorf("index: co-change row %s %s has a negative count", c.ScopeKind, c.ScopeID)
			case c.ThroughCommitOID == "":
				return fmt.Errorf("index: co-change row %s %s has no through commit", c.ScopeKind, c.ScopeID)
			}
			if err := unitInterval("p_update", c.PUpdate); err != nil {
				return err
			}
			if math.IsNaN(c.Lift) || c.Lift < 0 {
				return fmt.Errorf("index: co-change lift %v is invalid", c.Lift)
			}
			seen[k] = true
			if err := u.exec(`INSERT INTO cochange_stats(repo_id, doc_id, scope_kind, scope_id, scope_changes, co_updates,
					missed_since_doc_change, p_update, lift, through_commit_oid) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
				u.repo, docID, string(c.ScopeKind), c.ScopeID, c.ScopeChanges, c.CoUpdates, c.MissedSinceDocChange,
				c.PUpdate, c.Lift, c.ThroughCommitOID); err != nil {
				return err
			}
			h.add("%q %q %d %d %d %v %v %q", c.ScopeKind, c.ScopeID, c.ScopeChanges, c.CoUpdates, c.MissedSinceDocChange, c.PUpdate, c.Lift, c.ThroughCommitOID)
		}
		return h.emit(u, "cochange/"+docID, ViewPrimary)
	})
	return nil
}

// replaceSnapshotRows is one unit of a snapshot table: delete the snapshot's rows, then put each item.
func replaceSnapshotRows[T any](r *viewRecorder, key store.SnapshotKey, table, id string, items iter.Seq[T],
	put func(u *unit, snapID int64, item *T, h *viewHash) error,
) error {
	if !key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", key.Kind))
	}
	r.steps = append(r.steps, func(u *unit) error {
		snap, err := u.snapshot(key)
		if err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM `+table+` WHERE snapshot_id = ?`, snap.id); err != nil {
			return err
		}
		h := newViewHash()
		for it := range items {
			if err := put(u, snap.id, &it, h); err != nil {
				return err
			}
		}
		return h.emit(u, id, feedView(key, snap.primary))
	})
	return nil
}

// ReplaceCapsules implements store.ViewTx.
func (r *viewRecorder) ReplaceCapsules(key store.SnapshotKey, capsules iter.Seq[store.CapsuleRecord]) error {
	seen := map[[2]any]bool{}
	return replaceSnapshotRows(r, key, "capsules", "capsules", capsules, func(u *unit, snapID int64, c *store.CapsuleRecord, h *viewHash) error {
		k := [2]any{c.Subsystem, c.BudgetTokens}
		switch {
		case c.Subsystem == "" || c.CapsuleHash == "":
			return errors.New("index: a capsule needs a subsystem and a hash")
		case c.BudgetTokens <= 0 || c.TokenEstimate < 0:
			return fmt.Errorf("index: capsule %s has a bad budget or token estimate", c.Subsystem)
		case seen[k]:
			return fmt.Errorf("index: two capsules for %s at budget %d", c.Subsystem, c.BudgetTokens)
		}
		if err := validJSON("a capsule", c.JSON); err != nil {
			return err
		}
		seen[k] = true
		if err := u.exec(`INSERT INTO capsules(snapshot_id, subsystem_key, budget_tokens, capsule_hash, token_estimate, markdown, json, built_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, snapID, c.Subsystem, c.BudgetTokens, c.CapsuleHash, c.TokenEstimate, c.Markdown, string(c.JSON), ms(c.BuiltAt)); err != nil {
			return err
		}
		h.add("%q %d %q %d %d", c.Subsystem, c.BudgetTokens, c.CapsuleHash, c.TokenEstimate, ms(c.BuiltAt))
		return nil
	})
}

// ReplaceBriefings implements store.ViewTx.
func (r *viewRecorder) ReplaceBriefings(key store.SnapshotKey, briefings iter.Seq[store.BriefingRecord]) error {
	seen := map[store.BriefingStage]bool{}
	return replaceSnapshotRows(r, key, "briefings", "briefings", briefings, func(u *unit, snapID int64, b *store.BriefingRecord, h *viewHash) error {
		switch {
		case !b.Stage.Valid():
			return fmt.Errorf("index: unknown briefing stage %q", b.Stage)
		case seen[b.Stage]:
			return fmt.Errorf("index: two briefings of stage %s", b.Stage)
		}
		if err := validJSON("a briefing", b.JSON); err != nil {
			return err
		}
		seen[b.Stage] = true
		if err := u.exec(`INSERT INTO briefings(snapshot_id, stage, json, built_at) VALUES (?, ?, ?, ?)`,
			snapID, string(b.Stage), string(b.JSON), ms(b.BuiltAt)); err != nil {
			return err
		}
		h.add("%q %s %d", b.Stage, b.JSON, ms(b.BuiltAt))
		return nil
	})
}

// ReplaceHealthReports implements store.ViewTx.
func (r *viewRecorder) ReplaceHealthReports(key store.SnapshotKey, reports iter.Seq[store.HealthReportRecord]) error {
	seen := map[int64]bool{}
	return replaceSnapshotRows(r, key, "health_reports", "health_reports", reports, func(u *unit, snapID int64, c *store.HealthReportRecord, h *viewHash) error {
		at := ms(c.ComputedAt)
		if seen[at] {
			return fmt.Errorf("index: two health reports computed at %d", at)
		}
		if err := errors.Join(validJSON("health metrics", c.Metrics), validJSON("health counts", c.Counts)); err != nil {
			return err
		}
		seen[at] = true
		if err := u.exec(`INSERT INTO health_reports(snapshot_id, computed_at, metrics, counts, headline) VALUES (?, ?, ?, ?, ?)`,
			snapID, at, string(c.Metrics), string(c.Counts), c.Headline); err != nil {
			return err
		}
		h.add("%d %s %s %q", at, c.Metrics, c.Counts, c.Headline)
		return nil
	})
}

// ReplaceSystemGraphs implements store.ViewTx.
func (r *viewRecorder) ReplaceSystemGraphs(key store.SnapshotKey, graphs iter.Seq[store.SystemGraphRecord]) error {
	n := 0
	return replaceSnapshotRows(r, key, "system_graphs", "system_graphs", graphs, func(u *unit, snapID int64, g *store.SystemGraphRecord, h *viewHash) error {
		if n++; n > 1 {
			return errors.New("index: two system graphs for one snapshot")
		}
		if err := errors.Join(validJSON("a system graph", g.Graph), validJSON("system decision counts", g.DecisionCounts)); err != nil {
			return err
		}
		if err := u.exec(`INSERT INTO system_graphs(snapshot_id, graph, decision_counts, built_at) VALUES (?, ?, ?, ?)`,
			snapID, string(g.Graph), string(g.DecisionCounts), ms(g.BuiltAt)); err != nil {
			return err
		}
		h.add("%s %s %d", g.Graph, g.DecisionCounts, ms(g.BuiltAt))
		return nil
	})
}

// ReplaceDecisionWatches implements store.ViewTx.
func (r *viewRecorder) ReplaceDecisionWatches(key store.SnapshotKey, rows iter.Seq[store.DecisionWatchRecord]) error {
	seen := map[[2]string]bool{}
	return replaceSnapshotRows(r, key, "decision_watches", "decision_watches", rows, func(u *unit, snapID int64, w *store.DecisionWatchRecord, h *viewHash) error {
		switch {
		case w.DecisionKey == "" || w.ID == "" || w.Pattern == "" || w.Text == "":
			return errors.New("index: a decision watch needs a decision key, an id, a pattern and its words")
		case w.Kind != "package" && w.Kind != "import" && w.Kind != "keyword" && w.Kind != "path_glob":
			return fmt.Errorf("index: decision watch %s has an unknown kind %q", w.ID, w.Kind)
		case seen[[2]string{w.DecisionKey, w.ID}]:
			return fmt.Errorf("index: two watches %s for decision %s", w.ID, w.DecisionKey)
		}
		seen[[2]string{w.DecisionKey, w.ID}] = true
		if err := u.exec(`INSERT INTO decision_watches(snapshot_id, decision_key, watch_id, ordinal, kind, pattern, text) VALUES (?, ?, ?, ?, ?, ?, ?)`,
			snapID, w.DecisionKey, w.ID, w.Ordinal, w.Kind, w.Pattern, w.Text); err != nil {
			return err
		}
		h.add("%s %s %d %s %q %q", w.DecisionKey, w.ID, w.Ordinal, w.Kind, w.Pattern, w.Text)
		return nil
	})
}
