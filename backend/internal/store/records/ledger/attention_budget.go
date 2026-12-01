package ledger

import (
	"context"
	"errors"
	"fmt"

	"plumb.app/backend/internal/store/infra"
)

// summaryRow is the attention_budget repo_id under which the daily summary of a day is recorded. Repository ids are
// UUIDs, so it can never collide with one, and the per-repository counts leave it out.
const summaryRow = "_daily_summary"

// AttentionBudget is the notification budget kept in ledger.sqlite's attention_budget table (APP_DESIGN 4.12): how
// many real-time notifications each repository posted on a local day, and whether that day's summary went out. It
// lives in the ledger so a restart of the daemon does not reset the caps. Days are 'YYYY-MM-DD' in the person's
// local time zone, as the caller formats them.
//
// The counters are bookkeeping, not judgments: they write no change-feed rows, because nothing a client shows is
// derived from them.
type AttentionBudget struct {
	l *Ledger
}

// NewAttentionBudget returns the budget kept in l.
func NewAttentionBudget(l *Ledger) (*AttentionBudget, error) {
	if l == nil {
		return nil, errors.New("ledger: attention budget needs a ledger")
	}
	return &AttentionBudget{l: l}, nil
}

// Realtime returns the real-time notifications posted on day, by repository id. Repositories without any are absent.
func (b *AttentionBudget) Realtime(ctx context.Context, day string) (map[string]int, error) {
	rows, err := b.l.db.Readers().QueryContext(ctx,
		`SELECT repo_id, realtime_notifications FROM attention_budget WHERE day = ? AND repo_id <> ? AND realtime_notifications > 0`,
		day, summaryRow)
	if err != nil {
		return nil, fmt.Errorf("ledger: attention budget of %s: %w", day, err)
	}
	defer rows.Close()
	out := map[string]int{}
	for rows.Next() {
		var id string
		var n int
		if err := rows.Scan(&id, &n); err != nil {
			return nil, fmt.Errorf("ledger: attention budget of %s: %w", day, err)
		}
		out[id] = n
	}
	return out, rows.Err()
}

// AddRealtime counts one more real-time notification posted for repoID on day.
func (b *AttentionBudget) AddRealtime(ctx context.Context, repoID, day string) error {
	if repoID == "" || repoID == summaryRow {
		return fmt.Errorf("ledger: attention budget needs a repository id, got %q", repoID)
	}
	return b.bump(ctx, repoID, day)
}

// SummaryDone reports whether the daily summary of day was settled (posted, or skipped because nothing changed).
func (b *AttentionBudget) SummaryDone(ctx context.Context, day string) (bool, error) {
	var n int
	err := b.l.db.Readers().QueryRowContext(ctx,
		`SELECT COUNT(*) FROM attention_budget WHERE repo_id = ? AND day = ? AND realtime_notifications > 0`, summaryRow, day).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("ledger: daily summary of %s: %w", day, err)
	}
	return n > 0, nil
}

// MarkSummaryDone records that the daily summary of day was settled.
func (b *AttentionBudget) MarkSummaryDone(ctx context.Context, day string) error {
	return b.bump(ctx, summaryRow, day)
}

func (b *AttentionBudget) bump(ctx context.Context, repoID, day string) error {
	if len(day) != len("2006-01-02") {
		return fmt.Errorf("ledger: attention budget day must be YYYY-MM-DD, got %q", day)
	}
	err := b.l.db.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec(`INSERT INTO attention_budget (repo_id, day, realtime_notifications) VALUES (?, ?, 1)
			ON CONFLICT (repo_id, day) DO UPDATE SET realtime_notifications = realtime_notifications + 1`, repoID, day)
		return err
	})
	if err != nil {
		return fmt.Errorf("ledger: attention budget of %s on %s: %w", repoID, day, err)
	}
	return nil
}
