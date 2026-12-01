package engine

import (
	"errors"
	"slices"
	"strings"
	"testing"

	//plumblint:ignore enginepurity test only: reads the embedded migrations to check every table is classified
	"plumb.app/backend/internal/store/schema/index"
)

// A new table made by an index migration must be classified (laterTables here, and l2Tables in columns.go when it
// is wholly [L2]). Two incidents came from forgetting: decision_watches (lead-157) was refused by the catalogue
// check and every index run failed, and migrations after 0001 cannot carry [L2] tags (they are checksummed).
func TestEveryMigrationTableIsClassified(t *testing.T) {
	migrations := index.Migrations()
	created := map[string]string{} // table -> migration
	for _, m := range migrations[1:] {
		for line := range strings.SplitSeq(m.SQL, "\n") {
			if mm := createTable.FindStringSubmatch(line); mm != nil {
				created[mm[1]] = m.Name
			}
		}
	}
	for table, mig := range created {
		isL2, classified := laterTables[table]
		if !classified {
			t.Errorf("migration %s creates %s but laterTables does not classify it", mig, table)
			continue
		}
		if isL2 && !slices.Contains(l2Tables[:], table) {
			t.Errorf("%s (migration %s) is classified L2 in laterTables but is missing from l2Tables in columns.go: "+
				"an L2 engine writing it would be refused as writing an L1 column", table, mig)
		}
		if !isL2 && slices.Contains(l2Tables[:], table) {
			t.Errorf("%s (migration %s) is in l2Tables but laterTables says it is not L2", table, mig)
		}
	}
	// A stale entry would hide a typo: every classified table must really exist.
	for table := range laterTables {
		if _, ok := created[table]; !ok {
			t.Errorf("laterTables lists %s, which no migration after 0001 creates", table)
		}
	}
}

// Every table in l2Tables exists in the schema, and none appears twice.
func TestL2TablesExistAndAreUnique(t *testing.T) {
	s := parseIndexSQL(t)
	tables := map[string]bool{}
	for c := range s.columns {
		tables[c.Table()] = true
	}
	seen := map[string]bool{}
	for _, tb := range l2Tables {
		if !tables[tb] {
			t.Errorf("l2Tables lists %s, which is not in the schema", tb)
		}
		if seen[tb] {
			t.Errorf("l2Tables lists %s twice", tb)
		}
		seen[tb] = true
	}
}

// The failure a missing registration causes: an L2 engine that writes a table l2Tables does not list is refused,
// and listing it fixes that. This is the check that stopped every index run in lead-157.
func TestL2EngineWritingUnregisteredTableIsRefused(t *testing.T) {
	mk := func(table string) []Spec {
		return []Spec{{
			Name: "newthing", Version: 1, Pack: PackCore, Layer: L2,
			Reads:  cols("snapshot_documents.path"),
			Writes: cols(table + ".value"),
		}}
	}
	inputs := NewColumnSet(cols("snapshot_documents.path")...)
	_, err := Validate(mk("brand_new_table"), inputs)
	if !errors.Is(err, ErrLayer) || !strings.Contains(err.Error(), "brand_new_table.value") {
		t.Fatalf("an L2 engine writing an unregistered table: err = %v, want ErrLayer naming the column", err)
	}
	for _, registered := range []string{"system_graphs", "decision_watches"} {
		if _, err := Validate(mk(registered), inputs); err != nil {
			t.Errorf("an L2 engine writing %s: %v", registered, err)
		}
	}
}
