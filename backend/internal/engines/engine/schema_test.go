package engine

import (
	"regexp"
	"slices"
	"strings"
	"testing"

	//plumblint:ignore enginepurity test only: reads the embedded index.sql text to check the column tables against it
	"plumb.app/backend/internal/store/schema/index"
)

// indexSchema is what the tests read from index.sql.
type indexSchema struct {
	columns      map[Column]bool // every column of every table
	headerL2     []string        // the header's "Wholly [L2] tables:" list, as written
	taggedTables []string        // tables whose CREATE line comment starts with [L2]
	taggedCols   []Column        // the column each "-- [L2]" comment belongs to (the last one begun on its line)
	diagnostics  []string        // the header's diagnostic columns
}

var createTable = regexp.MustCompile(`^CREATE TABLE (?:IF NOT EXISTS )?(\w+) \(`)

// laterTables classifies every table a migration after 0001_init creates. Those migrations are checksummed
// (store/migrate), so their SQL carries no [L2] tags and index.sql (0001) never changes: a new table is classified
// here instead. true means wholly [L2], so the table must also be in l2Tables; false means it is not.
var laterTables = map[string]bool{
	"overlay_recomputed":       false, // 0006
	"claim_evidence_inherited": false, // 0007
	"system_graphs":            true,  // 0008 (L2: decisions/sys-map-backend.md)
	"decision_watches":         true,  // 0009 (L2: decisions/dw-01-watches.md)
}

// parseIndexSQL reads the CREATE TABLE statements of every index migration (index.sql is 0001_init): column
// definitions are the top-level, comma-separated parts of each body, table constraints excluded. Tables created
// after 0001 are listed in laterTables, and those classified L2 count as tagged.
func parseIndexSQL(t *testing.T) indexSchema {
	t.Helper()
	migrations := index.Migrations()
	sql := migrations[0].SQL
	s := indexSchema{columns: map[Column]bool{}}

	header, _, ok := strings.Cut(sql, "CREATE TABLE")
	if !ok {
		t.Fatal("index.sql has no CREATE TABLE")
	}
	header = strings.Join(strings.Fields(strings.ReplaceAll(header, "--", " ")), " ")
	_, l2, found := strings.Cut(header, "Wholly [L2] tables: ")
	if !found {
		t.Fatal("index.sql header has no 'Wholly [L2] tables:' list")
	}
	l2, _, _ = strings.Cut(l2, ".")
	for name := range strings.SplitSeq(l2, ",") {
		s.headerL2 = append(s.headerL2, strings.TrimSpace(name))
	}
	_, diag, _ := strings.Cut(header, "diagnostic columns (")
	diag, _, _ = strings.Cut(diag, ")")
	for name := range strings.SplitSeq(diag, ",") {
		s.diagnostics = append(s.diagnostics, strings.TrimSpace(name))
	}

	initTables := map[string]bool{}
	for line := range strings.SplitSeq(sql, "\n") {
		if m := createTable.FindStringSubmatch(line); m != nil {
			initTables[m[1]] = true
		}
	}
	for _, m := range migrations[1:] {
		for line := range strings.SplitSeq(m.SQL, "\n") {
			mm := createTable.FindStringSubmatch(line)
			if mm == nil || initTables[mm[1]] {
				continue
			}
			l2, ok := laterTables[mm[1]]
			if !ok {
				t.Errorf("migration %s creates table %s: classify it in laterTables (and add it to l2Tables "+
					"if it is wholly L2)", m.Name, mm[1])
			}
			if l2 {
				s.taggedTables = append(s.taggedTables, mm[1])
			}
		}
		sql += "\n" + m.SQL
	}

	table, depth := "", 0
	var def strings.Builder
	var lastCol Column
	flush := func() {
		f := strings.Fields(def.String())
		def.Reset()
		if len(f) == 0 || slices.Contains([]string{"PRIMARY", "UNIQUE", "FOREIGN", "CHECK", "CONSTRAINT"}, f[0]) {
			return
		}
		lastCol = Column(table + "." + f[0])
		s.columns[lastCol] = true
	}
	for line := range strings.SplitSeq(sql, "\n") {
		code, comment, _ := strings.Cut(line, "--")
		tagged := strings.HasPrefix(strings.TrimSpace(comment), "[L2]")
		if table == "" {
			m := createTable.FindStringSubmatch(code)
			if m == nil {
				continue
			}
			table, depth, lastCol = m[1], 1, ""
			if tagged {
				s.taggedTables = append(s.taggedTables, table)
			}
			code = code[len(m[0]):]
			tagged = false
		}
		for _, ch := range code {
			switch {
			case ch == '(':
				depth++
				def.WriteRune(ch)
			case ch == ')' && depth == 1:
				flush()
				table, depth = "", 0
			case ch == ')':
				depth--
				def.WriteRune(ch)
			case ch == ',' && depth == 1:
				flush()
			default:
				def.WriteRune(ch)
			}
			if table == "" {
				break
			}
		}
		if tagged {
			// The tag belongs to the last column begun on or before this line: a column still being written
			// (def non-empty) or the last one flushed.
			col := lastCol
			if f := strings.Fields(def.String()); len(f) > 0 && table != "" {
				col = Column(table + "." + f[0])
			}
			s.taggedCols = append(s.taggedCols, col)
		}
	}
	if len(s.columns) < 300 {
		t.Fatalf("parsed only %d columns from index.sql", len(s.columns))
	}
	return s
}

// TestColumnTablesMatchTheSchema checks the column data of columns.go against index.sql: every input column
// exists, is not [L2] and is not diagnostic; the L2 tables are exactly the header's list plus the tables tagged
// [L2]; the L2 columns are exactly the [L2]-tagged columns outside those tables.
func TestColumnTablesMatchTheSchema(t *testing.T) {
	s := parseIndexSQL(t)
	for _, c := range InputColumns().Sorted() {
		if !s.columns[c] {
			t.Errorf("input column %s is not in index.sql", c)
		}
		if IsL2(c) {
			t.Errorf("input column %s is [L2]", c)
		}
		if slices.Contains(s.diagnostics, c.Name()) {
			t.Errorf("input column %s is a diagnostic column", c)
		}
	}
	if len(s.diagnostics) != 5 {
		t.Errorf("diagnostic columns %v: the header changed", s.diagnostics)
	}

	tables := map[string]bool{}
	for c := range s.columns {
		tables[c.Table()] = true
	}
	var wantTables []string
	for _, h := range s.headerL2 {
		name, except, hasExcept := strings.Cut(h, " (except ")
		if hasExcept {
			col := Column(name + "." + strings.TrimSuffix(except, ")"))
			if !slices.Contains(l1ColumnsOfL2Tables[:], col) || !s.columns[col] {
				t.Errorf("header exception %q is not in l1ColumnsOfL2Tables or the schema", h)
			}
		}
		wantTables = append(wantTables, name)
	}
	wantTables = append(wantTables, s.taggedTables...)
	slices.Sort(wantTables)
	wantTables = slices.Compact(wantTables)
	if got := slices.Sorted(slices.Values(l2Tables[:])); !slices.Equal(got, wantTables) {
		t.Errorf("l2Tables\n got %v\nwant %v", got, wantTables)
	}
	for _, tb := range wantTables {
		if !tables[tb] {
			t.Errorf("L2 table %s is not in index.sql", tb)
		}
	}
	if len(l1ColumnsOfL2Tables) != 1 {
		t.Errorf("l1ColumnsOfL2Tables %v: the header lists one exception", l1ColumnsOfL2Tables)
	}

	var wantCols []Column
	for _, c := range s.taggedCols {
		if !slices.Contains(l2Tables[:], c.Table()) {
			wantCols = append(wantCols, c)
		}
	}
	slices.Sort(wantCols)
	if got := slices.Sorted(slices.Values(l2Columns[:])); !slices.Equal(got, wantCols) {
		t.Errorf("l2Columns\n got %v\nwant %v", got, wantCols)
	}
	for _, c := range l2Columns {
		if !s.columns[c] || !IsL2(c) {
			t.Errorf("L2 column %s: in schema %v, IsL2 %v", c, s.columns[c], IsL2(c))
		}
	}
	if IsL2("doc_scores.completion") || !IsL2("doc_scores.as_of") || !IsL2("findings.fingerprint") ||
		IsL2("snapshot_documents.lifecycle_base") {
		t.Error("IsL2 disagrees with the header")
	}
}
