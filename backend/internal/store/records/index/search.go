package index

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Search is the SQLite implementation of store.SearchIndex for one repository's index: the S2/S3 projection in
// section_text, fts_sections and fts_paths. Nothing in the data's write path touches these tables; ProjectContent
// writes them in a unit of its own. A section's id and a content's id are the rowids of its FTS rows, and they
// never leave this package: hits are translated to (oid, ordinal) in a separate statement after the FTS query has
// applied its LIMIT.
//
// An FTS row is keyed by the data row's id. A data row that is deleted or re-extracted takes its section_text row
// with it (ON DELETE CASCADE), and the section_text_fts_delete trigger (index migration 0010) takes the FTS entry
// with that, so fts_sections never names a row section_text lacks; sectionHits still keeps only hits that have one.
// The next ProjectContent of that content (or Rebuild) projects it again.
type Search struct {
	db *infra.DB
}

var _ store.SearchIndex = (*Search)(nil)

// NewSearch returns the search projection of the index database db, which must have a writer lane for
// ProjectContent and Rebuild; a read-only DB serves Projected and Search.
func NewSearch(db *infra.DB) (*Search, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	return &Search{db: db}, nil
}

// Projected implements store.SearchIndex.
func (s *Search) Projected(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]bool, error) {
	if len(oids) > store.MaxLimit {
		return nil, fmt.Errorf("index: at most %d oids per call", store.MaxLimit)
	}
	out := map[core.ContentOID]bool{}
	for chunk := range slices.Chunk(oids, chunkOIDs) {
		args := make([]any, len(chunk))
		for i, o := range chunk {
			args[i] = o.String()
		}
		rows, err := s.db.Readers().QueryContext(ctx, `SELECT c.content_oid FROM contents c
			WHERE c.content_oid IN (`+placeholders(len(chunk))+`) AND c.id IN (SELECT rowid FROM fts_paths)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var v string
			if err := rows.Scan(&v); err != nil {
				_ = rows.Close()
				return nil, err
			}
			o, err := core.ParseContentOID(v)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			out[o] = true
		}
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// ProjectContent implements store.SearchIndex.
func (s *Search) ProjectContent(ctx context.Context, t store.SectionTexts) error {
	if t.OID.IsZero() {
		return errors.New("index: a projection needs a content oid")
	}
	seen := map[int]bool{}
	for _, sec := range t.Sections {
		if seen[sec.Ordinal] {
			return fmt.Errorf("index: section %d projected twice", sec.Ordinal)
		}
		seen[sec.Ordinal] = true
	}
	return s.db.Update(ctx, func(tx *infra.Tx) error {
		var contentID int64
		if err := tx.QueryRow(`SELECT id FROM contents WHERE content_oid = ?`, t.OID.String()).Scan(&contentID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return notFound("content " + t.OID.String())
			}
			return err
		}
		ids := map[int]int64{}
		rows, err := tx.Query(`SELECT ordinal, id FROM sections WHERE content_id = ?`, contentID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var ord int
			var id int64
			if err := rows.Scan(&ord, &id); err != nil {
				_ = rows.Close()
				return err
			}
			ids[ord] = id
		}
		if err := rows.Close(); err != nil {
			return err
		}
		for _, sec := range t.Sections {
			if _, ok := ids[sec.Ordinal]; !ok {
				return notFound(fmt.Sprintf("section %d of content %s", sec.Ordinal, t.OID))
			}
		}
		if err := clearContent(tx, contentID); err != nil {
			return err
		}
		for _, sec := range t.Sections {
			id := ids[sec.Ordinal]
			if _, err := tx.Exec(`INSERT INTO section_text(section_id, title, heading, body, path) VALUES (?, ?, ?, ?, ?)`,
				id, nullStr(t.Title), nullStr(sec.Heading), sec.Body, t.Path); err != nil {
				return err
			}
			if _, err := tx.Exec(`INSERT INTO fts_sections(rowid, title, heading, body, path) VALUES (?, ?, ?, ?, ?)`,
				id, nullStr(t.Title), nullStr(sec.Heading), sec.Body, t.Path); err != nil {
				return err
			}
		}
		_, err = tx.Exec(`INSERT INTO fts_paths(rowid, path, title) VALUES (?, ?, ?)`, contentID, t.Path, t.Title)
		return err
	})
}

// clearContent removes the content's projection rows: its section_text rows with their FTS entries (the external
// content table is told the values to forget), and its fts_paths row.
func clearContent(tx *infra.Tx, contentID int64) error {
	rows, err := tx.Query(`SELECT st.section_id, st.title, st.heading, st.body, st.path FROM section_text st
		JOIN sections s ON s.id = st.section_id WHERE s.content_id = ?`, contentID)
	if err != nil {
		return err
	}
	type old struct {
		id             int64
		title, heading sql.NullString
		body, path     string
	}
	var olds []old
	for rows.Next() {
		var o old
		if err := rows.Scan(&o.id, &o.title, &o.heading, &o.body, &o.path); err != nil {
			_ = rows.Close()
			return err
		}
		olds = append(olds, o)
	}
	if err := rows.Close(); err != nil {
		return err
	}
	for _, o := range olds {
		// The section_text_fts_delete trigger (index migration 0010) removes the FTS entry with the row's values.
		if _, err := tx.Exec(`DELETE FROM section_text WHERE section_id = ?`, o.id); err != nil {
			return err
		}
	}
	_, err = tx.Exec(`DELETE FROM fts_paths WHERE rowid = ?`, contentID)
	return err
}

// Rebuild implements store.SearchIndex.
func (s *Search) Rebuild(ctx context.Context) error {
	return s.db.Update(ctx, func(tx *infra.Tx) error {
		// section_text goes first: its trigger forgets each FTS entry, and the delete-all then has nothing left to
		// remove. The other order would ask FTS5 to forget rows it no longer holds, which corrupts it.
		for _, q := range []string{
			`DELETE FROM section_text`,
			`INSERT INTO fts_sections(fts_sections) VALUES ('delete-all')`,
			`DELETE FROM fts_paths`,
		} {
			if _, err := tx.Exec(q); err != nil {
				return err
			}
		}
		return nil
	})
}

// queryTerms turns user text into FTS5 expressions: every word is a quoted prefix term ("palet"* finds palette),
// and text in double quotes is a quoted phrase. all requires every part; any requires one of them. Words hold only
// letters, digits and underscores, so nothing the user types is FTS syntax. It also returns the lower-cased words;
// no words means no expression.
func queryTerms(text string) (all, any string, words []string) {
	var parts []string
	segs := strings.Split(text, `"`)
	for i, seg := range segs {
		ws := strings.FieldsFunc(seg, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '_' })
		for j := range ws {
			ws[j] = strings.ToLower(ws[j])
		}
		if len(ws) == 0 {
			continue
		}
		words = append(words, ws...)
		if i%2 == 1 && i < len(segs)-1 { // inside a closed pair of quotes
			parts = append(parts, `"`+strings.Join(ws, " ")+`"`)
			continue
		}
		for _, w := range ws {
			if utf8.RuneCountInString(w) < minPrefix {
				parts = append(parts, `"`+w+`"`) // a one- or two-letter prefix reads most of the vocabulary (1.3 s at 1M sections)
				continue
			}
			parts = append(parts, `"`+w+`"*`)
		}
	}
	return strings.Join(parts, " "), strings.Join(parts, " OR "), words
}

// minPrefix is the shortest word that matches as a prefix; shorter words match whole words (names still match them
// fuzzily, see knowledgesearch/fuzzy).
const minPrefix = 3

// The snippet markers: control characters, which knowledge text never shows (they are stripped from what clients
// see), so a marker in the indexed text itself only costs a stray range.
const (
	markOpen  = "\x02"
	markClose = "\x03"
)

// unmark removes the snippet markers from s and returns the marked runes as ranges. A range that holds a whole token
// is cut to the typed part when one of words is a prefix of it (prefix "palet" marks "Palet" of "Palette").
func unmark(s string, words []string) (string, []store.TextRange) {
	if !strings.Contains(s, markOpen) {
		return strings.ReplaceAll(s, markClose, ""), nil
	}
	var b strings.Builder
	var out []store.TextRange
	n, start := 0, -1
	var tok []rune
	for _, r := range s {
		switch string(r) {
		case markOpen:
			start, tok = n, tok[:0]
			continue
		case markClose:
			if start >= 0 {
				end := n
				lower := strings.ToLower(string(tok))
				best := 0
				for _, w := range words {
					if strings.HasPrefix(lower, w) {
						best = max(best, utf8.RuneCountInString(w))
					}
				}
				if best > 0 {
					end = start + best
				}
				if end > start {
					out = append(out, store.TextRange{Start: start, End: end})
				}
			}
			start = -1
			continue
		}
		if start >= 0 {
			tok = append(tok, r)
		}
		b.WriteRune(r)
		n++
	}
	return b.String(), out
}

// Search implements store.SearchIndex.
func (s *Search) Search(ctx context.Context, q store.SearchQuery) ([]store.SearchHit, error) {
	limit := q.Limit
	switch {
	case limit <= 0:
		limit = store.SearchDefaultLimit
	case limit > store.SearchMaxLimit:
		limit = store.SearchMaxLimit
	}
	for _, k := range q.Kinds {
		if k != store.SearchKindDoc && k != store.SearchKindSection {
			return nil, fmt.Errorf("index: unknown search kind %q", k)
		}
	}
	expr, anyExpr, words := queryTerms(q.Text)
	if expr == "" {
		return nil, nil
	}
	if q.AnyWords {
		expr = anyExpr
	}
	wantDoc := len(q.Kinds) == 0 || slices.Contains(q.Kinds, store.SearchKindDoc)
	wantSec := len(q.Kinds) == 0 || slices.Contains(q.Kinds, store.SearchKindSection)
	var hits []store.SearchHit
	if wantSec {
		h, err := s.sectionHits(ctx, expr, words, q.PathPrefix, limit)
		if err != nil {
			return nil, err
		}
		hits = append(hits, h...)
	}
	if wantDoc {
		h, err := s.docHits(ctx, q.Text, q.PathPrefix, limit)
		if err != nil {
			return nil, err
		}
		hits = append(hits, h...)
	}
	slices.SortStableFunc(hits, func(a, b store.SearchHit) int {
		switch {
		case a.Score != b.Score:
			if a.Score > b.Score {
				return -1
			}
			return 1
		case a.Kind != b.Kind:
			return strings.Compare(b.Kind, a.Kind) // sections before docs on a tie
		case a.Path != b.Path:
			return strings.Compare(a.Path, b.Path)
		}
		return a.Ordinal - b.Ordinal
	})
	if len(hits) > limit {
		hits = hits[:limit]
	}
	for i := range hits {
		hits[i].Terms = words
	}
	return hits, nil
}

type ftsRow struct {
	id      int64
	score   float64
	snippet string
}

func (s *Search) ftsRows(ctx context.Context, query string, args []any) ([]ftsRow, error) {
	rows, err := s.db.Readers().QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var out []ftsRow
	for rows.Next() {
		var r ftsRow
		if err := rows.Scan(&r.id, &r.score, &r.snippet); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// prefixClause returns an SQL condition (and its args) that keeps rows whose column col starts with prefix.
func prefixClause(col, prefix string) (string, []any) {
	if prefix == "" {
		return "", nil
	}
	return ` AND substr(` + col + `, 1, ?) = ?`, []any{utf8.RuneCountInString(prefix), prefix}
}

func (s *Search) sectionHits(ctx context.Context, expr string, words []string, prefix string, limit int) ([]store.SearchHit, error) {
	// The FTS query ranks and limits first (its path filter reads only the projection); data tables are read after.
	// fts_sections columns are (title, heading, body, path), so the weights read title 10, heading 5, body 1, path 3.
	cond, cargs := prefixClause("st.path", prefix)
	// Every hit must still have its section_text row: snippet() reads the text from there, and an FTS entry
	// without one fails the whole query as "database disk image is malformed" (decisions/search-fts-orphans.md).
	// This is a correlated EXISTS, not "rowid IN (SELECT section_id FROM section_text)": with the IN, SQLite runs the
	// whole FTS match again for every section_text row (one MATCH per section, 3,000+ on a real repository, about
	// 200 ms a search); the EXISTS looks the row up once per FTS hit (design/perf/pf-05-search.md).
	query := `SELECT rowid, -bm25(fts_sections, 10, 5, 1, 3), snippet(fts_sections, 2, char(2), char(3), '…', 32)
		FROM fts_sections WHERE fts_sections MATCH ? AND EXISTS (SELECT 1 FROM section_text st WHERE st.section_id = fts_sections.rowid` +
		cond + `)`
	args := append([]any{expr}, cargs...)
	query += ` ORDER BY bm25(fts_sections, 10, 5, 1, 3) LIMIT ?`
	found, err := s.ftsRows(ctx, query, append(args, limit))
	if err != nil || len(found) == 0 {
		return nil, err
	}
	ids := make([]any, len(found))
	for i, f := range found {
		ids[i] = f.id
	}
	type text struct {
		title, heading sql.NullString
		path           string
	}
	texts := map[int64]text{}
	rows, err := s.db.Readers().QueryContext(ctx, `SELECT section_id, title, heading, path FROM section_text
		WHERE section_id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var t text
		if err := rows.Scan(&id, &t.title, &t.heading, &t.path); err != nil {
			_ = rows.Close()
			return nil, err
		}
		texts[id] = t
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	type key struct {
		oid           string
		ordinal, line int
	}
	keys := map[int64]key{}
	rows, err = s.db.Readers().QueryContext(ctx, `SELECT s.id, c.content_oid, s.ordinal, s.start_line FROM sections s
		JOIN contents c ON c.id = s.content_id WHERE s.id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var k key
		if err := rows.Scan(&id, &k.oid, &k.ordinal, &k.line); err != nil {
			_ = rows.Close()
			return nil, err
		}
		keys[id] = k
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var out []store.SearchHit
	for _, f := range found {
		t, okT := texts[f.id]
		k, okK := keys[f.id]
		if !okT || !okK {
			continue // a stale FTS entry of a section that is gone
		}
		oid, err := core.ParseContentOID(k.oid)
		if err != nil {
			return nil, err
		}
		snip, ranges := unmark(f.snippet, words)
		snip, ranges = clipRanges(snip, ranges)
		out = append(out, store.SearchHit{
			Kind: store.SearchKindSection, OID: oid, Path: t.path, Title: t.title.String, Ordinal: k.ordinal,
			Heading: t.heading.String, Snippet: snip, SnippetRanges: ranges, Line: k.line, Score: f.score,
		})
	}
	return out, nil
}

func (s *Search) docHits(ctx context.Context, text, prefix string, limit int) ([]store.SearchHit, error) {
	// The trigram index matches the text as a substring of the path or title (case-insensitive); it needs 3
	// characters, and a shorter text matches nothing.
	phrase := `"` + strings.TrimSpace(strings.ReplaceAll(text, `"`, ``)) + `"`
	cond, cargs := prefixClause("path", prefix)
	found, err := s.ftsRows(ctx, `SELECT rowid, -bm25(fts_paths, 3, 10), '' FROM fts_paths WHERE fts_paths MATCH ?`+cond+
		` ORDER BY bm25(fts_paths, 3, 10) LIMIT ?`, append(append([]any{phrase}, cargs...), limit))
	if err != nil || len(found) == 0 {
		return nil, err
	}
	ids := make([]any, len(found))
	for i, f := range found {
		ids[i] = f.id
	}
	type doc struct {
		oid         string
		path, title string
	}
	docs := map[int64]doc{}
	rows, err := s.db.Readers().QueryContext(ctx, `SELECT c.id, c.content_oid, p.path, p.title FROM contents c
		JOIN fts_paths p ON p.rowid = c.id WHERE c.id IN (`+placeholders(len(ids))+`)`, ids...)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id int64
		var d doc
		if err := rows.Scan(&id, &d.oid, &d.path, &d.title); err != nil {
			_ = rows.Close()
			return nil, err
		}
		docs[id] = d
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	var out []store.SearchHit
	for _, f := range found {
		d, ok := docs[f.id]
		if !ok {
			continue
		}
		oid, err := core.ParseContentOID(d.oid)
		if err != nil {
			return nil, err
		}
		out = append(out, store.SearchHit{
			Kind: store.SearchKindDoc, OID: oid, Path: d.path, Title: d.title, Snippet: clip(d.title), Score: f.score,
		})
	}
	return out, nil
}

// clipRanges clips s as clip does and drops or cuts the ranges past the cut.
func clipRanges(s string, rs []store.TextRange) (string, []store.TextRange) {
	c := clip(s)
	if c == s {
		return s, rs
	}
	limit := store.SearchSnippetMax - 1
	out := rs[:0]
	for _, r := range rs {
		if r.Start >= limit {
			break
		}
		r.End = min(r.End, limit)
		out = append(out, r)
	}
	return c, out
}

// Names implements store.SearchIndex.
func (s *Search) Names(ctx context.Context, oids []core.ContentOID) ([]store.ContentNames, error) {
	if len(oids) > store.MaxLimit {
		return nil, fmt.Errorf("index: at most %d oids per call", store.MaxLimit)
	}
	var out []store.ContentNames
	at := map[string]int{}
	for chunk := range slices.Chunk(oids, chunkOIDs) {
		args := make([]any, len(chunk))
		for i, o := range chunk {
			args[i] = o.String()
		}
		rows, err := s.db.Readers().QueryContext(ctx, `SELECT c.content_oid, p.path, p.title FROM contents c
			JOIN fts_paths p ON p.rowid = c.id WHERE c.content_oid IN (`+placeholders(len(chunk))+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var oid, path string
			var title sql.NullString
			if err := rows.Scan(&oid, &path, &title); err != nil {
				_ = rows.Close()
				return nil, err
			}
			o, err := core.ParseContentOID(oid)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			at[oid] = len(out)
			out = append(out, store.ContentNames{OID: o, Path: path, Title: title.String})
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
		rows, err = s.db.Readers().QueryContext(ctx, `SELECT c.content_oid, s.ordinal, st.heading, s.start_line
			FROM contents c JOIN sections s ON s.content_id = c.id JOIN section_text st ON st.section_id = s.id
			WHERE c.content_oid IN (`+placeholders(len(chunk))+`) AND st.heading IS NOT NULL AND st.heading <> ''
			ORDER BY c.id, s.ordinal`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var oid, heading string
			var ord, line int
			if err := rows.Scan(&oid, &ord, &heading, &line); err != nil {
				_ = rows.Close()
				return nil, err
			}
			if i, ok := at[oid]; ok {
				out[i].Headings = append(out[i].Headings, store.SectionName{Ordinal: ord, Heading: heading, Line: line})
			}
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// clip cuts s to store.SearchSnippetMax characters, ending with an ellipsis when it cut.
func clip(s string) string {
	if utf8.RuneCountInString(s) <= store.SearchSnippetMax {
		return s
	}
	r := []rune(s)
	return string(r[:store.SearchSnippetMax-1]) + "…"
}
