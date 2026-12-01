package ledgerio_test

import (
	"bytes"
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/ledgerio"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recledger "plumb.app/backend/internal/store/records/ledger"
	schema "plumb.app/backend/internal/store/schema/ledger"
	"plumb.app/backend/internal/store/storetest"
)

type mac struct {
	db  *infra.DB
	led *recledger.Ledger
	src ids.Source
}

func openMac(t *testing.T) *mac {
	t.Helper()
	clk := storetest.NewClock(storetest.Epoch)
	db, err := infra.OpenDB(t.Context(), filepath.Join(t.TempDir(), "ledger.sqlite"), infra.KindLedger,
		infra.OpenOptions{Clock: clk, Migrator: schema.Migrate, Lane: infra.LaneOptions{Window: time.Millisecond}})
	storetest.NoErr(t, err, "OpenDB")
	t.Cleanup(func() { storetest.NoErr(t, db.Close(), "Close") })
	led, err := recledger.New(db)
	storetest.NoErr(t, err, "New")
	return &mac{db: db, led: led, src: ids.NewV7(clk, rand.Reader)}
}

func (m *mac) addRepo(t *testing.T, root string, locator []byte) repo.RepoID {
	t.Helper()
	id := m.src.New()
	r := &store.Repository{
		ID: id, DisplayName: filepath.Base(root), RootPath: root, AddedAt: storetest.Epoch,
		QuietStartUntil: storetest.Epoch.Add(7 * 24 * time.Hour),
	}
	if locator != nil {
		r.Locator = repo.Locator{Kind: repo.LocatorBookmark, Data: locator}
	}
	storetest.NoErr(t, m.led.Update(t.Context(), actor.LocalOwner(), func(tx store.LedgerTx) error {
		return tx.InsertRepository(r)
	}), "InsertRepository")
	return id
}

func (m *mac) exec(t *testing.T, stmts ...string) {
	t.Helper()
	storetest.NoErr(t, m.db.Update(t.Context(), func(tx *infra.Tx) error {
		for _, s := range stmts {
			if _, err := tx.Exec(s); err != nil {
				return errors.Join(err, errors.New(s))
			}
		}
		return nil
	}), "exec")
}

func (m *mac) count(t *testing.T, q string) int {
	t.Helper()
	var n int
	storetest.NoErr(t, m.db.Readers().QueryRowContext(t.Context(), q).Scan(&n), q)
	return n
}

// seed writes one row (two for anchors) of every human-judgment table for the repository, plus rows that are not
// judgments and must not travel (a proposal, a gate result, a machine alias).
func (m *mac) seed(t *testing.T, id repo.RepoID, salt string) {
	t.Helper()
	r := "'" + id.String() + "'"
	v1, v2 := "'v1"+salt+"'", "'v2"+salt+"'"
	m.exec(t,
		`INSERT INTO doc_anchors VALUES (`+r+`, 'd_doc1', 'docs/ARCHITECTURE.md', 'oid1', 'sha1', x'000102030405060708090a0b0c0d0e0f000102030405060708090a0b0c0d0e0f000102030405060708090a0b0c0d0e0f000102030405060708090a0b0c0d0e0f', 1000)`,
		`INSERT INTO doc_anchors VALUES (`+r+`, 'd_doc1', 'docs/ARCH.md', 'oid0', 'sha0', x'00', 900)`,
		`INSERT INTO doc_aliases VALUES (`+r+`, 'd_old', 'd_doc1', 'user_reattach', 'user', 1100, 'local', 'user:local')`,
		`INSERT INTO doc_aliases VALUES (`+r+`, 'd_auto', 'd_doc1', 'squash_merge', 'exact', 1100, 'local', NULL)`,
		`INSERT INTO finding_states VALUES (`+r+`, 'fp1', 'human', 'user:local', 'dismissed', 'fine "as is"', 'ev1', 1, 0, 2000, 'local')`,
		`INSERT INTO finding_state_history(repo_id, fingerprint, from_state, to_state, reason, actor_kind, actor_id, at, org_id)
			VALUES (`+r+`, 'fp1', NULL, 'dismissed', 'fine', 'human', 'user:local', 2000, 'local')`,
		`INSERT INTO suppressions VALUES ('s`+salt+`', `+r+`, 'links.broken', NULL, 'd_doc1', 'notes/**', NULL, 'drafts', 'human', 2100, NULL, 'local', 'user:local')`,
		`INSERT INTO doc_overrides VALUES (`+r+`, 'd_doc1', NULL, NULL, 'source_of_truth', NULL, NULL, 'the one', 'human', 'user:local', 2200, 'local')`,
		`INSERT INTO subsystem_overrides VALUES ('so`+salt+`', `+r+`, 'rename', 'engine', 'Engine Trim', 'human', 'user:local', 2300, 'local')`,
		`INSERT INTO verifications VALUES (`+v1+`, `+r+`, 'd_doc1', NULL, NULL, 'c1', 'oid1', 0, 'human_review', 'judged', 'human', 'user:local', NULL, 2400, NULL, NULL, 'local')`,
		`INSERT INTO verifications VALUES (`+v2+`, `+r+`, 'd_doc1', NULL, NULL, 'c2', 'oid1', 0, 'human_review', 'judged', 'human', 'user:local', 'again', 2500, NULL, NULL, 'local')`,
		// v1 was written first and later superseded by v2, so an export lists v1 (pointing at v2) before v2.
		`UPDATE verifications SET superseded_by = `+v2+` WHERE id = `+v1,
		`INSERT INTO verification_dependencies VALUES (`+v2+`, 0, 'file', 'src/main.go', NULL, NULL, NULL, 'blob1', NULL, NULL, NULL, 'exact')`,
		`INSERT INTO verification_dependencies VALUES (`+v2+`, 1, 'literal', NULL, NULL, '10 Hz', NULL, NULL, NULL, NULL, NULL, 'exact')`,
		`INSERT INTO directive_confirmations VALUES (`+r+`, 'dir1', 2600, 'still true', 'local', 'user:local')`,
		`INSERT INTO decision_tripwires VALUES ('tw`+salt+`', `+r+`, 'dec1', 'keyword', 'subscribe(', 1, 2700, 'local', 'user:local')`,
		`INSERT INTO refutations VALUES ('rf`+salt+`', `+r+`, 'binnacle', 'uses', 'STM32', 'pk', 'sk', 'not identity', NULL, NULL, 'd_doc1', 'manual', 'human', 'user:local', 2800, NULL, 'local')`,
		`INSERT INTO attention_marks VALUES (`+r+`, 'item1', 'snoozed', 9999, NULL, NULL, 'human', 'user:local', 2900)`,
		`INSERT INTO inbox_marks VALUES (`+r+`, 'd_doc2', 'oid9', 3000, 'user:local')`,
		`INSERT INTO accepted_registrations VALUES (`+r+`, 'dec1', 'p1', 'accepted', 'user:local', 3100, 'local')`,
		`INSERT INTO alignment_marks VALUES (`+r+`, 'al1', 'on purpose', 'ev', 'human', 'user:local', 3200, NULL, 'local')`,
		`INSERT INTO proposals(id, repo_id, kind, payload, payload_sha256, status, created_at, org_id)
			VALUES ('pr`+salt+`', `+r+`, 'change', '{}', 'x', 'pending', 1, 'local')`,
		`INSERT INTO gate_results(repo_id, at, status, source_changed, docs_changed, impacted_docs) VALUES (`+r+`, 1, 'pass', 0, 0, '[]')`,
	)
}

// seededRows is how many judgment rows seed writes.
const seededRows = 19

func export(t *testing.T, m *mac) string {
	t.Helper()
	var buf bytes.Buffer
	st, err := ledgerio.Export(t.Context(), &buf, m.led, "plumbd test", storetest.Epoch)
	storetest.NoErr(t, err, "Export")
	if st.Bytes != int64(buf.Len()) {
		t.Fatalf("Export said %d bytes, wrote %d", st.Bytes, buf.Len())
	}
	return buf.String()
}

func importInto(t *testing.T, m *mac, file string, opt ledgerio.Options) ledgerio.Result {
	t.Helper()
	res, err := ledgerio.Import(t.Context(), strings.NewReader(file), m.led, actor.LocalOwner(), opt)
	storetest.NoErr(t, err, "Import")
	return res
}

// rowsOf returns the export's row objects of one repository (its "repo" object removed), sorted, with the
// repository id replaced by REPO so two ledgers compare.
func rowsOf(t *testing.T, file, root string, id repo.RepoID) []string {
	t.Helper()
	var out []string
	for i, ln := range strings.Split(strings.TrimSpace(file), "\n") {
		if i == 0 {
			continue
		}
		if !strings.Contains(ln, `"root_path":"`+root+`"`) {
			continue
		}
		kind, _, _ := strings.Cut(ln, `,"repo"`)
		_, row, _ := strings.Cut(ln, `"row":`)
		out = append(out, strings.ReplaceAll(kind+row, id.String(), "REPO"))
	}
	slices.Sort(out)
	return out
}

func TestLedgerExportImportEveryKind(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	a := old.addRepo(t, "/Users/you/code/boat", []byte("bookmark-old-mac"))
	b := old.addRepo(t, "/Users/you/code/prototype", nil)
	old.seed(t, a, "a")
	old.seed(t, b, "b")
	file := export(t, old)

	lines := strings.Split(strings.TrimSpace(file), "\n")
	if !strings.HasPrefix(lines[0], `{"format":"plumb.ledger","version":1,"generated_by":"plumbd test","exported_at":"2026-11-25T09:00:00Z"}`) {
		t.Fatalf("header = %s", lines[0])
	}
	if got := len(lines) - 1; got != 2*seededRows {
		t.Fatalf("export has %d rows, want %d (the machine alias, proposal and gate result stay home)", got, 2*seededRows)
	}
	kinds := map[string]bool{}
	for _, ln := range lines[1:] {
		kinds[ln[len(`{"kind":"`):strings.Index(ln, `","repo"`)]] = true
	}
	for _, tb := range recledger.PortableTables() {
		if !kinds[tb.Name] {
			t.Errorf("no %s row in the export", tb.Name)
		}
	}

	fresh := openMac(t)
	na := fresh.addRepo(t, "/Users/you/code/boat", []byte("bookmark-new-mac"))
	res := importInto(t, fresh, file, ledgerio.Options{})
	if res.Imported != seededRows || res.Unchanged != 0 || len(res.Conflicts) != 0 {
		t.Fatalf("import = %+v, want %d imported", res, seededRows)
	}
	if !slices.Equal(res.UnmatchedRepos, []string{"/Users/you/code/prototype"}) {
		t.Errorf("unmatched = %v, want the prototype folder listed", res.UnmatchedRepos)
	}
	if !slices.Equal(res.Changed, []string{na.String()}) {
		t.Errorf("changed = %v", res.Changed)
	}
	if got, want := rowsOf(t, export(t, fresh), "/Users/you/code/boat", na), rowsOf(t, file, "/Users/you/code/boat", a); !slices.Equal(got, want) {
		t.Errorf("rows after import differ:\n got %v\nwant %v", got, want)
	}
	if n := fresh.count(t, `SELECT count(*) FROM change_feed WHERE entity_kind = 'doc_override' AND repo_id = '`+na.String()+`'`); n != 1 {
		t.Errorf("doc_override feed rows = %d, want 1 (every import write appends to the feed)", n)
	}
}

func TestLedgerImportTwiceIsIdempotent(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	old.seed(t, old.addRepo(t, "/r/boat", nil), "a")
	file := export(t, old)
	fresh := openMac(t)
	fresh.addRepo(t, "/r/boat", nil)
	importInto(t, fresh, file, ledgerio.Options{})
	before := export(t, fresh)
	feed := fresh.count(t, `SELECT count(*) FROM change_feed`)
	res := importInto(t, fresh, file, ledgerio.Options{})
	if res.Imported != 0 || res.Unchanged != seededRows || len(res.Conflicts) != 0 || len(res.Changed) != 0 {
		t.Fatalf("second import = %+v, want everything unchanged", res)
	}
	if export(t, fresh) != before {
		t.Error("the second import changed the ledger")
	}
	if got := fresh.count(t, `SELECT count(*) FROM change_feed`); got != feed {
		t.Errorf("change feed grew by %d rows on a no-op import", got-feed)
	}
	// Importing a Mac's own export into itself changes nothing either (matched by locator and path).
	if res := importInto(t, old, file, ledgerio.Options{}); res.Imported != 0 || res.Unchanged != seededRows {
		t.Errorf("self import = %+v", res)
	}
}

func TestLedgerImportConflictKeepsNewer(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	a := old.addRepo(t, "/r/boat", nil)
	old.seed(t, a, "a")
	// On the old Mac the finding was later reopened (newer than the new Mac's copy below).
	old.exec(t, `UPDATE finding_states SET state = 'confirmed', at = 5000 WHERE fingerprint = 'fp1'`)
	file := export(t, old)

	fresh := openMac(t)
	n := fresh.addRepo(t, "/r/boat", nil)
	fresh.seed(t, n, "a")
	// On the new Mac the document's pin was changed after the export was made.
	fresh.exec(t, `UPDATE doc_overrides SET authority_pin = 'historical', at = 1795000000000 WHERE doc_id = 'd_doc1'`)
	res := importInto(t, fresh, file, ledgerio.Options{})
	if len(res.Conflicts) != 2 {
		t.Fatalf("conflicts = %+v, want the override and the finding state", res.Conflicts)
	}
	byKind := map[string]ledgerio.Conflict{}
	for _, c := range res.Conflicts {
		byKind[c.Kind] = c
	}
	o := byKind["doc_overrides"]
	if o.KeptImported || o.DocPath != "docs/ARCHITECTURE.md" || !strings.Contains(o.Reason, "This Mac's judgment is newer") {
		t.Errorf("override conflict = %+v, want this Mac's kept, named by its latest anchor", o)
	}
	f := byKind["finding_states"]
	if !f.KeptImported || !strings.Contains(f.Reason, "file's judgment is newer") {
		t.Errorf("finding conflict = %+v, want the file's kept", f)
	}
	if res.Imported != 1 || res.Unchanged != seededRows-2 {
		t.Errorf("import = %+v, want 1 imported (the newer finding state) and the rest unchanged", res)
	}
	if got := fresh.count(t, `SELECT count(*) FROM finding_states WHERE state = 'confirmed' AND at = 5000`); got != 1 {
		t.Error("the file's newer finding state was not written")
	}
	if got := fresh.count(t, `SELECT count(*) FROM doc_overrides WHERE authority_pin = 'historical'`); got != 1 {
		t.Error("this Mac's newer override was replaced")
	}
}

func TestLedgerImportSameTimeKeepsMoreDetail(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	old.seed(t, old.addRepo(t, "/r/boat", nil), "a")
	file := export(t, old)
	fresh := openMac(t)
	fresh.seed(t, fresh.addRepo(t, "/r/boat", nil), "a")
	// This Mac never saw v1 superseded by v2: the file's copy of v1 has superseded_by filled in.
	fresh.exec(t, `UPDATE verifications SET superseded_by = NULL WHERE id = 'v1a'`)
	res := importInto(t, fresh, file, ledgerio.Options{})
	if len(res.Conflicts) != 1 || !res.Conflicts[0].KeptImported || res.Conflicts[0].Kind != "verifications" {
		t.Fatalf("conflicts = %+v, want the verification with more detail imported", res.Conflicts)
	}
	if got := fresh.count(t, `SELECT count(*) FROM verifications WHERE id = 'v1a' AND superseded_by = 'v2a'`); got != 1 {
		t.Error("v1 is not superseded after the import")
	}
}

func TestLedgerImportDryRunWritesNothing(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	old.seed(t, old.addRepo(t, "/r/boat", nil), "a")
	file := export(t, old)
	fresh := openMac(t)
	fresh.addRepo(t, "/r/boat", nil)
	feed := fresh.count(t, `SELECT count(*) FROM change_feed`)
	empty := export(t, fresh)
	res := importInto(t, fresh, file, ledgerio.Options{DryRun: true})
	if res.Imported != seededRows {
		t.Errorf("dry run = %+v, want it to report %d to import", res, seededRows)
	}
	if export(t, fresh) != empty || fresh.count(t, `SELECT count(*) FROM change_feed`) != feed {
		t.Error("the dry run wrote to the ledger")
	}
	if real := importInto(t, fresh, file, ledgerio.Options{}); real.Imported != res.Imported {
		t.Errorf("real import = %+v, dry run said %+v", real, res)
	}
}

func TestLedgerImportMatchesLocatorThenPath(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	a := old.addRepo(t, "/Volumes/Old/boat", []byte("same-bookmark"))
	old.seed(t, a, "a")
	b := old.addRepo(t, "/r/engine", nil)
	old.seed(t, b, "b")
	file := export(t, old)

	fresh := openMac(t)
	moved := fresh.addRepo(t, "/Users/you/boat", []byte("same-bookmark")) // moved folder, same locator
	decoy := fresh.addRepo(t, "/Volumes/Old/boat", []byte("other"))       // the old path, another folder now
	engine := fresh.addRepo(t, "/r/engine", nil)
	res := importInto(t, fresh, file, ledgerio.Options{})
	if len(res.UnmatchedRepos) != 0 {
		t.Errorf("unmatched = %v", res.UnmatchedRepos)
	}
	for id, want := range map[repo.RepoID]int{moved: 1, decoy: 0, engine: 1} {
		if got := fresh.count(t, `SELECT count(*) FROM doc_overrides WHERE repo_id = '`+id.String()+`'`); got != want {
			t.Errorf("repo %s has %d overrides, want %d", id, got, want)
		}
	}
}

func TestLedgerImportWaitingAndUnknownDocs(t *testing.T) {
	t.Parallel()
	old := openMac(t)
	old.seed(t, old.addRepo(t, "/r/boat", nil), "a")
	file := export(t, old)
	fresh := openMac(t)
	fresh.addRepo(t, "/r/boat", nil)
	asked := 0
	res := importInto(t, fresh, file, ledgerio.Options{Known: func(_, doc string) bool { asked++; return doc == "d_doc2" }})
	// d_doc1 is not in the index: the suppression, override, two verifications and refutation about it wait; the
	// inbox mark on d_doc2 does not. Every row is still written.
	if res.Waiting != 5 || res.Imported != seededRows {
		t.Errorf("import = %+v, want 5 waiting and all %d rows written", res, seededRows)
	}
	if asked != 2 {
		t.Errorf("Known asked %d times, want once per document", asked)
	}
}

func TestLedgerImportRefusesNonExports(t *testing.T) {
	t.Parallel()
	m := openMac(t)
	m.addRepo(t, "/r/boat", nil)
	for name, file := range map[string]string{
		"empty":     "",
		"not json":  "hello\n",
		"no header": `{"kind":"doc_overrides","repo":{"root_path":"/r/boat"},"row":{}}` + "\n",
		"newer":     `{"format":"plumb.ledger","version":2}` + "\n",
		"bad kind":  `{"format":"plumb.ledger","version":1}` + "\n" + `{"kind":"api_clients","repo":{"root_path":"/r/boat"},"row":{}}` + "\n",
		"bad int":   `{"format":"plumb.ledger","version":1}` + "\n" + `{"kind":"inbox_marks","repo":{"root_path":"/r/boat"},"row":{"at":"x"}}` + "\n",
		"bad row":   `{"format":"plumb.ledger","version":1}` + "\n" + `{"kind":"inbox_marks","repo":{"root_path":"/r/boat"},"row":{"doc_id":"d"}}` + "\n",
	} {
		_, err := ledgerio.Import(t.Context(), strings.NewReader(file), m.led, actor.LocalOwner(), ledgerio.Options{})
		if !errors.Is(err, ledgerio.ErrNotAnExport) {
			t.Errorf("%s: err = %v, want ErrNotAnExport", name, err)
		}
	}
	if n := m.count(t, `SELECT count(*) FROM inbox_marks`); n != 0 {
		t.Errorf("a refused import wrote %d rows", n)
	}
}

func TestLedgerExportFileAtomicAndRefusesExisting(t *testing.T) {
	t.Parallel()
	m := openMac(t)
	m.seed(t, m.addRepo(t, "/r/boat", nil), "a")
	dir := t.TempDir()
	path := filepath.Join(dir, "judgments.jsonl")
	st, err := ledgerio.ExportFile(t.Context(), path, false, m.led, "plumbd test", storetest.Epoch)
	storetest.NoErr(t, err, "ExportFile")
	data, err := os.ReadFile(path) //nolint:gosec // G304: a file in t.TempDir()
	storetest.NoErr(t, err, "ReadFile")
	if st.Rows != seededRows || st.Repos != 1 || st.Bytes != int64(len(data)) || string(data) != export(t, m) {
		t.Errorf("stats = %+v for %d bytes", st, len(data))
	}
	if _, err := ledgerio.ExportFile(t.Context(), path, false, m.led, "x", storetest.Epoch); !errors.Is(err, ledgerio.ErrFileExists) {
		t.Errorf("second export without overwrite: err = %v, want ErrFileExists", err)
	}
	if _, err := ledgerio.ExportFile(t.Context(), path, true, m.led, "again", storetest.Epoch); err != nil {
		t.Errorf("overwrite: %v", err)
	}
	if data, _ := os.ReadFile(path); !bytes.Contains(data, []byte(`"generated_by":"again"`)) { //nolint:gosec // G304: a file in t.TempDir()
		t.Error("overwrite did not replace the file")
	}
	ents, _ := os.ReadDir(dir)
	if len(ents) != 1 {
		t.Errorf("folder holds %d entries, want only the export (no temporary file left)", len(ents))
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v, want owner-only", info.Mode().Perm())
	}
	for _, bad := range []string{"relative.jsonl", filepath.Join(dir, "missing", "x.jsonl")} {
		if _, err := ledgerio.ExportFile(t.Context(), bad, false, m.led, "x", storetest.Epoch); !errors.Is(err, ledgerio.ErrBadPath) {
			t.Errorf("%s: err = %v, want ErrBadPath", bad, err)
		}
	}
	// And the file imports.
	fresh := openMac(t)
	fresh.addRepo(t, "/r/boat", nil)
	res, err := ledgerio.ImportFile(t.Context(), path, fresh.led, actor.LocalOwner(), ledgerio.Options{})
	if err != nil || res.Imported != seededRows {
		t.Errorf("ImportFile = %+v, %v", res, err)
	}
	if _, err := ledgerio.ImportFile(t.Context(), filepath.Join(dir, "none.jsonl"), fresh.led, actor.LocalOwner(), ledgerio.Options{}); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing file: err = %v, want os.ErrNotExist", err)
	}
}
