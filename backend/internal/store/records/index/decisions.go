package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"iter"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The feed entity kinds of the decision store (S4). Knowledge is repository-wide (visibility is per snapshot), so the
// rows are in the primary view; the entity id is "content:<oid>" or "repo:<source>".
const (
	EntityDecisions = "decisions"
	EntityIdeas     = "ideas"
	EntityEffective = "decision_effective"
)

// Decisions is the SQLite implementation of store.DecisionStore for one repository's index (tables decisions,
// decision_options, ideas, knowledge_visibility and decision_effective, §9.2).
type Decisions struct {
	db   *infra.DB
	repo string
}

var _ store.DecisionStore = (*Decisions)(nil)

// NewDecisions returns the decision store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side. repoID is the repository the rows and feed rows carry.
func NewDecisions(db *infra.DB, repoID string) (*Decisions, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Decisions{db: db, repo: repoID}, nil
}

// decisionRecorder is the store.DecisionTx handed to the caller's function: it checks what it can at call time and
// records the replaces, which Update applies one unit each (a replace is never split, so it is atomic for readers).
type decisionRecorder struct {
	steps []func(*unit) error
	err   error
}

var _ store.DecisionTx = (*decisionRecorder)(nil)

func (r *decisionRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.DecisionWriter.
func (d *Decisions) Update(ctx context.Context, fn func(store.DecisionTx) error) error {
	rec := &decisionRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	for _, step := range rec.steps {
		err := d.db.Update(ctx, func(tx *infra.Tx) error {
			return step(&unit{tx: tx, repo: d.repo, snapshots: map[store.SnapshotKey]snapshotRow{}})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

// ---- validation -------------------------------------------------------------------------------------------------

func checkBasis(what string, b engine.Basis) error {
	if !b.Valid() || b == engine.Judged {
		return fmt.Errorf("index: %s has basis %q: L1 knowledge is observed, inferred, hypothesis or attested", what, b)
	}
	return nil
}

// checkDecision reports why d cannot be stored. content is the content the replace is for, zero for a repo replace.
func checkDecision(d *store.DecisionRecord, content core.ContentOID) error {
	label := "decision " + d.Key
	switch {
	case d.Key == "":
		return errors.New("index: a decision needs a key")
	case d.Title == "":
		return fmt.Errorf("index: %s needs a title", label)
	case !d.Status.Valid():
		return fmt.Errorf("index: %s has unknown status %q", label, d.Status)
	case !d.SourceKind.Valid():
		return fmt.Errorf("index: %s has unknown source kind %q", label, d.SourceKind)
	case d.SourceLine < 0:
		return fmt.Errorf("index: %s has a negative source line", label)
	case len(d.Options) > store.MaxDecisionOptions:
		return fmt.Errorf("index: %s has %d options, at most %d", label, len(d.Options), store.MaxDecisionOptions)
	}
	if err := checkBasis(label, d.Basis); err != nil {
		return err
	}
	if content.IsZero() {
		if !d.SourceContent.IsZero() {
			return fmt.Errorf("index: %s has a source content in a repository replace", label)
		}
		if !d.SourceKind.WithoutContent() {
			return fmt.Errorf("index: %s of kind %s needs a source content", label, d.SourceKind)
		}
	} else {
		if !d.SourceContent.IsZero() && d.SourceContent != content {
			return fmt.Errorf("index: %s has source content %s, want %s", label, d.SourceContent, content)
		}
		if d.SourceKind.WithoutContent() {
			return fmt.Errorf("index: %s of kind %s has no source content", label, d.SourceKind)
		}
	}
	for i := range d.Options {
		o := &d.Options[i]
		if o.Title == "" || !o.Outcome.Valid() {
			return fmt.Errorf("index: %s option %d needs a title and a valid outcome", label, i)
		}
	}
	return nil
}

func checkIdea(i *store.IdeaRecord, content core.ContentOID) error {
	label := "idea " + i.Key
	switch {
	case i.Key == "":
		return errors.New("index: an idea needs a key")
	case i.Title == "":
		return fmt.Errorf("index: %s needs a title", label)
	case !i.Status.Valid():
		return fmt.Errorf("index: %s has unknown status %q", label, i.Status)
	case i.Extractor == "":
		return fmt.Errorf("index: %s needs an extractor", label)
	case i.SourceLine < 0:
		return fmt.Errorf("index: %s has a negative source line", label)
	}
	if err := checkBasis(label, i.Basis); err != nil {
		return err
	}
	if content.IsZero() {
		if !i.SourceContent.IsZero() {
			return fmt.Errorf("index: %s has a source content in a repository replace", label)
		}
	} else if !i.SourceContent.IsZero() && i.SourceContent != content {
		return fmt.Errorf("index: %s has source content %s, want %s", label, i.SourceContent, content)
	}
	return nil
}

func checkVisibility(visible []store.Visibility) error {
	for _, v := range visible {
		if !v.Snapshot.Kind.Valid() {
			return fmt.Errorf("index: unknown snapshot kind %q", v.Snapshot.Kind)
		}
	}
	return nil
}

// ---- recording --------------------------------------------------------------------------------------------------

// ReplaceDecisionsForContent implements store.DecisionTx.
func (r *decisionRecorder) ReplaceDecisionsForContent(oid core.ContentOID, decisions iter.Seq[store.DecisionRecord]) error {
	if oid.IsZero() {
		return r.fail(errors.New("index: a content replace needs a content oid"))
	}
	r.steps = append(r.steps, func(u *unit) error {
		id, err := contentRowID(u, oid)
		if err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM decisions WHERE repo_id = ? AND source_content_id = ?`, u.repo, id); err != nil {
			return err
		}
		h := sha256.New()
		n, _, err := insertDecisions(u, h, oid, id, decisions)
		if err != nil {
			return err
		}
		return emitKnowledge(u, EntityDecisions, "content:"+oid.String(), n, h)
	})
	return nil
}

// ReplaceRepoDecisions implements store.DecisionTx.
func (r *decisionRecorder) ReplaceRepoDecisions(kinds []store.DecisionSourceKind, decisions iter.Seq[store.DecisionRecord], visible []store.Visibility) error {
	if len(kinds) == 0 {
		return r.fail(errors.New("index: a repository replace needs source kinds"))
	}
	for _, k := range kinds {
		if !k.Valid() || !k.WithoutContent() {
			return r.fail(fmt.Errorf("index: source kind %q has a source content: replace it per content", k))
		}
	}
	if err := checkVisibility(visible); err != nil {
		return r.fail(err)
	}
	r.steps = append(r.steps, func(u *unit) error {
		in, args := inList(kinds)
		where := `source_content_id IS NULL AND repo_id = ? AND source_kind IN ` + in
		args = append([]any{u.repo}, args...)
		if err := u.exec(`DELETE FROM knowledge_visibility WHERE entity_kind = 'decision' AND entity_id IN
			(SELECT id FROM decisions WHERE `+where+`)`, args...); err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM decisions WHERE `+where, args...); err != nil {
			return err
		}
		h := sha256.New()
		var outside error
		inKinds := func(yield func(store.DecisionRecord) bool) {
			for d := range decisions {
				if !slices.Contains(kinds, d.SourceKind) {
					outside = fmt.Errorf("index: decision %s has kind %s, outside the replaced kinds", d.Key, d.SourceKind)
					return
				}
				if !yield(d) {
					return
				}
			}
		}
		n, ids, err := insertDecisions(u, h, core.ContentOID{}, 0, inKinds)
		if err == nil {
			err = outside
		}
		if err != nil {
			return err
		}
		if err := writeVisibility(u, "decision", ids, visible, h); err != nil {
			return err
		}
		return emitKnowledge(u, EntityDecisions, "repo:"+joinKinds(kinds), n, h)
	})
	return nil
}

// ReplaceIdeasForContent implements store.DecisionTx.
func (r *decisionRecorder) ReplaceIdeasForContent(oid core.ContentOID, ideas iter.Seq[store.IdeaRecord]) error {
	if oid.IsZero() {
		return r.fail(errors.New("index: a content replace needs a content oid"))
	}
	r.steps = append(r.steps, func(u *unit) error {
		id, err := contentRowID(u, oid)
		if err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM ideas WHERE repo_id = ? AND source_content_id = ?`, u.repo, id); err != nil {
			return err
		}
		h := sha256.New()
		n, _, err := insertIdeas(u, h, oid, id, ideas)
		if err != nil {
			return err
		}
		return emitKnowledge(u, EntityIdeas, "content:"+oid.String(), n, h)
	})
	return nil
}

// ReplaceRepoIdeas implements store.DecisionTx.
func (r *decisionRecorder) ReplaceRepoIdeas(extractors []string, ideas iter.Seq[store.IdeaRecord], visible []store.Visibility) error {
	if len(extractors) == 0 || slices.Contains(extractors, "") {
		return r.fail(errors.New("index: a repository replace needs extractors"))
	}
	if err := checkVisibility(visible); err != nil {
		return r.fail(err)
	}
	r.steps = append(r.steps, func(u *unit) error {
		in, args := inList(extractors)
		where := `source_content_id IS NULL AND repo_id = ? AND extractor IN ` + in
		args = append([]any{u.repo}, args...)
		if err := u.exec(`DELETE FROM knowledge_visibility WHERE entity_kind = 'idea' AND entity_id IN
			(SELECT id FROM ideas WHERE `+where+`)`, args...); err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM ideas WHERE `+where, args...); err != nil {
			return err
		}
		h := sha256.New()
		var outside error
		inExtractors := func(yield func(store.IdeaRecord) bool) {
			for i := range ideas {
				if !slices.Contains(extractors, i.Extractor) {
					outside = fmt.Errorf("index: idea %s has extractor %s, outside the replaced extractors", i.Key, i.Extractor)
					return
				}
				if !yield(i) {
					return
				}
			}
		}
		n, ids, err := insertIdeas(u, h, core.ContentOID{}, 0, inExtractors)
		if err == nil {
			err = outside
		}
		if err != nil {
			return err
		}
		if err := writeVisibility(u, "idea", ids, visible, h); err != nil {
			return err
		}
		return emitKnowledge(u, EntityIdeas, "repo:"+strings.Join(sortedCopy(extractors), ","), n, h)
	})
	return nil
}

// ReplaceEffective implements store.DecisionTx.
func (r *decisionRecorder) ReplaceEffective(rows iter.Seq[store.EffectiveDecision]) error {
	r.steps = append(r.steps, func(u *unit) error {
		if err := u.exec(`DELETE FROM decision_effective WHERE repo_id = ?`, u.repo); err != nil {
			return err
		}
		h := sha256.New()
		seen := map[string]bool{}
		n := 0
		for e := range rows {
			switch {
			case e.Key == "":
				return errors.New("index: an effective decision needs a key")
			case seen[e.Key]:
				return fmt.Errorf("index: two effective rows for decision %s", e.Key)
			case !e.EffectiveBasis.Valid():
				return fmt.Errorf("index: effective decision %s has unknown basis %q", e.Key, e.EffectiveBasis)
			case !e.Status.Valid():
				return fmt.Errorf("index: effective decision %s has unknown status %q", e.Key, e.Status)
			}
			seen[e.Key] = true
			n++
			if err := u.exec(`INSERT INTO decision_effective(repo_id, key, effective_basis, effective_status, accepted_at)
				VALUES (?, ?, ?, ?, ?)`, u.repo, e.Key, string(e.EffectiveBasis), string(e.Status), unixMilliOrNil(e.AcceptedAt)); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h, "%q %q %q %v\n", e.Key, e.EffectiveBasis, e.Status, unixMilliOrNil(e.AcceptedAt))
		}
		return emitKnowledge(u, EntityEffective, "repo", n, h)
	})
	return nil
}

// SetDecisionSystems implements store.DecisionTx.
func (r *decisionRecorder) SetDecisionSystems(systems []store.DecisionSystem) error {
	return r.setSystems("decisions", EntityDecisions, systems)
}

// SetIdeaSystems implements store.DecisionTx.
func (r *decisionRecorder) SetIdeaSystems(systems []store.DecisionSystem) error {
	return r.setSystems("ideas", EntityIdeas, systems)
}

// setSystems sets subsystem_key of every row of each key in table ("decisions" or "ideas").
func (r *decisionRecorder) setSystems(table, entity string, systems []store.DecisionSystem) error {
	if len(systems) == 0 {
		return nil
	}
	systems = slices.Clone(systems)
	r.steps = append(r.steps, func(u *unit) error {
		h := sha256.New()
		for _, d := range systems {
			if d.Key == "" {
				return errors.New("index: a system assignment needs a key")
			}
			if err := u.exec(`UPDATE `+table+` SET subsystem_key = ? WHERE repo_id = ? AND key = ? AND subsystem_key IS NOT ?`,
				nullStr(d.System), u.repo, d.Key, nullStr(d.System)); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h, "%q %q\n", d.Key, d.System)
		}
		return emitKnowledge(u, entity, "repo:systems", len(systems), h)
	})
	return nil
}

// ---- unit steps -------------------------------------------------------------------------------------------------

func contentRowID(u *unit, oid core.ContentOID) (int64, error) {
	var id int64
	err := u.tx.QueryRow(`SELECT id FROM contents WHERE content_oid = ?`, oid.String()).Scan(&id)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return 0, notFound("content " + oid.String())
		}
		return 0, err
	}
	return id, nil
}

// emitKnowledge emits the one feed row of a replace: an upsert with the hash of what was written, or a delete when the
// replace left nothing.
func emitKnowledge(u *unit, kind, id string, n int, h hash.Hash) error {
	if n == 0 {
		return u.emit(kind, id, ViewPrimary, store.OpDelete, "")
	}
	return u.emit(kind, id, ViewPrimary, store.OpUpsert, hex.EncodeToString(h.Sum(nil)))
}

func inList[T ~string](vals []T) (string, []any) {
	args := make([]any, len(vals))
	for i, v := range vals {
		args[i] = string(v)
	}
	return "(" + strings.TrimSuffix(strings.Repeat("?,", len(vals)), ",") + ")", args
}

func sortedCopy(s []string) []string {
	c := slices.Clone(s)
	slices.Sort(c)
	return slices.Compact(c)
}

func joinKinds(kinds []store.DecisionSourceKind) string {
	s := make([]string, len(kinds))
	for i, k := range kinds {
		s[i] = string(k)
	}
	return strings.Join(sortedCopy(s), ",")
}

// insertDecisions writes the decisions of one replace and returns how many, and their row ids by key.
func insertDecisions(u *unit, h hash.Hash, oid core.ContentOID, contentID int64, decisions iter.Seq[store.DecisionRecord]) (int, map[string]int64, error) {
	ids := map[string]int64{}
	var content any
	if !oid.IsZero() {
		content = contentID
	}
	for d := range decisions {
		if err := checkDecision(&d, oid); err != nil {
			return 0, nil, err
		}
		if _, dup := ids[d.Key]; dup {
			return 0, nil, fmt.Errorf("index: two decisions with key %s in one replace", d.Key)
		}
		res, err := u.tx.Exec(`INSERT INTO decisions(repo_id, key, title, question, status, decided_time, decided_commit_oid,
				source_kind, source_content_id, source_doc_id, source_anchor, source_path, source_line, context, decision_text,
				consequences, rationale_quote, assumptions, superseded_by_key, subsystem_key, basis, ai_cache_key)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.repo, d.Key, d.Title, nullStr(d.Question), string(d.Status), unixMilliOrNil(d.DecidedAt), nullOID(d.DecidedCommit),
			string(d.SourceKind), content, nullStr(d.SourceDocID), nullStr(d.SourceAnchor), nullStr(d.SourcePath),
			nullLine(d.SourceLine), nullStr(d.Context), nullStr(d.Decision), nullStr(d.Consequences), nullStr(d.Rationale),
			nullStr(d.Assumptions), nullStr(d.SupersededBy), nullStr(d.Subsystem), string(d.Basis), nullStr(d.AICacheKey))
		if err != nil {
			return 0, nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return 0, nil, err
		}
		ids[d.Key] = id
		for i := range d.Options {
			o := &d.Options[i]
			if err := u.exec(`INSERT INTO decision_options(decision_id, ordinal, title, outcome, pros, cons, reason, subject_tokens)
				VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, id, i, o.Title, string(o.Outcome), nullStr(o.Pros), nullStr(o.Cons),
				nullStr(o.Reason), nullStr(o.SubjectTokens)); err != nil {
				return 0, nil, err
			}
		}
		_, _ = fmt.Fprintf(h, "D %q %q %q %q %q %v %q %q %q %q %q %d %q %q %q %q %q %q %q %q\n", d.Key, d.Title, d.Question, d.Status,
			d.SourceKind, unixMilliOrNil(d.DecidedAt), d.DecidedCommit, d.SourceDocID, d.SourceAnchor, d.SourcePath, d.Context,
			d.SourceLine, d.Decision, d.Consequences, d.Rationale, d.Assumptions, d.SupersededBy, d.Subsystem, d.Basis, d.AICacheKey)
		for i := range d.Options {
			o := &d.Options[i]
			_, _ = fmt.Fprintf(h, "O %q %q %q %q %q %q\n", o.Title, o.Outcome, o.Pros, o.Cons, o.Reason, o.SubjectTokens)
		}
	}
	return len(ids), ids, nil
}

func insertIdeas(u *unit, h hash.Hash, oid core.ContentOID, contentID int64, ideas iter.Seq[store.IdeaRecord]) (int, map[string]int64, error) {
	ids := map[string]int64{}
	var content any
	if !oid.IsZero() {
		content = contentID
	}
	for i := range ideas {
		if err := checkIdea(&i, oid); err != nil {
			return 0, nil, err
		}
		if _, dup := ids[i.Key]; dup {
			return 0, nil, fmt.Errorf("index: two ideas with key %s in one replace", i.Key)
		}
		res, err := u.tx.Exec(`INSERT INTO ideas(repo_id, key, title, summary, status, source_content_id, source_doc_id,
				source_anchor, source_line, source_commit_oid, reasoning, why_not, revisit_condition, related_decision_key,
				subsystem_key, related_paths, extractor, basis, ai_cache_key)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			u.repo, i.Key, i.Title, nullStr(i.Summary), string(i.Status), content, nullStr(i.SourceDocID), nullStr(i.SourceAnchor),
			nullLine(i.SourceLine), nullOID(i.SourceCommit), nullStr(i.Reasoning), nullStr(i.WhyNot), nullStr(i.RevisitWhen),
			nullStr(i.RelatedDecision), nullStr(i.Subsystem), nullStr(i.RelatedPaths), i.Extractor, string(i.Basis), nullStr(i.AICacheKey))
		if err != nil {
			return 0, nil, err
		}
		id, err := res.LastInsertId()
		if err != nil {
			return 0, nil, err
		}
		ids[i.Key] = id
		_, _ = fmt.Fprintf(h, "I %q %q %q %q %q %d %q %q %q %q %q %q %q %q %q %q\n", i.Key, i.Title, i.Summary, i.Status, i.SourceDocID,
			i.SourceLine, i.SourceAnchor, i.SourceCommit, i.Reasoning, i.WhyNot, i.RevisitWhen, i.RelatedDecision, i.Subsystem,
			i.RelatedPaths, i.Extractor, i.Basis)
	}
	return len(ids), ids, nil
}

// writeVisibility writes the explicit visibility rows of a repository replace: keys must be among the rows just
// written (ids), and the snapshots must exist.
func writeVisibility(u *unit, kind string, ids map[string]int64, visible []store.Visibility, h hash.Hash) error {
	for _, v := range visible {
		snap, err := u.snapshot(v.Snapshot)
		if err != nil {
			return err
		}
		for _, k := range sortedCopy(v.Keys) {
			id, ok := ids[k]
			if !ok {
				return fmt.Errorf("index: visibility names %s %q, which this replace did not write", kind, k)
			}
			if err := u.exec(`INSERT OR IGNORE INTO knowledge_visibility(snapshot_id, entity_kind, entity_id) VALUES (?, ?, ?)`,
				snap.id, kind, id); err != nil {
				return err
			}
			_, _ = fmt.Fprintf(h, "V %q %q %q\n", v.Snapshot.Kind, v.Snapshot.Name, k)
		}
	}
	return nil
}
