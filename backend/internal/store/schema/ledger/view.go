package ledger

import (
	"context"
	"database/sql"
	"fmt"
)

// ViewName is the TEMP view ViewSQL creates.
const ViewName = "findings_effective"

// ViewSQL is the effective finding state view of APP_DESIGN section 9.4, copied verbatim with sed. It is a TEMP view
// on an index reader connection: the index's findings, snapshots, suppression_matches and fingerprint_aliases tables
// in main, and this ledger ATTACHed read-only as "ledger". The displayed state is the newest human or companion
// finding_states row (a tie goes to the human row); agent rows appear only as agent_says_*.
const ViewSQL = `
CREATE TEMP VIEW findings_effective AS
SELECT f.*,
  CASE WHEN s.fingerprint IS NOT NULL AND (s.reopen_on_change = 0 OR s.evidence_hash = f.evidence_hash)
       THEN s.state ELSE f.default_state END AS state,
  CASE WHEN s.fingerprint IS NOT NULL AND s.reopen_on_change = 1 AND s.evidence_hash <> f.evidence_hash
       THEN 1 ELSE 0 END AS reopened,
  s.reason AS state_reason, s.actor_kind AS state_actor,          -- 'human' | 'companion' (agents never appear here)
  a.state AS agent_says_state, a.reason AS agent_says_reason,      -- attested, display only
  EXISTS (SELECT 1 FROM suppression_matches m
          WHERE m.snapshot_id = f.snapshot_id AND m.fingerprint = f.fingerprint) AS suppressed
FROM findings f
JOIN snapshots sn ON sn.id = f.snapshot_id
LEFT JOIN fingerprint_aliases fa ON fa.snapshot_id = f.snapshot_id AND fa.fingerprint = f.fingerprint
LEFT JOIN ledger.finding_states s ON s.repo_id = sn.repo_id AND s.actor_kind IN ('human','companion')
       AND s.fingerprint = COALESCE(fa.ledger_fingerprint, f.fingerprint)
       AND NOT EXISTS (SELECT 1 FROM ledger.finding_states n               -- newest human/companion row wins; tie → human
                       WHERE n.repo_id = s.repo_id AND n.fingerprint = s.fingerprint
                         AND n.actor_kind IN ('human','companion') AND n.actor_kind <> s.actor_kind
                         AND (n.at > s.at OR (n.at = s.at AND n.actor_kind = 'human')))
LEFT JOIN ledger.finding_states a ON a.repo_id = sn.repo_id AND a.actor_kind = 'agent'
       AND a.fingerprint = COALESCE(fa.ledger_fingerprint, f.fingerprint);
`

// Execer is the part of *sql.Conn, *sql.DB and *sql.Tx that InstallView needs.
type Execer interface {
	ExecContext(ctx context.Context, query string, args ...any) (sql.Result, error)
}

// InstallView creates findings_effective on conn, which must already have the ledger ATTACHed as "ledger". TEMP
// objects belong to one connection, so call it once on every index reader connection; a second call on the same
// connection fails because the view exists.
func InstallView(ctx context.Context, conn Execer) error {
	if _, err := conn.ExecContext(ctx, ViewSQL); err != nil {
		return fmt.Errorf("ledger: install %s: %w", ViewName, err)
	}
	return nil
}
