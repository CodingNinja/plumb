package ledger_test

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store/infra"
	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
	"plumb.app/backend/internal/store/schema/ledger"
)

// v1SHA256 pins migration v1. If this test fails, ledger.sql was edited: revert it and add a new migration instead.
const v1SHA256 = "b1b12fe9b71c01b3fd3bdae7ac6297beb41847d90a05bff8dab9f228b10a76aa"

var created = time.Date(2026, 11, 25, 9, 30, 15, 123_000_000, time.UTC)

func openLedger(t *testing.T) (*sql.DB, string) {
	t.Helper()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "ledger.sqlite")
	db, err := infra.Open(ctx, path, infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	applied, err := ledger.Migrate(ctx, db, migrate.Options{Clock: clock.Fixed(created)})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 3 || applied[0] != ledger.V1Name || applied[1] != ledger.V2Name || applied[2] != ledger.V3Name {
		t.Fatalf("applied %v, want [%s %s %s]", applied, ledger.V1Name, ledger.V2Name, ledger.V3Name)
	}
	return db, path
}

func meta(t *testing.T, db *sql.DB, key string) string {
	t.Helper()
	var v string
	if err := db.QueryRowContext(t.Context(), `SELECT value FROM ledger_meta WHERE key = ?`, key).Scan(&v); err != nil {
		t.Fatalf("ledger_meta %s: %v", key, err)
	}
	return v
}

func mustExec(t *testing.T, db ledger.Execer, query string, args ...any) {
	t.Helper()
	if _, err := db.ExecContext(t.Context(), query, args...); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
}

func mustFail(t *testing.T, db ledger.Execer, want, query string, args ...any) {
	t.Helper()
	_, err := db.ExecContext(t.Context(), query, args...)
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("%s: got %v, want an error containing %q", query, err, want)
	}
}

func TestMigrateWritesMeta(t *testing.T) {
	db, _ := openLedger(t)
	if got, want := meta(t, db, ledger.MetaSchemaVersion), strconv.Itoa(ledger.SchemaVersion); got != want {
		t.Errorf("schema_version = %q, want %s", got, want)
	}
	want := "1795599015123"
	if got := meta(t, db, ledger.MetaCreatedAt); got != want {
		t.Errorf("created_at = %q, want %s", got, want)
	}
	again, err := ledger.Migrate(t.Context(), db, migrate.Options{Clock: clock.Fixed(created.Add(time.Hour))})
	if err != nil || len(again) != 0 {
		t.Fatalf("second Migrate = %v, %v; want nothing applied", again, err)
	}
	if got := meta(t, db, ledger.MetaCreatedAt); got != want {
		t.Errorf("created_at after second Migrate = %q, want %s", got, want)
	}
}

func TestMigrateNeedsClock(t *testing.T) {
	db, err := infra.Open(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := ledger.Migrate(t.Context(), db, migrate.Options{}); !errors.Is(err, ledger.ErrNoClock) {
		t.Fatalf("Migrate without a clock = %v, want ErrNoClock", err)
	}
}

// A crash between applying v1 and stamping created_at leaves no stamp; the next Migrate takes v1's applied_at.
func TestCreatedAtFilledAfterInterruptedStamp(t *testing.T) {
	ctx := t.Context()
	db, err := infra.Open(ctx, filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrate.Apply(ctx, db, ledger.Migrations(), migrate.Options{Clock: clock.Fixed(created)}); err != nil {
		t.Fatal(err)
	}
	if _, err := ledger.Migrate(ctx, db, migrate.Options{Clock: clock.Fixed(created.Add(time.Hour))}); err != nil {
		t.Fatal(err)
	}
	if got, want := meta(t, db, ledger.MetaCreatedAt), "1795599015000"; got != want {
		t.Errorf("created_at = %q, want %s (v1's applied_at in ms)", got, want)
	}
}

func TestV1ChecksumPinned(t *testing.T) {
	db, _ := openLedger(t)
	sum := sha256.Sum256([]byte(ledger.Migrations()[0].SQL))
	if got := hex.EncodeToString(sum[:]); got != v1SHA256 {
		t.Fatalf("ledger v1 SHA-256 = %s, want %s: v1 is migrated forever and must never change; add a new migration", got, v1SHA256)
	}
	var recorded string
	if err := db.QueryRowContext(t.Context(), `SELECT sha256 FROM schema_migrations WHERE name = ?`, ledger.V1Name).
		Scan(&recorded); err != nil {
		t.Fatal(err)
	}
	if recorded != v1SHA256 {
		t.Errorf("schema_migrations records %s, want %s", recorded, v1SHA256)
	}
}

// specLedgerTables reads the table names of the §9.4 SQL block from APP_DESIGN.md.
func specLedgerTables(t *testing.T) []string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	const spec = "design/APP_DESIGN.md"
	for {
		if _, err := os.Stat(filepath.Join(dir, spec)); err == nil {
			break
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Skip("design/APP_DESIGN.md not found above the package directory; the spec table list cannot be checked")
		}
		dir = parent
	}
	data, err := fs.ReadFile(os.DirFS(dir), spec)
	if err != nil {
		t.Fatal(err)
	}
	create := regexp.MustCompile(`^CREATE TABLE (\w+)`)
	var tables []string
	inSection, inBlock := false, false
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case strings.HasPrefix(line, "## 9.4 "):
			inSection = true
		case inSection && !inBlock && line == "```sql":
			inBlock = true
		case inBlock && line == "```":
			return tables
		case inBlock:
			if m := create.FindStringSubmatch(line); m != nil {
				tables = append(tables, m[1])
			}
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	t.Fatalf("no ledger SQL block found under ## 9.4 in %s", filepath.Join(dir, spec))
	return nil
}

func TestEverySpecTableExistsAndIsStrict(t *testing.T) {
	db, _ := openLedger(t)
	tables := specLedgerTables(t)
	if len(tables) < 30 {
		t.Fatalf("parsed only %d tables from §9.4: %v", len(tables), tables)
	}
	for _, name := range append(tables, "change_feed") {
		var strict int
		err := db.QueryRowContext(t.Context(),
			`SELECT strict FROM pragma_table_list WHERE schema = 'main' AND name = ?`, name).Scan(&strict)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			t.Errorf("table %s is missing", name)
		case err != nil:
			t.Fatal(err)
		case strict != 1:
			t.Errorf("table %s is not STRICT", name)
		}
	}
}

func TestForeignKeysHold(t *testing.T) {
	db, _ := openLedger(t)
	rows, err := db.QueryContext(t.Context(), `PRAGMA foreign_key_check`)
	if err != nil {
		t.Fatal(err)
	}
	if rows.Next() {
		t.Error("foreign_key_check reports violations on a fresh ledger")
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	mustFail(t, db, "FOREIGN KEY", `INSERT INTO verification_dependencies(verification_id, ordinal, dep_kind, tier)
		VALUES ('missing', 1, 'file', 'exact')`)
	mustFail(t, db, "FOREIGN KEY", `INSERT INTO refusal_reports(id, repo_id, pasted_text_sha256, pasted_text_redacted,
		refutation_id, created_at, org_id, actor_id) VALUES ('r', 'repo', 'h', 'text', 'missing', 1, 'local', 'user:local')`)
	insertVerification(t, db, "v1", "human", "judged")
	mustExec(t, db, `INSERT INTO verification_dependencies(verification_id, ordinal, dep_kind, tier) VALUES ('v1', 1, 'file', 'exact')`)
	mustFail(t, db, "FOREIGN KEY", `INSERT INTO verifications(id, repo_id, doc_id, verified_commit_oid, doc_content_oid,
		worktree_dirty, method, basis, actor_kind, actor_id, at, org_id, superseded_by)
		VALUES ('v2', 'repo', 'd', 'c', 'b', 0, 'human_review', 'judged', 'human', 'user:local', 1, 'local', 'missing')`)
}

func insertVerification(t *testing.T, db ledger.Execer, id, kind, basis string) {
	t.Helper()
	mustExec(t, db, `INSERT INTO verifications(id, repo_id, doc_id, verified_commit_oid, doc_content_oid, worktree_dirty,
		method, basis, actor_kind, actor_id, at, org_id) VALUES (?, 'repo', 'd', 'c', 'b', 0, 'human_review', ?, ?, 'user:local', 1, 'local')`,
		id, basis, kind)
}

// BUILD_PROMPT rule 10: agents attest, humans judge, companions never verify.
func TestVerificationChecks(t *testing.T) {
	db, _ := openLedger(t)
	insertVerification(t, db, "human-judged", "human", "judged")
	insertVerification(t, db, "agent-attested", "agent", "attested")
	q := `INSERT INTO verifications(id, repo_id, doc_id, verified_commit_oid, doc_content_oid, worktree_dirty,
		method, basis, actor_kind, actor_id, at, org_id) VALUES (?, 'repo', 'd', 'c', 'b', 0, 'agent_attested', ?, ?, 'user:local', 1, 'local')`
	mustFail(t, db, "CHECK constraint failed", q, "agent-judged", "judged", "agent")
	mustFail(t, db, "CHECK constraint failed", q, "human-attested", "attested", "human")
	mustFail(t, db, "CHECK constraint failed", q, "companion", "judged", "companion")
	mustFail(t, db, "CHECK constraint failed", q, "companion-attested", "attested", "companion")
}

func insertState(t *testing.T, db ledger.Execer, fp, kind, state, evidence string, at int64) {
	t.Helper()
	attested := 0
	if kind == "agent" {
		attested = 1
	}
	mustExec(t, db, `INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id, state, reason, evidence_hash,
		attested, at, org_id) VALUES ('repo', ?, ?, 'user:local', ?, 'why', ?, ?, ?, 'local')`,
		fp, kind, state, evidence, attested, at)
}

func TestFindingStatesOneRowPerActorKind(t *testing.T) {
	db, _ := openLedger(t)
	for _, k := range []actor.Kind{actor.Human, actor.Companion, actor.Agent} {
		insertState(t, db, "fp", string(k), "confirmed", "e", 1)
	}
	mustFail(t, db, "UNIQUE constraint failed", `INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id,
		state, evidence_hash, at, org_id) VALUES ('repo', 'fp', 'human', 'user:other', 'dismissed', 'e', 2, 'local')`)
	// The existing CHECKs stay: an agent row must be attested, a non-agent row must not be.
	mustFail(t, db, "CHECK constraint failed", `INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id,
		state, evidence_hash, attested, at, org_id) VALUES ('repo', 'fp2', 'agent', 'user:local', 'confirmed', 'e', 0, 1, 'local')`)
	mustFail(t, db, "NOT NULL constraint failed", `INSERT INTO finding_states(repo_id, fingerprint, actor_kind,
		state, evidence_hash, at, org_id) VALUES ('repo', 'fp3', 'human', 'confirmed', 'e', 1, 'local')`)
	var n int
	if err := db.QueryRowContext(t.Context(), `SELECT count(*) FROM finding_states WHERE fingerprint = 'fp'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 3 {
		t.Errorf("%d rows for fp, want one per actor kind (3)", n)
	}
}

// AM1 §6.2: personal state is keyed by subject, so one person's mark never hides an item from a teammate.
func TestPersonalMarksAreKeyedBySubject(t *testing.T) {
	db, _ := openLedger(t)
	q := `INSERT INTO attention_marks(repo_id, item_key, mark, actor_kind, actor_id, at) VALUES ('repo', 'item', 'snoozed', 'human', ?, 1)`
	mustExec(t, db, q, "user:a")
	mustExec(t, db, q, "user:b")
	mustFail(t, db, "UNIQUE constraint failed", q, "user:a")
	var n int
	if err := db.QueryRowContext(t.Context(),
		`SELECT count(*) FROM attention_marks WHERE repo_id = 'repo' AND item_key = 'item' AND actor_id = 'user:b'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("user:b has %d marks on the item, want 1", n)
	}
	q = `INSERT INTO inbox_marks(repo_id, doc_id, seen_content_oid, at, actor_id) VALUES ('repo', 'doc', ?, 1, ?)`
	mustExec(t, db, q, "oid1", "user:a")
	mustExec(t, db, q, "oid2", "user:b")
	mustFail(t, db, "UNIQUE constraint failed", q, "oid3", "user:a")
}

func TestRepositoryLocatorKindsMatchCore(t *testing.T) {
	db, _ := openLedger(t)
	q := `INSERT INTO repositories(id, display_name, root_path, org_id, locator, locator_kind, added_at, quiet_start_until)
		VALUES (?, 'r', '/r', 'local', x'00', ?, 1, 2)`
	for i, k := range []repo.LocatorKind{repo.LocatorBookmark, repo.LocatorBookmarkScoped, repo.LocatorFileID, repo.LocatorPathOnly} {
		mustExec(t, db, q, string(rune('a'+i)), string(k))
	}
	mustFail(t, db, "CHECK constraint failed", q, "z", "url")
	mustFail(t, db, "NOT NULL constraint failed", `INSERT INTO repositories(id, display_name, root_path, added_at,
		quiet_start_until) VALUES ('n', 'r', '/r', 1, 2)`)
}

func TestChangeFeed(t *testing.T) {
	db, _ := openLedger(t)
	q := `INSERT INTO change_feed(org_id, repo_id, entity_kind, entity_id, op, actor_id, at) VALUES ('local', 'repo', 'repositories', 'repo', ?, 'user:local', 1)`
	mustExec(t, db, q, "upsert")
	mustExec(t, db, q, "delete")
	mustFail(t, db, "CHECK constraint failed", q, "update")
	var seqs []int64
	rows, err := db.QueryContext(t.Context(), `SELECT seq FROM change_feed ORDER BY seq`)
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var s int64
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		seqs = append(seqs, s)
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	if len(seqs) != 2 || seqs[0] != 1 || seqs[1] != 2 {
		t.Errorf("seqs = %v, want [1 2]", seqs)
	}
	var idx string
	if err := db.QueryRowContext(t.Context(),
		`SELECT group_concat(name) FROM pragma_index_info('change_feed_repo')`).Scan(&idx); err != nil {
		t.Fatal(err)
	}
	if idx != "repo_id,seq" {
		t.Errorf("change_feed_repo covers %q, want repo_id,seq", idx)
	}
}

func TestColumnsClassified(t *testing.T) {
	db, _ := openLedger(t)
	tags, err := ledger.Classes()
	if err != nil {
		t.Fatal(err)
	}
	if err := classify.Check(t.Context(), db, tags); err != nil {
		t.Fatal(err)
	}
	// §9.4: free text that can hold pasted or agent-supplied text is secret_prone.
	for _, c := range []classify.Column{
		{Table: "finding_states", Name: "reason"},
		{Table: "doc_overrides", Name: "note"},
		{Table: "refusal_reports", Name: "pasted_text_redacted"},
		{Table: "proposals", Name: "payload"},
	} {
		if tags[c] != classify.SecretProne {
			t.Errorf("%s is %q, want secret_prone", c, tags[c])
		}
	}
}

// openIndexWithLedger returns a connection to a scratch index that has the minimal tables findings_effective reads,
// with the ledger ATTACHed as "ledger" and the view installed.
func openIndexWithLedger(t *testing.T, ledgerPath string) *sql.Conn {
	t.Helper()
	ctx := t.Context()
	idx, err := infra.Open(ctx, filepath.Join(t.TempDir(), "index.sqlite"), infra.KindIndex)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = idx.Close() })
	conn, err := idx.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	for _, q := range []string{
		`CREATE TABLE snapshots (id TEXT PRIMARY KEY, repo_id TEXT NOT NULL) STRICT`,
		`CREATE TABLE findings (snapshot_id TEXT NOT NULL, fingerprint TEXT NOT NULL, evidence_hash TEXT NOT NULL,
			default_state TEXT NOT NULL, PRIMARY KEY (snapshot_id, fingerprint)) STRICT`,
		`CREATE TABLE suppression_matches (snapshot_id TEXT NOT NULL, fingerprint TEXT NOT NULL) STRICT`,
		`CREATE TABLE fingerprint_aliases (snapshot_id TEXT NOT NULL, fingerprint TEXT NOT NULL,
			ledger_fingerprint TEXT NOT NULL) STRICT`,
	} {
		mustExec(t, conn, q)
	}
	mustExec(t, conn, `ATTACH DATABASE ? AS ledger`, ledgerPath)
	if err := ledger.InstallView(ctx, conn); err != nil {
		t.Fatal(err)
	}
	return conn
}

type effective struct {
	state                string
	reopened, suppressed int
	actor, agentSays     sql.NullString
}

func TestFindingsEffective(t *testing.T) {
	ctx := t.Context()
	db, path := openLedger(t)
	conn := openIndexWithLedger(t, path)
	if err := ledger.InstallView(ctx, conn); err == nil {
		t.Error("a second InstallView on the same connection succeeded")
	}

	mustExec(t, conn, `INSERT INTO snapshots VALUES ('s1', 'repo')`)
	for _, fp := range []string{"newer-companion", "newer-human", "tie", "agent-only", "reopened", "kept", "aliased", "plain"} {
		mustExec(t, conn, `INSERT INTO findings VALUES ('s1', ?, 'e', 'open')`, fp)
	}
	mustExec(t, conn, `INSERT INTO fingerprint_aliases VALUES ('s1', 'aliased', 'old-fp')`)
	mustExec(t, conn, `INSERT INTO suppression_matches VALUES ('s1', 'plain')`)

	insertState(t, db, "newer-companion", "human", "confirmed", "e", 100)
	insertState(t, db, "newer-companion", "companion", "dismissed", "e", 200)
	insertState(t, db, "newer-human", "companion", "dismissed", "e", 200)
	insertState(t, db, "newer-human", "human", "confirmed", "e", 300)
	insertState(t, db, "tie", "human", "confirmed", "e", 100)
	insertState(t, db, "tie", "companion", "historical", "e", 100)
	insertState(t, db, "agent-only", "agent", "dismissed", "e", 500)
	insertState(t, db, "reopened", "human", "dismissed", "old-evidence", 100)
	mustExec(t, db, `INSERT INTO finding_states(repo_id, fingerprint, actor_kind, actor_id, state, evidence_hash,
		reopen_on_change, at, org_id) VALUES ('repo', 'kept', 'human', 'user:local', 'historical', 'old-evidence', 0, 1, 'local')`)
	insertState(t, db, "old-fp", "human", "verified_correct", "e", 100)

	want := map[string]effective{
		"newer-companion": {state: "dismissed", actor: sql.NullString{String: "companion", Valid: true}},
		"newer-human":     {state: "confirmed", actor: sql.NullString{String: "human", Valid: true}},
		"tie":             {state: "confirmed", actor: sql.NullString{String: "human", Valid: true}},
		"agent-only":      {state: "open", agentSays: sql.NullString{String: "dismissed", Valid: true}},
		"reopened":        {state: "open", reopened: 1, actor: sql.NullString{String: "human", Valid: true}},
		"kept":            {state: "historical", actor: sql.NullString{String: "human", Valid: true}},
		"aliased":         {state: "verified_correct", actor: sql.NullString{String: "human", Valid: true}},
		"plain":           {state: "open", suppressed: 1},
	}
	rows, err := conn.QueryContext(ctx, `SELECT fingerprint, state, reopened, state_actor, agent_says_state, suppressed
		FROM findings_effective ORDER BY fingerprint`)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]effective{}
	for rows.Next() {
		var fp string
		var e effective
		if err := rows.Scan(&fp, &e.state, &e.reopened, &e.actor, &e.agentSays, &e.suppressed); err != nil {
			t.Fatal(err)
		}
		if _, dup := got[fp]; dup {
			t.Errorf("%s appears twice in findings_effective", fp)
		}
		got[fp] = e
	}
	if err := errors.Join(rows.Err(), rows.Close()); err != nil {
		t.Fatal(err)
	}
	if len(got) != len(want) {
		t.Errorf("%d rows, want %d", len(got), len(want))
	}
	for fp, w := range want {
		if got[fp] != w {
			t.Errorf("%s: got %+v, want %+v", fp, got[fp], w)
		}
	}
}

// A ledger made by v1 alone (every Mac that ran Plumb before an-05) takes migration 0002 on the next open: its
// repositories stay, the tombstone table appears STRICT and empty, and the schema version moves to 2.
func TestMigrationV2UpgradesAV1Ledger(t *testing.T) {
	ctx := t.Context()
	db, err := infra.Open(ctx, filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := migrate.Apply(ctx, db, ledger.Migrations()[:1], migrate.Options{Clock: clock.Fixed(created), NeverDestructive: true}); err != nil {
		t.Fatal(err)
	}
	mustExec(t, db, `INSERT INTO repositories(id, display_name, root_path, org_id, added_at, quiet_start_until)
		VALUES ('r1', 'notes', '/x/notes', 'o', 1, 2)`)
	applied, err := migrate.Apply(ctx, db, ledger.Migrations()[:2], migrate.Options{Clock: clock.Fixed(created.Add(time.Hour)), NeverDestructive: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 1 || applied[0] != ledger.V2Name {
		t.Fatalf("applied %v, want [%s]", applied, ledger.V2Name)
	}
	if got := meta(t, db, ledger.MetaSchemaVersion); got != "2" {
		t.Errorf("schema_version = %q, want 2", got)
	}
	var n, strict int
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM repositories`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("repositories after 0002: %d rows, %v", n, err)
	}
	if err := db.QueryRowContext(ctx,
		`SELECT strict FROM pragma_table_list WHERE schema = 'main' AND name = 'removed_repositories'`).Scan(&strict); err != nil || strict != 1 {
		t.Fatalf("removed_repositories strict = %d, %v", strict, err)
	}
	if err := db.QueryRowContext(ctx, `SELECT count(*) FROM removed_repositories`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("removed_repositories after 0002: %d rows, %v", n, err)
	}
}
