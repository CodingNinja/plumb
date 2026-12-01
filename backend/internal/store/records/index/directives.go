package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"iter"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// The feed entity kinds of the directive store (S4).
const (
	EntityDirectives        = "directives"
	EntityInstructionStacks = "instruction_stacks"
)

// Directives is the SQLite implementation of store.DirectiveStore for one repository's index (tables directives and
// instruction_stacks, §9.2).
type Directives struct {
	db   *infra.DB
	repo string
}

var _ store.DirectiveStore = (*Directives)(nil)

// NewDirectives returns the directive store of repository repoID on db, which must be an opened index database with
// a writer lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewDirectives(db *infra.DB, repoID string) (*Directives, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Directives{db: db, repo: repoID}, nil
}

// directiveRecorder is the store.DirectiveTx handed to the caller's function: it checks what it can at call time and
// records the replaces, which Update applies one unit each.
type directiveRecorder struct {
	steps []func(*unit) error
	err   error
}

var _ store.DirectiveTx = (*directiveRecorder)(nil)

func (r *directiveRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.DirectiveWriter.
func (d *Directives) Update(ctx context.Context, fn func(store.DirectiveTx) error) error {
	rec := &directiveRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	return runSteps(ctx, d.db, d.repo, rec.steps)
}

// runSteps applies each step in its own unit, in order.
func runSteps(ctx context.Context, db *infra.DB, repo string, steps []func(*unit) error) error {
	for _, step := range steps {
		err := db.Update(ctx, func(tx *infra.Tx) error {
			return step(&unit{tx: tx, repo: repo, snapshots: map[store.SnapshotKey]snapshotRow{}})
		})
		if err != nil {
			return err
		}
	}
	return nil
}

func validModality(m string) bool {
	switch m {
	case store.ModalityMust, store.ModalityMustNot, store.ModalityShould, store.ModalityPrefer, store.ModalityAvoid, store.ModalityInfo:
		return true
	}
	return false
}

// checkDirective reports why d cannot be stored.
func checkDirective(d *store.DirectiveRecord) error {
	label := fmt.Sprintf("directive %q line %d", d.Key, d.Line)
	switch {
	case d.Key == "" || d.Text == "":
		return errors.New("index: a directive needs a key and a text")
	case d.Line < 1:
		return fmt.Errorf("index: %s has a line below 1", label)
	case !validModality(d.Modality):
		return fmt.Errorf("index: %s has unknown modality %q", label, d.Modality)
	case d.RuleID == "":
		return fmt.Errorf("index: %s has no rule id", label)
	case d.Origin != "" && d.Origin != "human" && d.Origin != "agent" && d.Origin != "unknown":
		return fmt.Errorf("index: %s has unknown origin %q", label, d.Origin)
	case slices.Contains(d.Agents, ""):
		return fmt.Errorf("index: %s lists an empty agent", label)
	}
	return nil
}

func jsonList(v []string) (string, error) {
	if v == nil {
		v = []string{}
	}
	b, err := json.Marshal(v)
	return string(b), err
}

// ReplaceDocDirectives implements store.DirectiveTx.
func (r *directiveRecorder) ReplaceDocDirectives(oid core.ContentOID, doc core.DocUID, directives iter.Seq[store.DirectiveRecord]) error {
	if oid.String() == "" || doc.IsZero() {
		return r.fail(errors.New("index: a directive replace needs a content oid and a doc uid"))
	}
	r.steps = append(r.steps, func(u *unit) error { return replaceDocDirectives(u, oid, doc, directives) })
	return nil
}

func replaceDocDirectives(u *unit, oid core.ContentOID, doc core.DocUID, directives iter.Seq[store.DirectiveRecord]) error {
	var contentID int64
	if err := u.tx.QueryRow(`SELECT id FROM contents WHERE content_oid = ?`, oid.String()).Scan(&contentID); err != nil {
		return notFoundOr(err, "content "+oid.String())
	}
	if err := u.exec(`DELETE FROM directives WHERE content_id = ? AND doc_id = ?`, contentID, doc.String()); err != nil {
		return err
	}
	type natural struct {
		key  string
		line int
	}
	seen := map[natural]bool{}
	h := sha256.New()
	n := 0
	var recs []store.DirectiveRecord
	for d := range directives {
		if n++; n > store.MaxDocDirectives {
			return fmt.Errorf("index: more than %d directives for one document", store.MaxDocDirectives)
		}
		if err := checkDirective(&d); err != nil {
			return err
		}
		k := natural{d.Key, d.Line}
		if seen[k] {
			return fmt.Errorf("index: two directives %q on line %d of %s", d.Key, d.Line, doc)
		}
		seen[k] = true
		recs = append(recs, d)
	}
	slices.SortFunc(recs, func(a, b store.DirectiveRecord) int {
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return compareStr(a.Key, b.Key)
	})
	for i := range recs {
		d := &recs[i]
		if err := insertDirective(u, contentID, doc, d); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(h, "%q %q %d %q %q %q %q %q %v %q %q %d %q\n", d.Key, d.Text, d.Line, d.Modality, d.Subject,
			d.SubjectTokens, d.ScopeGlob, d.Agents, d.IsAbsolute, d.Origin, d.OriginCommit.String(), d.OriginTime.UnixMilli(), d.RuleID)
	}
	op := store.OpUpsert
	if len(recs) == 0 {
		op = store.OpDelete
	}
	return u.emit(EntityDirectives, oid.String()+"/"+doc.String(), ViewPrimary, op, hex.EncodeToString(h.Sum(nil)))
}

func insertDirective(u *unit, contentID int64, doc core.DocUID, d *store.DirectiveRecord) error {
	tokens, err := jsonList(d.SubjectTokens)
	if err != nil {
		return err
	}
	agents := d.Agents
	if len(agents) == 0 {
		agents = []string{store.AnyAgent}
	}
	agentsJSON, err := jsonList(agents)
	if err != nil {
		return err
	}
	return u.exec(`INSERT INTO directives(content_id, doc_id, directive_key, text, line, modality, subject,
			subject_tokens, scope_glob, agents, is_absolute, origin, origin_commit_oid, origin_time, rule_id)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		contentID, doc.String(), d.Key, d.Text, d.Line, d.Modality, nullStr(d.Subject), tokens, nullStr(d.ScopeGlob),
		agentsJSON, boolInt(d.IsAbsolute), nullStr(d.Origin), nullOID(d.OriginCommit), unixMilliOrNil(d.OriginTime), d.RuleID)
}

// stackJSON is the stored form of a stack's entries.
type stackJSON struct {
	DocID         string   `json:"doc_id"`
	Path          string   `json:"path"`
	TokensEst     int      `json:"tokens_est"`
	Imports       []string `json:"imports"`
	BrokenImports []string `json:"broken_imports"`
}

// ReplaceStacks implements store.DirectiveTx.
func (r *directiveRecorder) ReplaceStacks(key store.SnapshotKey, stacks iter.Seq[store.StackRecord]) error {
	if !key.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", key.Kind))
	}
	r.steps = append(r.steps, func(u *unit) error { return replaceStacks(u, key, stacks) })
	return nil
}

func replaceStacks(u *unit, key store.SnapshotKey, stacks iter.Seq[store.StackRecord]) error {
	snap, err := u.snapshot(key)
	if err != nil {
		return err
	}
	if err := u.exec(`DELETE FROM instruction_stacks WHERE snapshot_id = ?`, snap.id); err != nil {
		return err
	}
	type natural struct{ agent, dir string }
	seen := map[natural]bool{}
	var recs []store.StackRecord
	for s := range stacks {
		switch {
		case len(recs) >= store.MaxSnapshotStacks:
			return fmt.Errorf("index: more than %d stacks", store.MaxSnapshotStacks)
		case s.Agent == "":
			return errors.New("index: a stack needs an agent")
		case s.TokensEst < 0:
			return fmt.Errorf("index: stack %s %q has negative tokens", s.Agent, s.Directory)
		case seen[natural{s.Agent, s.Directory}]:
			return fmt.Errorf("index: two stacks for %s in %q", s.Agent, s.Directory)
		}
		seen[natural{s.Agent, s.Directory}] = true
		for i := range s.Entries {
			if e := &s.Entries[i]; e.Doc.IsZero() || e.Path == "" || e.TokensEst < 0 {
				return fmt.Errorf("index: stack %s %q has an invalid entry", s.Agent, s.Directory)
			}
		}
		recs = append(recs, s)
	}
	slices.SortFunc(recs, func(a, b store.StackRecord) int {
		if c := compareStr(a.Agent, b.Agent); c != 0 {
			return c
		}
		return compareStr(a.Directory, b.Directory)
	})
	h := sha256.New()
	for i := range recs {
		s := &recs[i]
		entries := make([]stackJSON, len(s.Entries))
		for j := range s.Entries {
			e := &s.Entries[j]
			entries[j] = stackJSON{DocID: e.Doc.String(), Path: e.Path, TokensEst: e.TokensEst,
				Imports: nonNil(e.Imports), BrokenImports: nonNil(e.BrokenImports)}
		}
		b, err := json.Marshal(entries)
		if err != nil {
			return err
		}
		if err := u.exec(`INSERT INTO instruction_stacks(snapshot_id, agent, directory, stack, tokens_est)
			VALUES (?, ?, ?, ?, ?)`, snap.id, s.Agent, s.Directory, string(b), s.TokensEst); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(h, "%q %q %d %s\n", s.Agent, s.Directory, s.TokensEst, b)
	}
	op := store.OpUpsert
	if len(recs) == 0 {
		op = store.OpDelete
	}
	return u.emit(EntityInstructionStacks, entityID(key), feedView(key, snap.primary), op, hex.EncodeToString(h.Sum(nil)))
}

func nonNil(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func notFoundOr(err error, what string) error {
	if errors.Is(err, sql.ErrNoRows) {
		return notFound(what)
	}
	return err
}
