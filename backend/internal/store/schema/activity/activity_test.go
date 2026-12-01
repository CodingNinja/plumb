package activity

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

const specPath = "../../../../../design/APP_DESIGN.md"

// specHeading is the heading above the SQL block this package copies.
const specHeading = "## 9.6 "

func openMigrated(t *testing.T) *sql.DB {
	t.Helper()
	db, err := infra.Open(t.Context(), filepath.Join(t.TempDir(), "activity.sqlite"), infra.KindActivity)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrate.Apply(t.Context(), db, Migrations(), migrate.Options{}); err != nil {
		t.Fatalf("apply: %v", err)
	}
	return db
}

func exec(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), q, args...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

func count(t *testing.T, db *sql.DB, q string, args ...any) int {
	t.Helper()
	var n int
	if err := db.QueryRowContext(t.Context(), q, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
	return n
}

// specNames parses the table and index names out of the spec's SQL block under specHeading.
func specNames(t *testing.T) (tables, indexes []string) {
	t.Helper()
	b, err := os.ReadFile(specPath)
	if err != nil {
		t.Skipf("design/ not reachable: %v", err)
	}
	_, after, ok := strings.Cut(string(b), "\n"+specHeading)
	if !ok {
		t.Fatalf("heading %q not found in the spec", specHeading)
	}
	_, block, ok := strings.Cut(after, "```sql\n")
	if !ok {
		t.Fatalf("no sql block under %q", specHeading)
	}
	block, _, ok = strings.Cut(block, "\n```")
	if !ok {
		t.Fatalf("unterminated sql block under %q", specHeading)
	}
	block = regexp.MustCompile(`--[^\n]*`).ReplaceAllString(block, "")
	for _, m := range regexp.MustCompile(`CREATE (?:VIRTUAL )?TABLE (\w+)`).FindAllStringSubmatch(block, -1) {
		tables = append(tables, m[1])
	}
	for _, m := range regexp.MustCompile(`CREATE (?:UNIQUE )?INDEX (\w+)`).FindAllStringSubmatch(block, -1) {
		indexes = append(indexes, m[1])
	}
	if len(tables) == 0 {
		t.Fatal("no tables parsed from the spec block")
	}
	return tables, indexes
}

func TestSpecObjectsExist(t *testing.T) {
	tables, indexes := specNames(t)
	db := openMigrated(t)
	have := map[string]bool{}
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM sqlite_master WHERE type IN ('table','index')`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		have[n] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	for _, n := range slices.Concat(tables, indexes) {
		if !have[n] {
			t.Errorf("%s from the spec is missing from the migrated schema", n)
		}
	}
}

func TestEveryTableIsStrict(t *testing.T) {
	db := openMigrated(t)
	rows, err := db.QueryContext(t.Context(), `SELECT name, strict FROM pragma_table_list WHERE schema='main' AND type='table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	n := 0
	for rows.Next() {
		var name string
		var strict int
		if err := rows.Scan(&name, &strict); err != nil {
			t.Fatal(err)
		}
		n++
		if strict != 1 {
			t.Errorf("table %s is not STRICT", name)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no tables")
	}
}

func TestForeignKeysOn(t *testing.T) {
	if got := count(t, openMigrated(t), `PRAGMA foreign_keys`); got != 1 {
		t.Fatalf("foreign_keys = %d", got)
	}
}

func TestMigrationsTwiceIsNoOp(t *testing.T) {
	db := openMigrated(t)
	done, err := migrate.Apply(t.Context(), db, Migrations(), migrate.Options{})
	if err != nil || len(done) != 0 {
		t.Fatalf("second apply = %v, %v", done, err)
	}
	if got := len(Migrations()); got != SchemaVersion {
		t.Fatalf("SchemaVersion = %d, migrations = %d", SchemaVersion, got)
	}
}

func TestColumnsClassified(t *testing.T) {
	tags, err := Classes()
	if err != nil {
		t.Fatal(err)
	}
	if err := classify.Check(t.Context(), openMigrated(t), tags); err != nil {
		t.Fatal(err)
	}
}

func hasColumn(t *testing.T, db *sql.DB, table, col string) bool {
	t.Helper()
	return count(t, db, `SELECT count(*) FROM pragma_table_info(?) WHERE name = ?`, table, col) == 1
}

func TestAM1Deviations(t *testing.T) {
	db := openMigrated(t)
	for _, table := range []string{"agent_events", "device_commands", "router_activity"} {
		if !hasColumn(t, db, table, "principal_id") {
			t.Errorf("%s has no principal_id", table)
		}
	}
	if hasColumn(t, db, "egress_payloads", "payload") || !hasColumn(t, db, "egress_payloads", "payload_key") {
		t.Error("egress_payloads must store payload_key, not payload")
	}
	if _, err := db.ExecContext(t.Context(), `INSERT INTO egress_payloads(egress_id, payload_key, at) VALUES ('e', NULL, 1)`); err == nil {
		t.Error("NULL payload_key accepted")
	}
	if got := count(t, db, `SELECT count(*) FROM activity_meta WHERE (key='schema_version' AND value='2') OR (key='retention_days' AND value='90')`); got != 2 {
		t.Errorf("activity_meta defaults = %d rows, want 2", got)
	}
}

var now = clock.Fixed(time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC))

func ago(days int) int64 { return now.Now().Add(-time.Duration(days) * 24 * time.Hour).UnixMilli() }

// seed inserts one row per table at the given age in days.
func seed(t *testing.T, db *sql.DB, key string, days int) {
	t.Helper()
	at := ago(days)
	exec(t, db, `INSERT INTO agent_events(id, session_id, at, kind) VALUES (?, 's', ?, 'stop')`, key, at)
	exec(t, db, `INSERT INTO session_file_touches(session_id, path, change, is_doc, first_at, last_at) VALUES (?, 'p', 'read', 0, ?, ?)`, key, at, at)
	exec(t, db, `INSERT INTO transcripts(id, repo_id, agent, content_sha256, adapter, imported_at) VALUES (?, 'r', 'a', 'h', 'pasted@1', ?)`, key, at)
	exec(t, db, `INSERT INTO transcript_events(transcript_id, idx, role, type) VALUES (?, 0, 'user', 'message'), (?, 1, 'user', 'message')`, key, key)
	exec(t, db, `INSERT INTO context_reads(transcript_id, event_idx, path, resolution) VALUES (?, 0, 'p', 'hook_oid')`, key)
	exec(t, db, `INSERT INTO decisions_flagged(transcript_id, event_idx, span_start, span_end, trace, created_at) VALUES (?, 0, 0, 1, '{}', ?)`, key, at)
	exec(t, db, `INSERT INTO device_commands(command_id, device_id, action, payload, result, received_at, channel) VALUES (?, 'd', 'a', '{}', 'ok', ?, 'lan')`, key, at)
	exec(t, db, `INSERT INTO egress_payloads(egress_id, payload_key, at) VALUES (?, 'k', ?)`, key, at)
	exec(t, db, `INSERT INTO router_activity(at, task_id, tier, route, outcome) VALUES (?, 't', 'x', 'cache', 'ok')`, at)
}

var pruned = []string{"agent_events", "session_file_touches", "transcripts", "transcript_events", "context_reads", "decisions_flagged", "device_commands", "egress_payloads", "router_activity"}

func rowCounts(t *testing.T, db *sql.DB) map[string]int {
	t.Helper()
	m := map[string]int{}
	for _, table := range pruned {
		m[table] = count(t, db, `SELECT count(*) FROM `+table)
	}
	return m
}

// run executes every statement until it deletes fewer than MaxRowsPerStatement rows, as m2-go-12 does.
func run(t *testing.T, db *sql.DB, days int) {
	t.Helper()
	for _, st := range PruneStatements(now.Now(), days) {
		for {
			res, err := db.ExecContext(t.Context(), st.SQL, st.Args...)
			if err != nil {
				t.Fatalf("%s: %v", st.Table, err)
			}
			n, _ := res.RowsAffected()
			if n < MaxRowsPerStatement {
				break
			}
		}
	}
}

func TestRetentionBoundaries(t *testing.T) {
	db := openMigrated(t)
	seed(t, db, "d89", 89)
	seed(t, db, "d90", 90)
	seed(t, db, "d91", 91)
	run(t, db, 90)
	got := rowCounts(t, db)
	for _, table := range pruned {
		want := 2 // 89 and 90 days old stay; 91 goes
		if table == "egress_payloads" {
			want = 0 // egress copies live 30 days regardless
		}
		if table == "transcript_events" {
			want = 4
		}
		if got[table] != want {
			t.Errorf("%s: %d rows after prune, want %d", table, got[table], want)
		}
	}
	if got := count(t, db, `SELECT count(*) FROM agent_events WHERE id = 'd91'`); got != 0 {
		t.Error("the 91-day-old event survived")
	}
}

func TestRetentionHonoursConfiguredDays(t *testing.T) {
	for _, tc := range []struct{ days, keepAge, dropAge int }{{30, 29, 31}, {365, 364, 366}} {
		db := openMigrated(t)
		seed(t, db, "keep", tc.keepAge)
		seed(t, db, "drop", tc.dropAge)
		run(t, db, tc.days)
		if got := count(t, db, `SELECT count(*) FROM agent_events`); got != 1 {
			t.Errorf("days=%d: agent_events = %d, want 1", tc.days, got)
		}
		if got := count(t, db, `SELECT count(*) FROM transcripts WHERE id = 'keep'`); got != 1 {
			t.Errorf("days=%d: kept transcript missing", tc.days)
		}
		if got := count(t, db, `SELECT count(*) FROM transcripts WHERE id = 'drop'`); got != 0 {
			t.Errorf("days=%d: expired transcript survived", tc.days)
		}
	}
	// egress copies are always 30 days, even with 365-day retention.
	db := openMigrated(t)
	seed(t, db, "e", 31)
	run(t, db, 365)
	if got := count(t, db, `SELECT count(*) FROM egress_payloads`); got != 0 {
		t.Errorf("egress_payloads = %d after 31 days at retention 365", got)
	}
	if got := count(t, db, `SELECT count(*) FROM agent_events`); got != 1 {
		t.Errorf("agent_events = %d, want 1", got)
	}
}

func TestPruneStatementsAreBounded(t *testing.T) {
	sts := PruneStatements(now.Now(), 90)
	db := openMigrated(t)
	for i := range 12 {
		exec(t, db, `INSERT INTO agent_events(id, session_id, at, kind) VALUES (?, 's', ?, 'stop')`, "e"+string(rune('a'+i)), ago(200))
	}
	st := sts[0]
	if st.Table != "agent_events" || st.Args[len(st.Args)-1] != MaxRowsPerStatement {
		t.Fatalf("first statement = %+v", st)
	}
	// Shrink the bound to prove the LIMIT binds: 12 rows, limit 5.
	res, err := db.ExecContext(t.Context(), st.SQL, st.Args[0], 5)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 5 {
		t.Fatalf("deleted %d rows, want 5", n)
	}
	if got := PruneStatements(now.Now(), 0); got[0].Args[0] != PruneStatements(now.Now(), DefaultRetentionDays)[0].Args[0] {
		t.Error("invalid days did not fall back to the default")
	}
}

// A context_reads row with no transcripts row (written first, or from a hook session without a transcript) has no
// age to judge, so no prune statement may delete it.
func TestPruneKeepsOrphanContextReads(t *testing.T) {
	db := openMigrated(t)
	exec(t, db, `INSERT INTO context_reads(transcript_id, event_idx, path, resolution) VALUES ('no-such-transcript', 0, 'p', 'hook_oid')`)
	run(t, db, 30)
	if got := count(t, db, `SELECT count(*) FROM context_reads`); got != 1 {
		t.Errorf("orphan context_reads row count = %d after prune, want 1", got)
	}
}
