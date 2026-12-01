package ledger_test

import (
	"path/filepath"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/ledger"
)

// A v2 ledger holding one proposal per stored status migrates to v3 with every row unchanged and undone_at empty;
// the status CHECK still holds.
func TestMigrationV3AddsUndoneAtKeepingProposals(t *testing.T) {
	ctx := t.Context()
	db, err := infra.Open(ctx, filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrate.Apply(ctx, db, ledger.Migrations()[:2], migrate.Options{Clock: clock.Fixed(created), NeverDestructive: true}); err != nil {
		t.Fatal(err)
	}
	statuses := []string{"pending", "applied", "accepted", "rejected", "deferred", "outdated", "observed_in_git", "expired"}
	const cols = `id, repo_id, session_id, client_name, origin, kind, target_doc_id, target_path, base_blob, payload,
		payload_sha256, prior_matches, authority_warnings, status, decided_at, decided_by, decision_reason,
		applied_pre_image_sha256, reconciled_commit_oid, idempotency_key, created_at, org_id`
	for i, s := range statuses {
		mustExec(t, db, `INSERT INTO proposals (`+cols+`) VALUES (?, 'r1', 's', 'c', 'agent', 'change', 'd', 'p.md', 'b',
			'{}', 'h', '[]', '[]', ?, 5, 'u', 'why', 'pre', 'oid', ?, ?, 'o')`, "p"+s, s, "key-"+s, i)
	}
	snapshot := func() string {
		t.Helper()
		var out string
		if err := db.QueryRowContext(ctx, `SELECT group_concat(row, '|') FROM (SELECT concat_ws(',', `+cols+`) AS row
			FROM proposals ORDER BY id)`).Scan(&out); err != nil {
			t.Fatal(err)
		}
		return out
	}
	before := snapshot()
	applied, err := ledger.Migrate(ctx, db, migrate.Options{Clock: clock.Fixed(created.Add(time.Hour))})
	if err != nil || len(applied) != 1 || applied[0] != ledger.V3Name {
		t.Fatalf("applied %v, %v; want [%s]", applied, err, ledger.V3Name)
	}
	if got := meta(t, db, ledger.MetaSchemaVersion); got != "3" {
		t.Errorf("schema_version = %q, want 3", got)
	}
	if after := snapshot(); after != before {
		t.Fatalf("proposals changed by 0003:\n before %s\n after  %s", before, after)
	}
	var set int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM proposals WHERE undone_at IS NOT NULL`).Scan(&set); err != nil || set != 0 {
		t.Fatalf("undone_at set on %d rows, %v", set, err)
	}
	mustExec(t, db, `UPDATE proposals SET undone_at = 9 WHERE id = 'papplied'`)
	if _, err := db.ExecContext(ctx, `UPDATE proposals SET status = 'nonsense' WHERE id = 'ppending'`); err == nil {
		t.Fatal("an unknown status was stored")
	}
	if _, err := db.ExecContext(ctx, `INSERT INTO proposals (`+cols+`) SELECT 'dup', repo_id, session_id, client_name, origin,
		kind, target_doc_id, target_path, base_blob, payload, payload_sha256, prior_matches, authority_warnings, status,
		decided_at, decided_by, decision_reason, applied_pre_image_sha256, reconciled_commit_oid, idempotency_key,
		created_at, org_id FROM proposals WHERE id = 'ppending'`); err == nil {
		t.Fatal("a second proposal with the same idempotency key was stored")
	}
}
