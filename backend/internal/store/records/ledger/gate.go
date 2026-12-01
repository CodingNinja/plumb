package ledger

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strings"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// EntityGateResult is the change-feed entity kind of a ledger.gate_results row. Every write emits one upsert row, so a
// follower (the notifications of an agent session that left documents out of date) reacts at once.
const EntityGateResult = "gate_result"

// The gate_results statuses (APP_DESIGN §9.4, §10.11). Acknowledged is a pass that would have warned without the
// acknowledgement; blocked_once is the opt-in strict Stop hook's single block.
const (
	GatePass         = "pass"
	GateInfo         = "info"
	GateWarn         = "warn"
	GateAcknowledged = "acknowledged"
	GateBlockedOnce  = "blocked_once"
)

var gateStatuses = map[string]bool{GatePass: true, GateInfo: true, GateWarn: true, GateAcknowledged: true, GateBlockedOnce: true}

// gateListCap bounds the impacted documents one row keeps (S10); the counts stay exact.
const gateListCap = 50

// GateDoc is one entry of gate_results.impacted_docs: a document the change reaches through a direct or structural
// edge, the changed source files that implicate it, and whether the change updated it.
type GateDoc struct {
	DocID    string   `json:"doc_id"`
	Path     string   `json:"path"`
	ViaPaths []string `json:"via_paths"`
	Updated  bool     `json:"updated,omitempty"`
}

// GateRecord is one ledger.gate_results row.
type GateRecord struct {
	ID        int64
	RepoID    string
	SessionID string
	// RangeSpec says what was judged: "base..tip" for a commit range, "worktree" for uncommitted changes, or the
	// session's files ("session") with its range when one was read ("session base..tip").
	RangeSpec     string
	At            time.Time
	Status        string
	SourceChanged int
	DocsChanged   int
	Impacted      []GateDoc
	AckReason     string
}

// GateResults keeps the documentation gate's verdicts in ledger.sqlite's gate_results table: the session receipts,
// impact_of_changes with a session id and report_session read them back.
type GateResults struct {
	l *Ledger
}

// NewGateResults returns the gate results kept in l.
func NewGateResults(l *Ledger) (*GateResults, error) {
	if l == nil {
		return nil, errors.New("ledger: gate results need a ledger")
	}
	return &GateResults{l: l}, nil
}

// Write stores r and emits its change-feed row for who (a system write when who.Subject is empty). r.At must be set;
// it returns the new row id.
func (g *GateResults) Write(ctx context.Context, org actor.OrgID, who string, r *GateRecord) (int64, error) {
	switch {
	case r.RepoID == "":
		return 0, errors.New("ledger: a gate result needs a repository id")
	case !gateStatuses[r.Status]:
		return 0, fmt.Errorf("ledger: gate result status %q is not one of pass, info, warn, acknowledged, blocked_once", r.Status)
	case r.At.IsZero():
		return 0, errors.New("ledger: a gate result needs its time")
	case org == "":
		return 0, errors.New("ledger: a gate result needs the repository's organisation")
	}
	docs := r.Impacted
	if len(docs) > gateListCap {
		docs = docs[:gateListCap]
	}
	if docs == nil {
		docs = []GateDoc{}
	}
	for i := range docs {
		if docs[i].ViaPaths == nil {
			docs[i].ViaPaths = []string{}
		}
	}
	list, err := json.Marshal(docs)
	if err != nil {
		return 0, fmt.Errorf("ledger: gate result: %w", err)
	}
	var id int64
	err = g.l.db.Update(ctx, func(tx *infra.Tx) error {
		res, err := tx.Exec(`INSERT INTO gate_results (repo_id, session_id, range_spec, at, status, source_changed, docs_changed,
			impacted_docs, ack_reason) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			r.RepoID, nz(r.SessionID), nz(r.RangeSpec), ms(r.At), r.Status, r.SourceChanged, r.DocsChanged, string(list), nz(r.AckReason))
		if err != nil {
			return err
		}
		if id, err = res.LastInsertId(); err != nil {
			return err
		}
		return tx.Emit(store.Change{
			OrgID: string(org), RepoID: r.RepoID, EntityKind: EntityGateResult, EntityID: fmt.Sprint(id), Op: store.OpUpsert, ActorID: who,
		})
	})
	if err != nil {
		return 0, fmt.Errorf("ledger: gate result: %w", err)
	}
	r.ID = id
	return id, nil
}

// LatestForSession returns the newest gate result of a session; ok is false when it has none.
func (g *GateResults) LatestForSession(ctx context.Context, sessionID string) (GateRecord, bool, error) {
	if sessionID == "" {
		return GateRecord{}, false, nil
	}
	row := g.l.db.Readers().QueryRowContext(ctx, `SELECT id, repo_id, COALESCE(session_id,''), COALESCE(range_spec,''), at, status,
		source_changed, docs_changed, impacted_docs, COALESCE(ack_reason,'') FROM gate_results WHERE session_id = ? ORDER BY at DESC, id DESC LIMIT 1`, sessionID)
	var r GateRecord
	var at int64
	var list string
	err := row.Scan(&r.ID, &r.RepoID, &r.SessionID, &r.RangeSpec, &at, &r.Status, &r.SourceChanged, &r.DocsChanged, &list, &r.AckReason)
	if errors.Is(err, sql.ErrNoRows) {
		return GateRecord{}, false, nil
	}
	if err != nil {
		return GateRecord{}, false, fmt.Errorf("ledger: gate result of session %s: %w", sessionID, err)
	}
	r.At = time.UnixMilli(at).UTC()
	if json.Unmarshal([]byte(list), &r.Impacted) != nil {
		r.Impacted = nil // an unreadable list names no documents; the counts still hold
	}
	return r, true, nil
}

// EndedUnjudged lists sessions that ended at or after since and have no gate result written after their end, oldest
// end first, at most limit.
func (g *GateResults) EndedUnjudged(ctx context.Context, since time.Time, limit int) ([]string, error) {
	rows, err := g.l.db.Readers().QueryContext(ctx, `SELECT s.id FROM agent_sessions s
		WHERE s.ended_at IS NOT NULL AND s.ended_at >= ?
		AND NOT EXISTS (SELECT 1 FROM gate_results g WHERE g.session_id = s.id AND g.at >= s.ended_at)
		ORDER BY s.ended_at, s.id LIMIT ?`, ms(since), max(limit, 1))
	if err != nil {
		return nil, fmt.Errorf("ledger: sessions to judge: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("ledger: sessions to judge: %w", err)
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// reasonPrefix is how report_session writes its no_doc_change_reason into a session report's body.
const reasonPrefix = "No document changed because: "

// SessionReason returns the no_doc_change_reason of the session's newest report_session, "" when it gave none.
func (g *GateResults) SessionReason(ctx context.Context, sessionID string) (string, error) {
	if sessionID == "" {
		return "", nil
	}
	var payload string
	err := g.l.db.Readers().QueryRowContext(ctx, `SELECT payload FROM proposals WHERE session_id = ? AND kind = 'session_report'
		ORDER BY created_at DESC, id DESC LIMIT 1`, sessionID).Scan(&payload)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("ledger: session report of %s: %w", sessionID, err)
	}
	var p struct {
		Reason string `json:"no_doc_change_reason"`
		Body   string `json:"body"`
	}
	if json.Unmarshal([]byte(payload), &p) != nil {
		return "", nil
	}
	if r := strings.TrimSpace(p.Reason); r != "" {
		return r, nil
	}
	_, after, ok := strings.Cut(p.Body, reasonPrefix)
	if !ok {
		return "", nil
	}
	reason, _, _ := strings.Cut(after, "\nNot checked: ")
	return strings.TrimSpace(reason), nil
}
