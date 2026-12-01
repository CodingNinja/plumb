// Package activity implements store.ActivityLog on SQLite for activity.sqlite (APP_DESIGN §9.6): the retention
// setting and the pruning job. All writes go through the activity file's writer lane (S31), in bounded batches (S10).
package activity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	schema "plumb.app/backend/internal/store/schema/activity"
)

const retentionKey = "retention_days"

// Log is the SQLite implementation of store.ActivityLog.
type Log struct {
	db  *infra.DB
	clk clock.Clock
}

var _ store.ActivityLog = (*Log)(nil)

// New returns the activity log on db, which must be an opened, migrated activity database (infra.KindActivity)
// with a writer lane. clk supplies the time pruning measures age against (S14).
func New(db *infra.DB, clk clock.Clock) (*Log, error) {
	if db == nil || db.Kind() != infra.KindActivity || db.Lane() == nil {
		return nil, errors.New("activity: need an open, writable activity database")
	}
	if clk == nil {
		return nil, errors.New("activity: need a clock")
	}
	return &Log{db: db, clk: clk}, nil
}

// Retention implements store.ActivityLog. A missing or unreadable setting means the default.
func (l *Log) Retention(ctx context.Context) (int, error) {
	var v string
	err := l.db.Readers().QueryRowContext(ctx, "SELECT value FROM activity_meta WHERE key = ?", retentionKey).Scan(&v)
	switch {
	case err == nil:
	case errors.Is(err, sql.ErrNoRows):
		return store.DefaultRetentionDays, nil
	default:
		return 0, fmt.Errorf("activity: read retention: %w", err)
	}
	days, err := strconv.Atoi(v)
	if err != nil || !store.ValidRetention(days) {
		return store.DefaultRetentionDays, nil
	}
	return days, nil
}

// SetRetention implements store.ActivityLog.
func (l *Log) SetRetention(ctx context.Context, days int) error {
	if !store.ValidRetention(days) {
		return fmt.Errorf("%w: %d", store.ErrInvalidRetention, days)
	}
	return l.db.Update(ctx, func(tx *infra.Tx) error {
		_, err := tx.Exec("INSERT INTO activity_meta(key, value) VALUES (?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value",
			retentionKey, strconv.Itoa(days))
		return err
	})
}

// Prune implements store.ActivityLog. Each statement of schema.PruneStatements deletes at most
// schema.MaxRowsPerStatement rows; it is repeated, one lane unit per run, until it deletes fewer.
func (l *Log) Prune(ctx context.Context) (store.PruneResult, error) {
	days, err := l.Retention(ctx)
	if err != nil {
		return store.PruneResult{}, err
	}
	res := store.PruneResult{RetentionDays: days, Deleted: map[string]int64{}}
	for _, st := range schema.PruneStatements(l.clk.Now(), days) {
		for {
			var n int64
			err := l.db.Update(ctx, func(tx *infra.Tx) error {
				r, err := tx.Exec(st.SQL, st.Args...)
				if err != nil {
					return err
				}
				n, err = r.RowsAffected()
				return err
			})
			if err != nil {
				return res, fmt.Errorf("activity: prune %s: %w", st.Table, err)
			}
			if n > 0 {
				res.Deleted[st.Table] += n
			}
			if n < schema.MaxRowsPerStatement {
				break
			}
		}
	}
	return res, nil
}
