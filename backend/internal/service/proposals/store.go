package proposals

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityProposal is the change-feed entity kind of a ledger.proposals row.
const EntityProposal = "proposal"

// errNotFound reports an unknown proposal id.
var errNotFound = errors.New("proposals: no such proposal")

// payload is the proposals.payload JSON: everything the agent sent, normalised. The table's own columns hold the
// review state.
type payload struct {
	Title     string `json:"title"`
	Rationale string `json:"rationale,omitempty"`
	Body      string `json:"body,omitempty"`
	// Worktree is the absolute root the path is relative to (the worktree the agent's call resolved).
	Worktree       string   `json:"worktree,omitempty"`
	Patch          string   `json:"patch,omitempty"`
	NewContent     *string  `json:"new_content,omitempty"`
	RelatedPaths   []string `json:"related_paths,omitempty"`
	RelatedCommits []string `json:"related_commits,omitempty"`
	// Decision members (kind decision).
	DecisionKey    string `json:"decision_key,omitempty"`
	DecisionStatus string `json:"decision_status,omitempty"`
	Supersedes     string `json:"supersedes,omitempty"`
	// Options are what the agent weighed (options.go); ChosenOptionID and Decided are a person's answer once they
	// accept (Decided is the option's label, or their own words).
	Options        []storedOption `json:"options,omitempty"`
	ChosenOptionID string         `json:"chosen_option_id,omitempty"`
	Decided        string         `json:"decided,omitempty"`
	// Supersede members: the documents' ids and paths.
	OldDoc  string `json:"old_doc,omitempty"`
	NewDoc  string `json:"new_doc,omitempty"`
	OldPath string `json:"old_path,omitempty"`
	NewPath string `json:"new_path,omitempty"`
	// RefutedMatches are kept as returned to the agent.
	RefutedMatches []gen.KnowledgeRefutedMatch `json:"refuted_matches,omitempty"`
	// Unverified is what a session report says the agent did not verify, as sent (kind session_report; the body
	// keeps the same lines for reviewers). Reports stored before as-02 have only the body.
	Unverified []gen.KnowledgeUnverifiedItem `json:"unverified,omitempty"`
}

// row is one ledger.proposals row.
type row struct {
	ID, RepoID, OrgID     string
	SessionID, ClientName string
	Origin                string
	Kind                  gen.ProposalKind
	TargetDoc, TargetPath string
	BaseBlob              string
	Payload               *payload
	PriorMatches          []gen.KnowledgePriorMatch
	AuthorityWarnings     []string
	Status                gen.ProposalStatus
	DecidedAt             time.Time
	DecidedBy, Reason     string
	AppliedPreImage       string
	IdempotencyKey        string
	CreatedAt             time.Time
}

// ledgerDB is the ledger database the store reads and writes (the daemon's files.Files.Ledger()).
type ledgerDB struct{ db *infra.DB }

func ms(t time.Time) int64 { return t.UTC().UnixMilli() }

func fromMS(v sql.NullInt64) time.Time {
	if !v.Valid {
		return time.Time{}
	}
	return time.UnixMilli(v.Int64).UTC()
}

func nz(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func emit(tx *infra.Tx, r *row, actorID string) error {
	return tx.Emit(store.Change{
		OrgID: r.OrgID, RepoID: r.RepoID, EntityKind: EntityProposal, EntityID: r.ID,
		Op: store.OpUpsert, ActorID: actorID,
	})
}

// insert stores r and emits its feed row. When r carries an idempotency key that is already stored, nothing is
// written and the stored row is returned with dup true.
func (l ledgerDB) insert(ctx context.Context, r *row, actorID string) (stored *row, dup bool, err error) {
	raw, err := json.Marshal(r.Payload)
	if err != nil {
		return nil, false, err
	}
	sum := sha256.Sum256(raw)
	prior, err := json.Marshal(nonNil(r.PriorMatches))
	if err != nil {
		return nil, false, err
	}
	warn, err := json.Marshal(nonNil(r.AuthorityWarnings))
	if err != nil {
		return nil, false, err
	}
	err = l.db.Update(ctx, func(tx *infra.Tx) error {
		if r.IdempotencyKey != "" {
			var id string
			switch err := tx.QueryRow(`SELECT id FROM proposals WHERE idempotency_key = ?`, r.IdempotencyKey).Scan(&id); {
			case err == nil:
				dup = true
				got, err := scanOne(tx.QueryRow(selectRow+` WHERE id = ?`, id))
				stored = got
				return err
			case !errors.Is(err, sql.ErrNoRows):
				return err
			}
		}
		if _, err := tx.Exec(`INSERT INTO proposals (id, repo_id, session_id, client_name, origin, kind, target_doc_id,
			target_path, base_blob, payload, payload_sha256, prior_matches, authority_warnings, status, idempotency_key,
			created_at, org_id) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 'pending', ?, ?, ?)`,
			r.ID, r.RepoID, nz(r.SessionID), nz(r.ClientName), r.Origin, string(r.Kind), nz(r.TargetDoc),
			nz(r.TargetPath), nz(r.BaseBlob), string(raw), hex.EncodeToString(sum[:]), string(prior), string(warn),
			nz(r.IdempotencyKey), ms(r.CreatedAt), r.OrgID); err != nil {
			return err
		}
		r.Status = gen.ProposalStatusPending
		stored = r
		return emit(tx, r, actorID)
	})
	return stored, dup, err
}

const selectRow = `SELECT id, repo_id, COALESCE(session_id, ''), COALESCE(client_name, ''), origin, kind,
	COALESCE(target_doc_id, ''), COALESCE(target_path, ''), COALESCE(base_blob, ''), payload,
	COALESCE(prior_matches, ''), COALESCE(authority_warnings, ''), status, decided_at, COALESCE(decided_by, ''),
	COALESCE(decision_reason, ''), COALESCE(applied_pre_image_sha256, ''), COALESCE(idempotency_key, ''),
	created_at, org_id, undone_at FROM proposals`

type scanner interface{ Scan(dest ...any) error }

func scanOne(s scanner) (*row, error) {
	var r row
	var kind, status, raw, prior, warn string
	var decided, undone sql.NullInt64
	var created int64
	err := s.Scan(&r.ID, &r.RepoID, &r.SessionID, &r.ClientName, &r.Origin, &kind, &r.TargetDoc, &r.TargetPath,
		&r.BaseBlob, &raw, &prior, &warn, &status, &decided, &r.DecidedBy, &r.Reason, &r.AppliedPreImage,
		&r.IdempotencyKey, &created, &r.OrgID, &undone)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errNotFound
	}
	if err != nil {
		return nil, err
	}
	r.Kind, r.Status = gen.ProposalKind(kind), storedStatus(status, undone.Valid)
	r.DecidedAt, r.CreatedAt = fromMS(decided), time.UnixMilli(created).UTC()
	r.Payload = &payload{}
	if err := json.Unmarshal([]byte(raw), r.Payload); err != nil {
		return nil, fmt.Errorf("proposals: payload of %s: %w", r.ID, err)
	}
	if prior != "" {
		_ = json.Unmarshal([]byte(prior), &r.PriorMatches) // an unreadable column shows no matches
	}
	if warn != "" {
		_ = json.Unmarshal([]byte(warn), &r.AuthorityWarnings)
	}
	return &r, nil
}

// get reads one proposal of the repository.
func (l ledgerDB) get(ctx context.Context, repoID, id string) (*row, error) {
	return scanOne(l.db.Readers().QueryRowContext(ctx, selectRow+` WHERE id = ? AND repo_id = ?`, id, repoID))
}

// page reads up to limit proposals of the repository, newest first, strictly after the (created, id) cursor
// position when created is not zero.
func (l ledgerDB) page(ctx context.Context, repoID string, created int64, after string, limit int) ([]*row, error) {
	q, args := selectRow+` WHERE repo_id = ?`, []any{repoID}
	if created != 0 {
		q += ` AND (created_at < ? OR (created_at = ? AND id < ?))`
		args = append(args, created, created, after)
	}
	q += ` ORDER BY created_at DESC, id DESC LIMIT ?`
	args = append(args, limit)
	rows, err := l.db.Readers().QueryContext(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*row
	for rows.Next() {
		r, err := scanOne(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// counts are the numbers the rate limits read (APP_DESIGN 12.2: 50 per session, 200 per repository per day).
func (l ledgerDB) counts(ctx context.Context, repoID, session string, since time.Time) (perRepo, perSession int, err error) {
	err = l.db.Readers().QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(session_id = ?), 0) FROM proposals
		WHERE repo_id = ? AND origin = 'agent' AND created_at >= ?`, session, repoID, ms(since)).Scan(&perRepo, &perSession)
	if err == nil && session != "" {
		err = l.db.Readers().QueryRowContext(ctx, `SELECT COUNT(*) FROM proposals WHERE repo_id = ? AND session_id = ?`,
			repoID, session).Scan(&perSession)
	}
	return perRepo, perSession, err
}

// pendingTitles are the pending proposals of a kind whose normalised title equals title (register_decision's
// duplicates).
func (l ledgerDB) pendingTitles(ctx context.Context, repoID string, kind gen.ProposalKind, title string) ([]gen.ProposalRef, error) {
	rows, err := l.db.Readers().QueryContext(ctx, `SELECT id, payload FROM proposals WHERE repo_id = ? AND kind = ?
		AND status = 'pending' ORDER BY created_at DESC LIMIT 500`, repoID, string(kind))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []gen.ProposalRef{}
	want := normTitle(title)
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			return nil, err
		}
		var p payload
		if json.Unmarshal([]byte(raw), &p) == nil && normTitle(p.Title) == want {
			out = append(out, gen.ProposalRef{ProposalID: id, Title: p.Title, Status: gen.ProposalStatusPending})
		}
	}
	return out, rows.Err()
}

func normTitle(s string) string { return strings.ToLower(strings.Join(strings.Fields(s), " ")) }

// decide moves a proposal from one of the from statuses to status, recording who, when and why, and runs extra
// inside the same unit (an accepted registration). errConflict when its stored status is not one of from.
func (l ledgerDB) decide(ctx context.Context, r *row, status gen.ProposalStatus, from []gen.ProposalStatus, by, reason, preImage string, at time.Time, extra func(*infra.Tx) error) error {
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		var cur string
		var undone bool
		if err := tx.QueryRow(`SELECT status, undone_at IS NOT NULL FROM proposals WHERE id = ?`, r.ID).Scan(&cur, &undone); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return errNotFound
			}
			return err
		}
		cur = string(storedStatus(cur, undone))
		ok := false
		for _, f := range from {
			ok = ok || string(f) == cur
		}
		if !ok {
			return fmt.Errorf("%w: it is already %s", errConflict, strings.ReplaceAll(cur, "_", " "))
		}
		stored, undoneAt := string(status), any(nil)
		if status == gen.ProposalStatusUndone {
			stored, undoneAt = string(gen.ProposalStatusApplied), ms(at)
		}
		if _, err := tx.Exec(`UPDATE proposals SET status = ?, decided_at = ?, decided_by = ?, decision_reason = ?,
			applied_pre_image_sha256 = COALESCE(?, applied_pre_image_sha256), undone_at = ? WHERE id = ?`,
			stored, ms(at), by, nz(reason), nz(preImage), undoneAt, r.ID); err != nil {
			return err
		}
		if extra != nil {
			if err := extra(tx); err != nil {
				return err
			}
		}
		r.Status, r.DecidedAt, r.DecidedBy, r.Reason = status, at, by, reason
		if preImage != "" {
			r.AppliedPreImage = preImage
		}
		return emit(tx, r, by)
	})
}

var errConflict = errors.New("proposals: the proposal was already reviewed")

// storedStatus is the status of a stored row. The ledger's status CHECK predates undo, so an undone change is
// stored as 'applied' with undone_at set (migration 0003, decisions/fp-43a-undone-is-a-column.md); every read maps
// it here.
func storedStatus(status string, undone bool) gen.ProposalStatus {
	if undone && status == string(gen.ProposalStatusApplied) {
		return gen.ProposalStatusUndone
	}
	return gen.ProposalStatus(status)
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// SessionWork is what an agent session sent for review: its proposals, and what its session reports said.
type SessionWork struct {
	// Submissions are the session's proposals, oldest first, at most 50.
	Submissions []gen.AgentSubmission
	// Unverified are the items its session reports said were not verified, oldest first.
	Unverified []gen.KnowledgeUnverifiedItem
	// DocsTouched are the documents its session reports said were changed, as the agent wrote them.
	DocsTouched []string
}

// sessionWorkCap bounds the proposals one session's receipt lists (the receipt schema's maximum).
const sessionWorkCap = 50

// ForSession reads what the agent session sessionID of the repository sent for review (session receipts, as-02),
// from the ledger database db.
func ForSession(ctx context.Context, db *infra.DB, repoID, sessionID string) (*SessionWork, error) {
	rows, err := db.Readers().QueryContext(ctx, `SELECT id, kind, payload FROM proposals WHERE repo_id = ? AND session_id = ?
		ORDER BY created_at, id LIMIT ?`, repoID, sessionID, sessionWorkCap)
	if err != nil {
		return nil, fmt.Errorf("proposals: session %s: %w", sessionID, err)
	}
	defer rows.Close()
	w := &SessionWork{Submissions: []gen.AgentSubmission{}}
	for rows.Next() {
		var id, kind, raw string
		if err := rows.Scan(&id, &kind, &raw); err != nil {
			return nil, fmt.Errorf("proposals: session %s: %w", sessionID, err)
		}
		var p payload
		_ = json.Unmarshal([]byte(raw), &p) // an unreadable payload still lists the proposal, untitled
		w.Submissions = append(w.Submissions, gen.AgentSubmission{ProposalID: id, Kind: kind, Title: firstLine(p.Title, "Untitled proposal")})
		if gen.ProposalKind(kind) != gen.ProposalKindSessionReport {
			continue
		}
		w.DocsTouched = append(w.DocsTouched, p.RelatedPaths...)
		if len(p.Unverified) > 0 {
			w.Unverified = append(w.Unverified, p.Unverified...)
		} else {
			w.Unverified = append(w.Unverified, unverifiedFromBody(p.Body)...)
		}
	}
	return w, rows.Err()
}

// unverifiedFromBody reads the "Not checked: text (doc), reason" lines of a session report stored before the items
// were kept structurally. The parts cannot be told apart reliably, so the whole line is the text.
func unverifiedFromBody(body string) []gen.KnowledgeUnverifiedItem {
	var out []gen.KnowledgeUnverifiedItem
	for _, line := range strings.Split(body, "\n") {
		if t, ok := strings.CutPrefix(line, "Not checked: "); ok && strings.TrimSpace(t) != "" {
			out = append(out, gen.KnowledgeUnverifiedItem{Text: strings.TrimSpace(t)})
		}
	}
	return out
}
