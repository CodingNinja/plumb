package activity_test

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/records/activity"
	schema "plumb.app/backend/internal/store/schema/activity"
	"plumb.app/backend/internal/store/storetest"
)

// TestContractActivityLog runs the backend-independent ActivityLog suite on SQLite.
func TestContractActivityLog(t *testing.T) {
	t.Parallel()
	storetest.RunActivityLog(t, openFixture)
}

func openFixture(t *testing.T) storetest.ActivityFixture {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "activity.sqlite"), infra.KindActivity, infra.OpenOptions{
		Clock: clk, Migrations: schema.Migrations(), Lane: infra.LaneOptions{Window: time.Millisecond},
	})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	log, err := activity.New(db, clk)
	storetest.NoErr(t, err, "New")
	seq := 0
	return storetest.ActivityFixture{
		Log: log, Clock: clk,
		Seed: func(ctx context.Context, k storetest.ActivityKind, at ...time.Time) error {
			return db.Update(ctx, func(tx *infra.Tx) error {
				for _, a := range at {
					seq++
					if err := seed(tx, k, seq, a.UnixMilli()); err != nil {
						return err
					}
				}
				return nil
			})
		},
		Count: func(ctx context.Context, k storetest.ActivityKind) (int, error) {
			table := map[storetest.ActivityKind]string{
				storetest.ActivityEvent: "agent_events", storetest.ActivityEgress: "egress_payloads",
				storetest.ActivityTranscript: "transcripts",
			}[k]
			var n int
			err := db.Readers().QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&n)
			return n, err
		},
	}
}

func seed(tx *infra.Tx, k storetest.ActivityKind, n int, at int64) error {
	id := fmt.Sprintf("row-%d", n)
	var err error
	switch k {
	case storetest.ActivityEvent:
		_, err = tx.Exec("INSERT INTO agent_events(id, session_id, at, kind) VALUES (?, 's', ?, 'stop')", id, at)
	case storetest.ActivityEgress:
		_, err = tx.Exec("INSERT INTO egress_payloads(egress_id, payload_key, at) VALUES (?, 'k', ?)", id, at)
	case storetest.ActivityTranscript:
		if _, err = tx.Exec("INSERT INTO transcripts(id, repo_id, agent, content_sha256, adapter, imported_at) VALUES (?, 'r', 'a', 'h', 'pasted@1', ?)", id, at); err == nil {
			_, err = tx.Exec("INSERT INTO transcript_events(transcript_id, idx, role, type) VALUES (?, 0, 'user', 'message')", id)
		}
	default:
		err = fmt.Errorf("unknown kind %q", k)
	}
	return err
}

func TestNewRejectsWrongDatabase(t *testing.T) {
	t.Parallel()
	if _, err := activity.New(nil, storetest.NewClock(storetest.Epoch)); err == nil {
		t.Fatal("New(nil) returned no error")
	}
}
