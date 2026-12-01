package activity

import (
	"fmt"
	"time"
)

// Retention settings (section 9.1: retention 90 days, configurable 30/90/365; egress payload copies 30 days).
const (
	DefaultRetentionDays = 90
	EgressRetentionDays  = 30
	// MaxRowsPerStatement bounds every prune statement (S10): the caller repeats a statement while it deletes
	// MaxRowsPerStatement rows, so no single write transaction holds the activity lane for long.
	MaxRowsPerStatement = 5000
)

// Statement is one bounded DELETE with its positional arguments.
type Statement struct {
	Table string
	SQL   string
	Args  []any
}

// PruneStatements returns the retention statements for days of history as of now, in the order they must run (a
// transcript's events before the transcript, the transcript before rows that hang off it). Each deletes at most
// MaxRowsPerStatement rows of one table, keyed on that table's own time column; a row exactly days old is kept.
// days outside 1..3650 means DefaultRetentionDays. egress_payloads always uses EgressRetentionDays. The caller runs
// them through the activity lane (m2-go-12); this package opens no database.
func PruneStatements(now time.Time, days int) []Statement {
	if days < 1 || days > 3650 {
		days = DefaultRetentionDays
	}
	cutoff := cutoffMillis(now, days)
	egress := cutoffMillis(now, EgressRetentionDays)
	limit := MaxRowsPerStatement
	byRowid := func(table, col string, cut int64) Statement {
		return Statement{Table: table, Args: []any{cut, limit}, SQL: fmt.Sprintf(
			"DELETE FROM %[1]s WHERE rowid IN (SELECT rowid FROM %[1]s WHERE %[2]s < ? ORDER BY %[2]s LIMIT ?)", table, col)}
	}
	return []Statement{
		byRowid("agent_events", "at", cutoff),
		byRowid("session_file_touches", "last_at", cutoff),
		// Expired transcripts: events first (WITHOUT ROWID, so keyed on the primary key), then the transcripts that
		// have none left, so the cascade never deletes more than one bounded batch.
		{Table: "transcript_events", Args: []any{cutoff, limit}, SQL: "DELETE FROM transcript_events WHERE (transcript_id, idx) IN " +
			"(SELECT transcript_id, idx FROM transcript_events WHERE transcript_id IN (SELECT id FROM transcripts WHERE imported_at < ?) LIMIT ?)"},
		// context_reads has no time column: it is keyed on the joined transcripts.imported_at, so a row whose
		// transcript does not exist (yet) is never swept. It runs before transcripts so the parent is still there.
		{Table: "context_reads", Args: []any{cutoff, limit}, SQL: "DELETE FROM context_reads WHERE (transcript_id, event_idx, path) IN " +
			"(SELECT r.transcript_id, r.event_idx, r.path FROM context_reads AS r JOIN transcripts AS t ON t.id = r.transcript_id " +
			"WHERE t.imported_at < ? LIMIT ?)"},
		{Table: "transcripts", Args: []any{cutoff, limit}, SQL: "DELETE FROM transcripts WHERE id IN (SELECT id FROM transcripts AS t " +
			"WHERE imported_at < ? AND NOT EXISTS (SELECT 1 FROM transcript_events WHERE transcript_id = t.id) ORDER BY imported_at LIMIT ?)"},
		{Table: "decisions_flagged", Args: []any{cutoff, limit}, SQL: "DELETE FROM decisions_flagged WHERE (transcript_id, event_idx, span_start) IN " +
			"(SELECT transcript_id, event_idx, span_start FROM decisions_flagged WHERE created_at < ? LIMIT ?)"},
		byRowid("device_commands", "received_at", cutoff),
		byRowid("egress_payloads", "at", egress),
		byRowid("router_activity", "at", cutoff),
	}
}

func cutoffMillis(now time.Time, days int) int64 {
	return now.Add(-time.Duration(days) * 24 * time.Hour).UnixMilli()
}
