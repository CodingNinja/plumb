// Package ledgerseed loads a fixture ledger seed (fixtures/entropy-small/ledger-seed/<scenario>.json) into a
// ledger, so tests can start from the 20 judgments a rewrite scenario expects re-attachment to recover.
//
// It is test support inside internal/store: it writes SQL on purpose (the rows are the fixture's, not a store
// API's) and production code never imports it. Every mapping it applies is listed in
// decisions/m3b-22-seed-mapping.md.
package ledgerseed

import (
	"context"
	"database/sql"
	"encoding/binary"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"slices"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Feed entity kinds of the judgment tables (the singular of the table name, like store.EntityDocAnchor).
const (
	EntityFindingState  = "finding_state"
	EntityVerification  = "verification"
	EntityDocOverride   = "doc_override"
	EntityRefutation    = "refutation"
	anchorMinHashValues = store.AnchorMinHashValues
)

// ErrSeed means the seed file is unreadable or a row does not fit the ledger.
var ErrSeed = errors.New("ledgerseed: bad seed")

// Target is the registered repository and org the seed's rows are loaded under.
type Target struct {
	// RepoID replaces the seed's repository id (a version-8 UUID, which core/ids refuses).
	RepoID repo.RepoID
	// Org is the org of every row; it must be the registered repository's org.
	Org actor.OrgID
}

// Summary says what a seed holds.
type Summary struct {
	// Judgments counts finding states, verifications, document overrides and refutations.
	Judgments int
	// DocIDs are the distinct document ids the seed's rows refer to, sorted.
	DocIDs []string
}

type seedFile struct {
	Anchors []struct {
		DocID  string   `json:"doc_id"`
		Path   string   `json:"path"`
		OID    string   `json:"content_oid"`
		Norm   string   `json:"normalized_sha256"`
		MinHsh []uint32 `json:"minhash_sig"`
		At     int64    `json:"captured_at"`
	} `json:"doc_anchors"`
	Findings []struct {
		Fingerprint string  `json:"fingerprint"`
		ActorKind   string  `json:"actor_kind"`
		ActorID     string  `json:"actor_id"`
		State       string  `json:"state"`
		Reason      *string `json:"reason"`
		Evidence    string  `json:"evidence_hash"`
		Reopen      int     `json:"reopen_on_change"`
		Attested    int     `json:"attested"`
		DocID       string  `json:"doc_id"`
		At          int64   `json:"at"`
	} `json:"finding_states"`
	Verifications []struct {
		ID        string  `json:"id"`
		DocID     string  `json:"doc_id"`
		ClaimKey  *string `json:"claim_key"`
		Commit    string  `json:"verified_commit_oid"`
		Content   string  `json:"doc_content_oid"`
		Dirty     int     `json:"worktree_dirty"`
		Method    string  `json:"method"`
		Basis     string  `json:"basis"`
		ActorKind string  `json:"actor_kind"`
		ActorID   string  `json:"actor_id"`
		Note      *string `json:"note"`
		At        int64   `json:"at"`
	} `json:"verifications"`
	Dependencies []struct {
		VerificationID string  `json:"verification_id"`
		Ordinal        int     `json:"ordinal"`
		Kind           string  `json:"dep_kind"`
		Path           *string `json:"path"`
		Literal        *string `json:"literal"`
		ContentOID     *string `json:"content_oid"`
		Tier           string  `json:"tier"`
	} `json:"verification_dependencies"`
	Overrides []struct {
		DocID     string  `json:"doc_id"`
		Intent    *string `json:"intent"`
		Lifecycle *string `json:"lifecycle"`
		Pin       *string `json:"authority_pin"`
		Note      *string `json:"note"`
		ActorKind string  `json:"actor_kind"`
		ActorID   string  `json:"actor_id"`
		At        int64   `json:"at"`
	} `json:"doc_overrides"`
	Refutations []struct {
		ID         string  `json:"id"`
		Subject    string  `json:"subject_text"`
		Predicate  string  `json:"predicate_text"`
		Object     string  `json:"object_text"`
		PatternKey string  `json:"pattern_key"`
		SubjectKey string  `json:"subject_key"`
		Reason     string  `json:"reason"`
		Correct    *string `json:"correct_statement"`
		SourceDoc  *string `json:"source_doc_id"`
		Origin     string  `json:"origin"`
		ActorKind  string  `json:"actor_kind"`
		ActorID    string  `json:"actor_id"`
		At         int64   `json:"at"`
	} `json:"refutations"`
}

// secondsToMS turns the seed's Unix seconds into the ledger's Unix milliseconds (§9.1: ledger times are ms).
func secondsToMS(s int64) int64 { return s * 1000 }

func minHashBlob(v []uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

// Load inserts the seed at seedPath into ledger in one lane unit, with the change-feed rows real writes would
// leave, mapping the seed's repository to target. Loading a seed again changes nothing. A row the ledger's CHECKs
// refuse fails the load and leaves nothing behind.
func Load(ctx context.Context, ledger *infra.DB, seedPath string, target Target) (Summary, error) {
	raw, err := os.ReadFile(seedPath) //nolint:gosec // G304: test support reads the fixture path its caller names
	if err != nil {
		return Summary{}, err
	}
	var s seedFile
	if err := json.Unmarshal(raw, &s); err != nil {
		return Summary{}, fmt.Errorf("%w: %s: %w", ErrSeed, seedPath, err)
	}
	sum := summarize(&s)
	err = ledger.Update(ctx, func(tx *infra.Tx) error {
		var org string
		switch err := tx.QueryRow(`SELECT org_id FROM repositories WHERE id = ?`, target.RepoID.String()).Scan(&org); {
		case errors.Is(err, sql.ErrNoRows):
			return fmt.Errorf("%w: repository %s is not registered", store.ErrNotFound, target.RepoID)
		case err != nil:
			return err
		case org != string(target.Org):
			return fmt.Errorf("%w: repository %s belongs to org %q, not %q", ErrSeed, target.RepoID, org, target.Org)
		}
		w := writer{tx: tx, repo: target.RepoID.String(), org: string(target.Org)}
		return w.all(&s)
	})
	if err != nil {
		return Summary{}, err
	}
	return sum, nil
}

func summarize(s *seedFile) Summary {
	docs := map[string]bool{}
	for i := range s.Anchors {
		docs[s.Anchors[i].DocID] = true
	}
	for i := range s.Findings {
		docs[s.Findings[i].DocID] = true
	}
	for i := range s.Verifications {
		docs[s.Verifications[i].DocID] = true
	}
	for i := range s.Overrides {
		docs[s.Overrides[i].DocID] = true
	}
	for i := range s.Refutations {
		if d := s.Refutations[i].SourceDoc; d != nil {
			docs[*d] = true
		}
	}
	out := Summary{Judgments: len(s.Findings) + len(s.Verifications) + len(s.Overrides) + len(s.Refutations)}
	for d := range docs {
		out.DocIDs = append(out.DocIDs, d)
	}
	slices.Sort(out.DocIDs)
	return out
}

type writer struct {
	tx        *infra.Tx
	repo, org string
}

// insert runs an INSERT ... ON CONFLICT DO NOTHING and emits the feed row only when a row was added.
func (w writer) insert(query, kind, id, actorID string, atSeconds int64, args ...any) error {
	res, err := w.tx.Exec(query, args...)
	if err != nil {
		return fmt.Errorf("%w: %s %s: %w", ErrSeed, kind, id, err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return err
	}
	return w.tx.Emit(store.Change{
		OrgID: w.org, RepoID: w.repo, EntityKind: kind, EntityID: id, Op: store.OpUpsert, ActorID: actorID,
		At: time.UnixMilli(secondsToMS(atSeconds)).UTC(),
	})
}

func (w writer) all(s *seedFile) error {
	// The anchors are the rows CaptureAnchor writes (same columns, same BLOB layout, same feed row). A lane unit
	// cannot nest, so they are written here in the same unit instead of through that method.
	for i := range s.Anchors {
		a := &s.Anchors[i]
		if len(a.MinHsh) != anchorMinHashValues {
			return fmt.Errorf("%w: anchor of %s has %d minhash values, want %d", ErrSeed, a.DocID, len(a.MinHsh), anchorMinHashValues)
		}
		if err := w.insert(`INSERT INTO doc_anchors(repo_id, doc_id, path, content_oid, normalized_sha256, minhash_sig,
			captured_at) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, store.EntityDocAnchor, a.DocID, "", a.At,
			w.repo, a.DocID, a.Path, a.OID, a.Norm, minHashBlob(a.MinHsh), secondsToMS(a.At)); err != nil {
			return err
		}
	}
	for i := range s.Findings {
		f := &s.Findings[i]
		if err := w.insert(`INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id, state, reason,
			evidence_hash, reopen_on_change, attested, at, org_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT DO NOTHING`, EntityFindingState, f.Fingerprint+"/"+f.ActorKind, f.ActorID, f.At,
			w.repo, f.Fingerprint, f.ActorKind, f.ActorID, f.State, f.Reason, f.Evidence, f.Reopen, f.Attested,
			secondsToMS(f.At), w.org); err != nil {
			return err
		}
	}
	for i := range s.Verifications {
		v := &s.Verifications[i]
		if err := w.insert(`INSERT INTO verifications(id, repo_id, doc_id, claim_key, verified_commit_oid,
			doc_content_oid, worktree_dirty, method, basis, actor_kind, actor_id, note, at, org_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, EntityVerification, v.ID, v.ActorID, v.At,
			v.ID, w.repo, v.DocID, v.ClaimKey, v.Commit, v.Content, v.Dirty, v.Method, v.Basis, v.ActorKind, v.ActorID,
			v.Note, secondsToMS(v.At), w.org); err != nil {
			return err
		}
	}
	for i := range s.Dependencies {
		d := &s.Dependencies[i]
		if _, err := w.tx.Exec(`INSERT INTO verification_dependencies(verification_id, ordinal, dep_kind, path, literal,
			content_oid, tier) VALUES (?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			d.VerificationID, d.Ordinal, d.Kind, d.Path, d.Literal, d.ContentOID, d.Tier); err != nil {
			return fmt.Errorf("%w: dependency %d of %s: %w", ErrSeed, d.Ordinal, d.VerificationID, err)
		}
	}
	for i := range s.Overrides {
		o := &s.Overrides[i]
		if err := w.insert(`INSERT INTO doc_overrides(repo_id, doc_id, intent, lifecycle, authority_pin, note, actor_kind,
			actor_id, at, org_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, EntityDocOverride, o.DocID,
			o.ActorID, o.At, w.repo, o.DocID, o.Intent, o.Lifecycle, o.Pin, o.Note, o.ActorKind, o.ActorID,
			secondsToMS(o.At), w.org); err != nil {
			return err
		}
	}
	for i := range s.Refutations {
		r := &s.Refutations[i]
		if err := w.insert(`INSERT INTO refutations(id, repo_id, subject_text, predicate_text, object_text, pattern_key,
			subject_key, reason, correct_statement, source_doc_id, origin, actor_kind, actor_id, at, org_id)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, EntityRefutation, r.ID, r.ActorID, r.At,
			r.ID, w.repo, r.Subject, r.Predicate, r.Object, r.PatternKey, r.SubjectKey, r.Reason, r.Correct, r.SourceDoc,
			r.Origin, r.ActorKind, r.ActorID, secondsToMS(r.At), w.org); err != nil {
			return err
		}
	}
	return nil
}
