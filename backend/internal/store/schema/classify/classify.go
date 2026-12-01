// Package classify holds the data classification of stored columns (AM1 §12 S42). Every column of every table is
// tagged with one Class; retention, export, deletion and AI egress rules read the tags, and Check fails on an
// untagged column or a stale tag.
//
// The schema SQL is the spec's, copied verbatim, so tags cannot go inline as SQL comments. They live in a sidecar
// file next to each schema file, <db>.classes (decisions/m2-go-01-classification-sidecar.md):
//
//	# comment lines and blank lines are ignored
//	repositories.id         derived
//	repositories.root_path  user      # a trailing comment after whitespace is allowed too
//
// One "table.column class" per line. Names match the schema's spelling exactly.
package classify

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
)

// Class is the data class of a stored column.
type Class string

// The classes.
const (
	Code        Class = "code"         // source code or content derived from it
	Doc         Class = "doc"          // document text or content derived from it
	User        Class = "user"         // something the user chose or wrote (settings, judgments, notes)
	Telemetry   Class = "telemetry"    // timings, counters and activity about how Plumb is used
	SecretProne Class = "secret_prone" // may hold credentials or tokens (paths into .env, command lines, URLs)
	Derived     Class = "derived"      // ids, hashes, flags and other values computed from the above
)

// Valid reports whether c is a known class.
func (c Class) Valid() bool {
	switch c {
	case Code, Doc, User, Telemetry, SecretProne, Derived:
		return true
	default:
		return false
	}
}

// Column names one column of one table.
type Column struct {
	Table string
	Name  string
}

// String returns "table.column".
func (c Column) String() string { return c.Table + "." + c.Name }

func (c Column) compare(d Column) int {
	return cmp.Or(strings.Compare(c.Table, d.Table), strings.Compare(c.Name, d.Name))
}

// Tags maps each tagged column to its class.
type Tags map[Column]Class

// ErrSyntax reports a malformed sidecar file.
var ErrSyntax = errors.New("classify: bad classes file")

// Parse reads the sidecar file name from fsys.
func Parse(fsys fs.FS, name string) (Tags, error) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		return nil, fmt.Errorf("classify: %w", err)
	}
	tags := Tags{}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for n := 1; sc.Scan(); n++ {
		line := sc.Text()
		if i := strings.Index(line, "#"); i >= 0 {
			line = line[:i]
		}
		fields := strings.Fields(line)
		if len(fields) == 0 {
			continue
		}
		col, err := parseLine(fields)
		if err != nil {
			return nil, fmt.Errorf("%w: %s:%d: %w", ErrSyntax, name, n, err)
		}
		if _, dup := tags[col]; dup {
			return nil, fmt.Errorf("%w: %s:%d: %s is tagged twice", ErrSyntax, name, n, col)
		}
		tags[col] = Class(fields[1])
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("classify: read %s: %w", name, err)
	}
	return tags, nil
}

func parseLine(fields []string) (Column, error) {
	if len(fields) != 2 {
		return Column{}, fmt.Errorf("want \"table.column class\", got %q", strings.Join(fields, " "))
	}
	table, column, ok := strings.Cut(fields[0], ".")
	if !ok || table == "" || column == "" || strings.Contains(column, ".") {
		return Column{}, fmt.Errorf("want table.column, got %q", fields[0])
	}
	if !Class(fields[1]).Valid() {
		return Column{}, fmt.Errorf("unknown class %q", fields[1])
	}
	return Column{Table: table, Name: column}, nil
}

// Mismatch is Check's error: the columns in the database without a tag, and the tags naming no column.
type Mismatch struct {
	Untagged []Column
	Stale    []Column
}

func (m *Mismatch) Error() string {
	var b strings.Builder
	b.WriteString("classify: schema and classes disagree")
	for _, c := range m.Untagged {
		b.WriteString("; untagged column " + c.String())
	}
	for _, c := range m.Stale {
		b.WriteString("; stale tag " + c.String())
	}
	return b.String()
}

// tablesQuery lists the tables a schema stores data in: every table in sqlite_master (virtual tables included)
// except SQLite's own sqlite_* tables and the shadow tables FTS5 keeps for each virtual table.
const tablesQuery = `SELECT m.name FROM sqlite_master AS m
	JOIN pragma_table_list AS l ON l.schema = 'main' AND l.name = m.name
	WHERE m.type = 'table' AND m.name NOT LIKE 'sqlite\_%' ESCAPE '\' AND l.type <> 'shadow'
	ORDER BY m.name`

// Check compares the columns of db's main schema with tags. It returns a *Mismatch naming every untagged column and
// every stale tag (both sorted), or nil when they agree.
func Check(ctx context.Context, db *sql.DB, tags Tags) error {
	tables, err := queryStrings(ctx, db, tablesQuery)
	if err != nil {
		return fmt.Errorf("classify: list tables: %w", err)
	}
	seen := make(map[Column]bool, len(tags))
	m := &Mismatch{}
	for _, table := range tables {
		columns, err := queryStrings(ctx, db, `SELECT name FROM pragma_table_info(?) ORDER BY cid`, table)
		if err != nil {
			return fmt.Errorf("classify: columns of %s: %w", table, err)
		}
		for _, name := range columns {
			col := Column{Table: table, Name: name}
			seen[col] = true
			if _, ok := tags[col]; !ok {
				m.Untagged = append(m.Untagged, col)
			}
		}
	}
	for col := range tags {
		if !seen[col] {
			m.Stale = append(m.Stale, col)
		}
	}
	if len(m.Untagged) == 0 && len(m.Stale) == 0 {
		return nil
	}
	slices.SortFunc(m.Untagged, Column.compare)
	slices.SortFunc(m.Stale, Column.compare)
	return m
}

func queryStrings(ctx context.Context, db *sql.DB, query string, args ...any) (out []string, err error) {
	rows, err := db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, rows.Close()) }()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}
