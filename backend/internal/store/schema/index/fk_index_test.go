package index

import (
	"database/sql"
	"slices"
	"strings"
	"testing"
)

// TestEveryForeignKeyChildIsIndexed is the guard against the quadratic delete of lead-76: with foreign_keys=ON every
// DELETE (or key UPDATE) on a parent row scans the child table in full unless the child's FK columns lead some index
// (or are the rowid primary key). Add an index to a new migration when this fails.
func TestEveryForeignKeyChildIsIndexed(t *testing.T) {
	db := openMigrated(t)
	for _, table := range tableNames(t, db) {
		fks := map[int][]string{} // FK id -> child columns by seq
		parents := map[int]string{}
		rows, err := db.QueryContext(t.Context(), `SELECT id, "from", "table" FROM pragma_foreign_key_list(?) ORDER BY id, seq`, table)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id int
			var from, parent string
			if err := rows.Scan(&id, &from, &parent); err != nil {
				t.Fatal(err)
			}
			fks[id] = append(fks[id], from)
			parents[id] = parent
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
		if len(fks) == 0 {
			continue
		}
		lists := indexColumnLists(t, db, table)
		for id, cols := range fks {
			if !leadsSome(lists, cols) {
				t.Errorf("%s(%s) references %s but no index leads with those columns: deleting a parent row scans %s",
					table, strings.Join(cols, ", "), parents[id], table)
			}
		}
	}
}

// TestDeleteEvidenceDoesNotScanChildren pins the statement that made indexing a large repository quadratic
// (records/index deleteRuleRows): neither the NOT EXISTS probe nor the foreign-key checks may scan a child table.
func TestDeleteEvidenceDoesNotScanChildren(t *testing.T) {
	db := openMigrated(t)
	for _, q := range []string{
		`SELECT 1 FROM finding_evidence f WHERE f.evidence_id = 1`,
		`SELECT 1 FROM relationships WHERE evidence_id = 1`,
		`SELECT 1 FROM claim_evidence WHERE evidence_id = 1`,
		`SELECT 1 FROM alignment_items WHERE evidence_id = 1`,
	} {
		rows, err := db.QueryContext(t.Context(), `EXPLAIN QUERY PLAN `+q)
		if err != nil {
			t.Fatal(err)
		}
		for rows.Next() {
			var id, parent, unused int
			var detail string
			if err := rows.Scan(&id, &parent, &unused, &detail); err != nil {
				t.Fatal(err)
			}
			if strings.HasPrefix(detail, "SCAN ") {
				t.Errorf("%s: plan %q scans a table", q, detail)
			}
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		_ = rows.Close()
	}
}

func tableNames(t *testing.T, db *sql.DB) []string {
	t.Helper()
	rows, err := db.QueryContext(t.Context(), `SELECT name FROM pragma_table_list WHERE schema='main' AND type='table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\'`)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		out = append(out, n)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// indexColumnLists returns the ordered column list of every full (non-partial) index of the table, its primary key
// included. Expression columns are returned as "" so they never match.
func indexColumnLists(t *testing.T, db *sql.DB, table string) [][]string {
	t.Helper()
	var lists [][]string
	cols := func(q string, args ...any) []string {
		rows, err := db.QueryContext(t.Context(), q, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var n sql.NullString
			if err := rows.Scan(&n); err != nil {
				t.Fatal(err)
			}
			out = append(out, n.String)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return out
	}
	idx := cols(`SELECT name FROM pragma_index_list(?) WHERE partial = 0`, table)
	for _, name := range idx {
		lists = append(lists, cols(`SELECT name FROM pragma_index_info(?) ORDER BY seqno`, name))
	}
	// A rowid table's INTEGER PRIMARY KEY is not in index_list; it is the rowid itself.
	if pk := cols(`SELECT name FROM pragma_table_info(?) WHERE pk > 0 ORDER BY pk`, table); len(pk) == 1 {
		lists = append(lists, pk)
	}
	return lists
}

// leadsSome reports whether some index starts with exactly the FK columns (in any order: an equality lookup on all of
// them can use the index).
func leadsSome(lists [][]string, fk []string) bool {
	want := slices.Clone(fk)
	slices.Sort(want)
	for _, l := range lists {
		if len(l) < len(fk) {
			continue
		}
		got := slices.Clone(l[:len(fk)])
		slices.Sort(got)
		if slices.Equal(got, want) {
			return true
		}
	}
	return false
}
