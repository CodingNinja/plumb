// Package ledgerio moves a person's judgments between Macs (an-03, APP_DESIGN §9.1 and Settings › Annotations):
// Export writes every human-judgment row of the ledger as JSON Lines, Import reads such a file into this Mac's
// ledger.
//
// The file: the first line is the header {format: "plumb.ledger", version: 1, generated_by, exported_at}; every
// later line is one row, {kind: <ledger table>, repo: {root_path, locator}, row: {<column>: <value>}}. Integers are
// JSON numbers, text is a string, a BLOB (an anchor's MinHash signature, a repository locator) is base64, NULL is
// null.
//
// Import maps each repository by its locator, then by its root path, to the repository registered here (rows of a
// repository that is not added here are not imported, and its folder is listed), rewrites repo_id and org_id to
// this Mac's, and writes every row in one transaction. Where both hold a row with the same key but different
// content, the newer judgment (by its own time columns) is kept, and the pair is listed. Rows about a document the
// index does not hold stay in the ledger: the reattach engine (engines/reattach) attaches them through their
// anchors on the next L2 pass, so nothing here re-attaches documents.
package ledgerio

import (
	"bufio"
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"time"

	"plumb.app/backend/internal/core/actor"
	"plumb.app/backend/internal/store"
	recledger "plumb.app/backend/internal/store/records/ledger"
)

// Format and Version identify an export.
const (
	Format  = "plumb.ledger"
	Version = 1
)

// maxLine bounds one line of an export (a row with a long note is a few KiB; a bookmark locator about one).
const maxLine = 16 << 20

// Errors; test with errors.Is.
var (
	// ErrFileExists means Export was asked to write over an existing file without overwrite.
	ErrFileExists = errors.New("ledgerio: the file already exists")
	// ErrNotAnExport means the file is not a ledger export this Plumb can read (the error says why and where).
	ErrNotAnExport = errors.New("ledgerio: not a ledger export")
	// ErrBadPath means the path is not absolute, or its folder does not exist.
	ErrBadPath = errors.New("ledgerio: bad path")
)

// Store is the ledger Export and Import work on (*recledger.Ledger and the daemon's Judgments implement it).
type Store interface {
	ExportPortable(ctx context.Context, fn func(t *recledger.PortableTable, r *recledger.PortableRepo, row recledger.PortableRow) error) error
	ImportPortable(ctx context.Context, who actor.Actor, dryRun bool, fn func(recledger.PortableTx) error) error
	Repositories(ctx context.Context, page store.Page) ([]store.Repository, store.Cursor, error)
}

// Header is the first line of an export.
type Header struct {
	Format      string    `json:"format"`
	Version     int       `json:"version"`
	GeneratedBy string    `json:"generated_by"`
	ExportedAt  time.Time `json:"exported_at"`
}

type fileRepo struct {
	RootPath string `json:"root_path"`
	Locator  string `json:"locator,omitzero"` // base64
}

type fileLine struct {
	Kind string                    `json:"kind"`
	Repo fileRepo                  `json:"repo"`
	Row  map[string]jsontext.Value `json:"row"`
}

// ExportStats says what Export wrote.
type ExportStats struct {
	Bytes, Rows, Repos int64
}

type countingWriter struct {
	w io.Writer
	n int64
}

func (c *countingWriter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

// Export writes the ledger's judgment rows to w as JSON Lines. generatedBy names the writer (for example
// "plumbd 1.0"); at is the export time.
func Export(ctx context.Context, w io.Writer, s Store, generatedBy string, at time.Time) (ExportStats, error) {
	cw := &countingWriter{w: w}
	bw := bufio.NewWriter(cw)
	head, err := json.Marshal(Header{Format: Format, Version: Version, GeneratedBy: generatedBy, ExportedAt: at.UTC()})
	if err != nil {
		return ExportStats{}, err
	}
	if _, err := bw.Write(append(head, '\n')); err != nil {
		return ExportStats{}, fmt.Errorf("ledgerio: export: %w", err)
	}
	var st ExportStats
	repos := map[string]bool{}
	var buf bytes.Buffer
	err = s.ExportPortable(ctx, func(t *recledger.PortableTable, r *recledger.PortableRepo, row recledger.PortableRow) error {
		buf.Reset()
		if err := encodeLine(&buf, t, r, row); err != nil {
			return err
		}
		if _, err := bw.Write(buf.Bytes()); err != nil {
			return err
		}
		st.Rows++
		repos[r.ID] = true
		return nil
	})
	if err != nil {
		return ExportStats{}, fmt.Errorf("ledgerio: export: %w", err)
	}
	if err := bw.Flush(); err != nil {
		return ExportStats{}, fmt.Errorf("ledgerio: export: %w", err)
	}
	st.Repos, st.Bytes = int64(len(repos)), cw.n
	return st, nil
}

// encodeLine writes one row line with its columns in table order, so an export is byte-stable.
func encodeLine(buf *bytes.Buffer, t *recledger.PortableTable, r *recledger.PortableRepo, row recledger.PortableRow) error {
	enc := jsontext.NewEncoder(buf)
	tok := func(ts ...jsontext.Token) error {
		for _, x := range ts {
			if err := enc.WriteToken(x); err != nil {
				return err
			}
		}
		return nil
	}
	if err := tok(jsontext.BeginObject, jsontext.String("kind"), jsontext.String(t.Name),
		jsontext.String("repo"), jsontext.BeginObject, jsontext.String("root_path"), jsontext.String(r.RootPath)); err != nil {
		return err
	}
	if len(r.Locator) > 0 {
		if err := tok(jsontext.String("locator"), jsontext.String(base64.StdEncoding.EncodeToString(r.Locator))); err != nil {
			return err
		}
	}
	if err := tok(jsontext.EndObject, jsontext.String("row"), jsontext.BeginObject); err != nil {
		return err
	}
	for _, c := range t.Cols {
		var v jsontext.Token
		switch x := row[c.Name].(type) {
		case nil:
			v = jsontext.Null
		case int64:
			v = jsontext.Int(x)
		case string:
			v = jsontext.String(x)
		case []byte:
			v = jsontext.String(base64.StdEncoding.EncodeToString(x))
		default:
			return fmt.Errorf("%s.%s: unexpected value %T", t.Name, c.Name, x)
		}
		if err := tok(jsontext.String(c.Name), v); err != nil {
			return err
		}
	}
	return tok(jsontext.EndObject, jsontext.EndObject) // the encoder ends each top-level value with a newline
}

// ExportFile writes the export to path atomically: into a temporary file in the same folder, then moved into
// place. It refuses an existing file with ErrFileExists unless overwrite. The file is readable by its owner only.
func ExportFile(ctx context.Context, path string, overwrite bool, s Store, generatedBy string, at time.Time) (st ExportStats, err error) {
	if !filepath.IsAbs(path) {
		return st, fmt.Errorf("%w: %q is not an absolute path", ErrBadPath, path)
	}
	dir := filepath.Dir(path)
	if info, serr := os.Stat(dir); serr != nil || !info.IsDir() {
		return st, fmt.Errorf("%w: the folder %s does not exist", ErrBadPath, dir)
	}
	if _, serr := os.Lstat(path); serr == nil && !overwrite {
		return st, fmt.Errorf("%w: %s", ErrFileExists, path)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return st, fmt.Errorf("ledgerio: export: %w", err)
	}
	defer func() {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name()) // after a rename it is gone, after a link it is a second name: not ours to keep
	}()
	if st, err = Export(ctx, tmp, s, generatedBy, at); err != nil {
		return ExportStats{}, err
	}
	if err := errors.Join(tmp.Sync(), tmp.Close()); err != nil {
		return ExportStats{}, fmt.Errorf("ledgerio: export: %w", err)
	}
	if overwrite {
		err = os.Rename(tmp.Name(), path)
	} else if err = os.Link(tmp.Name(), path); errors.Is(err, os.ErrExist) {
		return ExportStats{}, fmt.Errorf("%w: %s", ErrFileExists, path) // made while we wrote
	}
	if err != nil {
		return ExportStats{}, fmt.Errorf("ledgerio: export: %w", err)
	}
	return st, nil
}

// Options steer Import.
type Options struct {
	// DryRun reports what importing would do and writes nothing.
	DryRun bool
	// Known reports whether the repository's index holds the document (directly or through an alias). Nil: every
	// document counts as known, so nothing is reported waiting.
	Known func(repoID, docID string) bool
}

// Conflict is one row both the file and the ledger hold differently.
type Conflict struct {
	// Kind is the judgment kind (the table, with decision_tripwires named "tripwires" as AnnotationCounts does).
	Kind string
	// DocPath is the document it is about, from its anchors; "" when it is about no one document.
	DocPath string
	// KeptImported is true when the file's row was newer and replaced the ledger's.
	KeptImported bool
	// Reason says why, in a sentence.
	Reason string
}

// Result says what Import did (or, with DryRun, would do).
type Result struct {
	// Imported rows were added or replaced; Unchanged rows the ledger already held exactly.
	Imported, Unchanged int64
	// Waiting counts imported judgments about a document the index does not hold yet.
	Waiting int64
	// Conflicts are in file order.
	Conflicts []Conflict
	// UnmatchedRepos are the root paths, sorted, of the file's repositories not registered here.
	UnmatchedRepos []string
	// Changed are the ids of the repositories here that got at least one imported row, sorted.
	Changed []string
}

type parsedLine struct {
	no   int
	t    *recledger.PortableTable
	repo string // fileRepo key
	row  recledger.PortableRow
}

func notExport(no int, format string, args ...any) error {
	if no > 0 {
		return fmt.Errorf("%w: line %d: %s", ErrNotAnExport, no, fmt.Sprintf(format, args...))
	}
	return fmt.Errorf("%w: %s", ErrNotAnExport, fmt.Sprintf(format, args...))
}

// parse reads the whole file: a half-read import never writes anything.
func parse(r io.Reader) ([]parsedLine, map[string]fileRepo, error) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), maxLine)
	var lines []parsedLine
	repos := map[string]fileRepo{}
	no, header := 0, false
	for sc.Scan() {
		no++
		raw := bytes.TrimSpace(sc.Bytes())
		if len(raw) == 0 {
			continue
		}
		if !header {
			var h Header
			if err := json.Unmarshal(raw, &h); err != nil || h.Format != Format {
				return nil, nil, notExport(0, "the file does not start with a Plumb ledger header")
			}
			if h.Version > Version {
				return nil, nil, notExport(0, "it was made by a newer version of Plumb (format %d); update Plumb, then import again", h.Version)
			}
			if h.Version < 1 {
				return nil, nil, notExport(0, "its header has no version")
			}
			header = true
			continue
		}
		var fl fileLine
		if err := json.Unmarshal(raw, &fl); err != nil {
			return nil, nil, notExport(no, "%v", err)
		}
		t := recledger.PortableTableNamed(fl.Kind)
		if t == nil {
			return nil, nil, notExport(no, "unknown kind %q", fl.Kind)
		}
		row, err := decodeRow(t, fl.Row)
		if err != nil {
			return nil, nil, notExport(no, "%v", err)
		}
		if _, err := base64.StdEncoding.DecodeString(fl.Repo.Locator); err != nil {
			return nil, nil, notExport(no, "repository locator: %v", err)
		}
		key := fl.Repo.RootPath + "\x00" + fl.Repo.Locator
		repos[key] = fl.Repo
		lines = append(lines, parsedLine{no: no, t: t, repo: key, row: row})
	}
	if err := sc.Err(); err != nil {
		return nil, nil, notExport(no+1, "%v", err)
	}
	if !header {
		return nil, nil, notExport(0, "the file is empty")
	}
	return lines, repos, nil
}

func decodeRow(t *recledger.PortableTable, raw map[string]jsontext.Value) (recledger.PortableRow, error) {
	row := make(recledger.PortableRow, len(t.Cols))
	for _, c := range t.Cols {
		v, ok := raw[c.Name]
		if !ok || v.Kind() == 'n' {
			row[c.Name] = nil
			continue
		}
		switch c.Type {
		case recledger.ColInt:
			if v.Kind() != '0' {
				return nil, fmt.Errorf("%s.%s must be a number", t.Name, c.Name)
			}
			n, err := strconv.ParseInt(string(v), 10, 64)
			if err != nil {
				return nil, fmt.Errorf("%s.%s: %w", t.Name, c.Name, err)
			}
			row[c.Name] = n
		default:
			var s string
			if err := json.Unmarshal(v, &s); err != nil {
				return nil, fmt.Errorf("%s.%s must be a string", t.Name, c.Name)
			}
			if c.Type == recledger.ColBlob {
				b, err := base64.StdEncoding.DecodeString(s)
				if err != nil {
					return nil, fmt.Errorf("%s.%s: %w", t.Name, c.Name, err)
				}
				row[c.Name] = b
				continue
			}
			row[c.Name] = s
		}
	}
	return row, nil
}

// localRepos lists the registered repositories.
func localRepos(ctx context.Context, s Store) ([]store.Repository, error) {
	var out []store.Repository
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rs, next, err := s.Repositories(ctx, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rs...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

func sameRoot(local, file string) bool {
	if file == "" {
		return false
	}
	file = filepath.Clean(file)
	if filepath.Clean(local) == file {
		return true
	}
	r, err := filepath.EvalSymlinks(local)
	return err == nil && filepath.Clean(r) == file
}

// match finds the registered repository of a file repository: by locator first (the same bookmark bytes, so a
// restore on this Mac), then by root path.
func match(local []store.Repository, fr fileRepo) *store.Repository {
	if loc, _ := base64.StdEncoding.DecodeString(fr.Locator); len(loc) > 0 {
		for i := range local {
			if len(local[i].Locator.Data) > 0 && bytes.Equal(local[i].Locator.Data, loc) {
				return &local[i]
			}
		}
	}
	for i := range local {
		if sameRoot(local[i].RootPath, fr.RootPath) {
			return &local[i]
		}
	}
	return nil
}

// ImportFile imports the export at path (absolute); a missing file fails with an error wrapping os.ErrNotExist.
func ImportFile(ctx context.Context, path string, s Store, who actor.Actor, opt Options) (Result, error) {
	if !filepath.IsAbs(path) {
		return Result{}, fmt.Errorf("%w: %q is not an absolute path", ErrBadPath, path)
	}
	f, err := os.Open(path) //nolint:gosec // G304: the person chose this file in the open panel; it is only read
	if err != nil {
		return Result{}, fmt.Errorf("ledgerio: import: %w", err)
	}
	defer func() { _ = f.Close() }()
	return Import(ctx, f, s, who, opt)
}

// Import reads an export from r into the ledger as who (see the package comment).
func Import(ctx context.Context, r io.Reader, s Store, who actor.Actor, opt Options) (Result, error) {
	lines, fileRepos, err := parse(r)
	if err != nil {
		return Result{}, err
	}
	local, err := localRepos(ctx, s)
	if err != nil {
		return Result{}, fmt.Errorf("ledgerio: import: %w", err)
	}
	matched := map[string]*store.Repository{}
	unmatched := []string{}
	for key, fr := range fileRepos {
		if m := match(local, fr); m != nil {
			matched[key] = m
			continue
		}
		name := fr.RootPath
		if name == "" {
			name = "(a folder with no recorded path)"
		}
		if !slices.Contains(unmatched, name) {
			unmatched = append(unmatched, name)
		}
	}
	slices.Sort(unmatched)

	// Rewrite every matched row to this Mac's repository and org, and learn each document's path from its anchors
	// (the latest anchor wins), before the transaction: the index is asked outside the ledger's writer lane.
	type docKey struct{ repo, doc string }
	paths, anchorAt := map[docKey]string{}, map[docKey]int64{}
	known := map[docKey]bool{}
	todo := lines[:0:0]
	for _, ln := range lines {
		m := matched[ln.repo]
		if m == nil {
			continue
		}
		if ln.t.HasCol("repo_id") {
			ln.row["repo_id"] = m.ID.String()
		}
		if ln.t.HasCol("org_id") {
			ln.row["org_id"] = string(m.OrgID)
		}
		if ln.t.Name == "doc_anchors" {
			k := docKey{m.ID.String(), str(ln.row["doc_id"])}
			if at, _ := ln.row["captured_at"].(int64); at >= anchorAt[k] {
				anchorAt[k], paths[k] = at, str(ln.row["path"])
			}
		}
		if d := docOf(ln.t, ln.row); d != "" && opt.Known != nil {
			k := docKey{m.ID.String(), d}
			if _, done := known[k]; !done {
				known[k] = opt.Known(k.repo, d)
			}
		}
		todo = append(todo, ln)
	}

	var res Result
	err = s.ImportPortable(ctx, who, opt.DryRun, func(tx recledger.PortableTx) error {
		res = Result{Conflicts: []Conflict{}, UnmatchedRepos: unmatched, Changed: []string{}}
		for _, ln := range todo {
			repoID := matched[ln.repo].ID.String()
			put := func() error {
				if err := tx.Put(ln.t, matched[ln.repo].OrgID, ln.row); err != nil {
					return notExport(ln.no, "%v", err)
				}
				res.Imported++
				if !slices.Contains(res.Changed, repoID) {
					res.Changed = append(res.Changed, repoID)
				}
				if d := docOf(ln.t, ln.row); d != "" && opt.Known != nil && !known[docKey{repoID, d}] {
					res.Waiting++
				}
				return nil
			}
			have, err := tx.Get(ln.t, ln.row)
			if err != nil {
				return err
			}
			if have == nil {
				if err := put(); err != nil {
					return err
				}
				continue
			}
			if sameRow(ln.t, have, ln.row) {
				res.Unchanged++
				continue
			}
			c := Conflict{Kind: kindName(ln.t.Name)}
			if d := docOf(ln.t, ln.row); d != "" {
				c.DocPath = paths[docKey{repoID, d}]
			}
			c.KeptImported, c.Reason = newer(ln.t, have, ln.row)
			res.Conflicts = append(res.Conflicts, c)
			if c.KeptImported {
				if err := put(); err != nil {
					return err
				}
			}
		}
		slices.Sort(res.Changed)
		return nil
	})
	if err != nil {
		if errors.Is(err, recledger.ErrPortableRow) && !errors.Is(err, ErrNotAnExport) {
			return Result{}, notExport(0, "%v", err)
		}
		return Result{}, fmt.Errorf("ledgerio: import: %w", err)
	}
	return res, nil
}

func str(v any) string {
	s, _ := v.(string)
	return s
}

// docOf is the document a judgment row is about, or "".
func docOf(t *recledger.PortableTable, row recledger.PortableRow) string {
	if t.Doc == "" {
		return ""
	}
	return str(row[t.Doc])
}

func kindName(table string) string {
	if table == "decision_tripwires" {
		return "tripwires"
	}
	return table
}

func sameRow(t *recledger.PortableTable, a, b recledger.PortableRow) bool {
	for _, c := range t.Cols {
		x, y := a[c.Name], b[c.Name]
		if xb, ok := x.([]byte); ok {
			yb, ok := y.([]byte)
			if !ok || !bytes.Equal(xb, yb) {
				return false
			}
			continue
		}
		if x != y {
			return false
		}
	}
	return true
}

// changedAt is the row's latest time column (Unix ms), or -1 when it has none.
func changedAt(t *recledger.PortableTable, row recledger.PortableRow) int64 {
	at := int64(-1)
	for _, c := range t.Times {
		if v, ok := row[c].(int64); ok && v > at {
			at = v
		}
	}
	return at
}

func filled(row recledger.PortableRow) int {
	n := 0
	for _, v := range row {
		if v != nil {
			n++
		}
	}
	return n
}

func day(ms int64) string { return time.UnixMilli(ms).UTC().Format("2 Jan 2006") }

// newer decides which of two different rows with one key is kept: the later change wins; at the same time the
// row with more filled in wins (a verification since superseded, a refutation since revoked), else this Mac's.
func newer(t *recledger.PortableTable, have, file recledger.PortableRow) (keptImported bool, reason string) {
	h, f := changedAt(t, have), changedAt(t, file)
	switch {
	case t.Times == nil:
		return false, "This Mac already holds a different copy of it, so this Mac's was kept."
	case f > h:
		return true, "The file's judgment is newer (" + day(f) + "), so it replaced this Mac's."
	case h > f:
		return false, "This Mac's judgment is newer (" + day(h) + "), so it was kept."
	case filled(file) > filled(have):
		return true, "Both were made at the same time and the file's has more detail, so it replaced this Mac's."
	default:
		return false, "Both were made at the same time, so this Mac's was kept."
	}
}
