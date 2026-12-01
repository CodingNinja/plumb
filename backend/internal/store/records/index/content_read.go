package index

import (
	"context"
	"database/sql"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
)

// The lists of the content store that issue cursors. Each key is the sort key of the last row; link and symbol
// positions are the adapter's order (S8: no row id leaves this package).
const (
	listSections   = "content_sections"
	listLinks      = "content_links"
	listTargeting  = "content_links_targeting"
	listSymbols    = "content_symbols"
	listSymbolsNam = "content_symbols_named"
	listFacts      = "content_facts"
)

// chunkOIDs is how many oids one lookup query carries (bounded work, S10).
const chunkOIDs = 500

// pageOn is shared by the cursors of every content list: mk builds the continuation cursor from the last row's key.
func pageOn[T any](ctx context.Context, db *sql.DB, p store.Page, q string, args []any,
	scan func(*sql.Rows) (T, []string, error), mk func([]string) store.Cursor,
) ([]T, store.Cursor, error) {
	p = p.Normalize()
	rows, err := db.QueryContext(ctx, q, append(args, p.Limit+1)...)
	if err != nil {
		return nil, "", err
	}
	defer func() { _ = rows.Close() }()
	var out []T
	var last []string
	for rows.Next() {
		item, key, err := scan(rows)
		if err != nil {
			return nil, "", err
		}
		if len(out) == p.Limit {
			return out, mk(last), rows.Close()
		}
		out, last = append(out, item), key
	}
	return out, "", rows.Err()
}

func (c *Contents) list(ctx context.Context, list string, p store.Page, q string, args []any,
	scan func(*sql.Rows) (any, []string, error),
) ([]any, store.Cursor, error) {
	return pageOn(ctx, c.db.Readers(), p, q, args, scan, func(last []string) store.Cursor {
		return encodeCursor(list, last...)
	})
}

func (c *Contents) requireContent(ctx context.Context, oid core.ContentOID) error {
	var n int
	if err := c.db.Readers().QueryRowContext(ctx, `SELECT count(*) FROM contents WHERE content_oid = ?`,
		oid.String()).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return notFound("content " + oid.String())
	}
	return nil
}

func millis(ms int64) time.Time { return time.UnixMilli(ms).UTC() }

// Content implements store.ContentReader.
func (c *Contents) Content(ctx context.Context, oid core.ContentOID) (store.ContentRecord, error) {
	rec := store.ContentRecord{OID: oid}
	var (
		title, titleSource, first, front, frontErr, lang, gen sql.NullString
		minhash                                               []byte
		simhash                                               sql.NullInt64
		features                                              string
		mermaid, math, lfs                                    int
		parsedAt                                              int64
		parseMS                                               sql.NullFloat64
	)
	err := c.db.Readers().QueryRowContext(ctx, `SELECT adapter_id, adapter_version, byte_size, line_count, word_count,
			title, title_source, first_paragraph, frontmatter, frontmatter_error, normalized_sha256, minhash, simhash,
			tasks_total, tasks_checked, has_mermaid, has_math, structure_features, hedge_density, source_encoding,
			line_endings, doc_language, generated_reason, is_lfs_pointer, parse_status, parse_ms, parsed_at
		FROM contents WHERE content_oid = ?`, oid.String()).Scan(&rec.AdapterID, &rec.AdapterVersion, &rec.ByteSize,
		&rec.LineCount, &rec.WordCount, &title, &titleSource, &first, &front, &frontErr, &rec.NormalizedSHA256,
		&minhash, &simhash, &rec.TasksTotal, &rec.TasksChecked, &mermaid, &math, &features, &rec.HedgeDensity,
		&rec.SourceEncoding, &rec.LineEndings, &lang, &gen, &lfs, &rec.ParseStatus, &parseMS, &parsedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return rec, notFound("content " + oid.String())
	}
	if err != nil {
		return rec, err
	}
	rec.Title, rec.TitleSource, rec.FirstParagraph = title.String, titleSource.String, first.String
	rec.Frontmatter, rec.FrontmatterError, rec.Language, rec.GeneratedReason = front.String, frontErr.String, lang.String, gen.String
	rec.MinHash = DecodeMinHash(minhash)
	if simhash.Valid {
		rec.SimHash = uint64(simhash.Int64) //nolint:gosec // G115: the stored bit pattern.
	}
	rec.HasMermaid, rec.HasMath, rec.IsLFSPointer = mermaid == 1, math == 1, lfs == 1
	rec.ParseMS, rec.ParsedAt = parseMS.Float64, millis(parsedAt)
	if err := json.Unmarshal([]byte(features), &rec.StructureFeatures); err != nil {
		return rec, fmt.Errorf("index: structure features of %s: %w", oid, err)
	}
	if len(rec.StructureFeatures) == 0 {
		rec.StructureFeatures = nil
	}
	var sp store.SourceParseRecord
	var spMS sql.NullFloat64
	var spAt int64
	switch err := c.db.Readers().QueryRowContext(ctx, `SELECT language, extractor, symbol_count, parse_ms, parsed_at
		FROM source_parses WHERE content_oid = ?`, oid.String()).Scan(&sp.Language, &sp.Extractor, &sp.SymbolCount,
		&spMS, &spAt); {
	case err == nil:
		sp.ParseMS, sp.ParsedAt = spMS.Float64, millis(spAt)
		rec.SourceParse = &sp
	case !errors.Is(err, sql.ErrNoRows):
		return rec, err
	}
	return rec, nil
}

// NeedsExtraction implements store.ContentReader.
func (c *Contents) NeedsExtraction(ctx context.Context, oids []core.ContentOID, adapter store.AdapterVersion) ([]core.ContentOID, error) {
	current := map[core.ContentOID]bool{}
	for chunk := range chunksOf(oids, chunkOIDs) {
		args := make([]any, len(chunk))
		for i, o := range chunk {
			args[i] = o.String()
		}
		rows, err := c.db.Readers().QueryContext(ctx, `SELECT content_oid FROM contents
			WHERE adapter_id = ? AND adapter_version >= ? AND content_oid IN (`+placeholders(len(chunk))+`)`,
			append([]any{adapter.ID, adapter.Version}, args...)...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				_ = rows.Close()
				return nil, err
			}
			o, err := core.ParseContentOID(s)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			current[o] = true
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	var out []core.ContentOID
	seen := map[core.ContentOID]bool{}
	for _, o := range oids {
		if !current[o] && !seen[o] {
			out = append(out, o)
		}
		seen[o] = true
	}
	return out, nil
}

func chunksOf[T any](s []T, n int) func(yield func([]T) bool) {
	return func(yield func([]T) bool) {
		for len(s) > 0 {
			k := min(n, len(s))
			if !yield(s[:k]) {
				return
			}
			s = s[k:]
		}
	}
}

func placeholders(n int) string {
	return strings.TrimSuffix(strings.Repeat("?,", n), ",")
}

// intKey decodes the single integer key of a cursor, -1 for the start.
func intKey(p store.Cursor, list string) (int, error) {
	key, err := decodeCursor(p, list, 1)
	if err != nil {
		return 0, err
	}
	if key == nil {
		return -1, nil
	}
	n, err := strconv.Atoi(key[0])
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p))
	}
	return n, nil
}

// Sections implements store.ContentReader.
func (c *Contents) Sections(ctx context.Context, oid core.ContentOID, p store.Page) ([]store.SectionRecord, store.Cursor, error) {
	after, err := intKey(p.Cursor, listSections)
	if err != nil {
		return nil, "", err
	}
	if err := c.requireContent(ctx, oid); err != nil {
		return nil, "", err
	}
	got, next, err := c.list(ctx, listSections, p, `SELECT s.ordinal, s.parent_ordinal, s.level, s.heading, s.anchor,
			s.section_path, s.start_line, s.end_line, s.start_byte, s.end_byte, s.word_count, s.body_sha256, s.simhash
		FROM sections s JOIN contents c ON c.id = s.content_id WHERE c.content_oid = ? AND s.ordinal > ?
		ORDER BY s.ordinal LIMIT ?`, []any{oid.String(), after}, func(r *sql.Rows) (any, []string, error) {
		var s store.SectionRecord
		var parent sql.NullInt64
		var heading, anchor sql.NullString
		var sim sql.NullInt64
		if err := r.Scan(&s.Ordinal, &parent, &s.Level, &heading, &anchor, &s.Path, &s.StartLine, &s.EndLine,
			&s.StartByte, &s.EndByte, &s.WordCount, &s.BodySHA256, &sim); err != nil {
			return nil, nil, err
		}
		s.ParentOrdinal = store.NoParent
		if parent.Valid {
			s.ParentOrdinal = int(parent.Int64)
		}
		s.Heading, s.Anchor = heading.String, anchor.String
		if sim.Valid {
			s.SimHash = uint64(sim.Int64) //nolint:gosec // G115: the stored bit pattern.
		}
		return s, []string{strconv.Itoa(s.Ordinal)}, nil
	})
	return typed[store.SectionRecord](got), next, err
}

func typed[T any](in []any) []T {
	out := make([]T, len(in))
	for i, v := range in {
		out[i] = v.(T) //nolint:forcetypeassert // list built by the matching scan func.
	}
	return out
}

const linkColumns = `l.section_ordinal, l.kind, l.raw, l.target_path, l.target_anchor, l.is_external,
	l.context_supersedes, l.line, l.col, l.start_byte, l.end_byte`

func scanLink(r *sql.Rows, oid *string, ordinal *int) (store.LinkRecord, error) {
	var l store.LinkRecord
	var section sql.NullInt64
	var path, anchor sql.NullString
	var ext, sup int
	if err := r.Scan(oid, ordinal, &section, &l.Kind, &l.Raw, &path, &anchor, &ext, &sup, &l.Line, &l.Col,
		&l.StartByte, &l.EndByte); err != nil {
		return l, err
	}
	l.SectionOrdinal = store.NoParent
	if section.Valid {
		l.SectionOrdinal = int(section.Int64)
	}
	l.TargetPath, l.TargetAnchor, l.IsExternal, l.ContextSupersedes = path.String, anchor.String, ext == 1, sup == 1
	o, err := core.ParseContentOID(*oid)
	if err != nil {
		return l, err
	}
	l.Key = store.LinkKey{ContentOID: o, Ordinal: *ordinal}
	return l, nil
}

// Links implements store.ContentReader. A link's ordinal is its rank in insertion order, which is the adapter's.
func (c *Contents) Links(ctx context.Context, oid core.ContentOID, p store.Page) ([]store.LinkRecord, store.Cursor, error) {
	after, err := intKey(p.Cursor, listLinks)
	if err != nil {
		return nil, "", err
	}
	if err := c.requireContent(ctx, oid); err != nil {
		return nil, "", err
	}
	// Seek by offset on the content's own rows (bounded by the page position, not the content's size); the
	// ordinal is the rank in id order, so the window runs over the page only.
	got, next, err := c.list(ctx, listLinks, p, `SELECT ? AS oid, ? + row_number() OVER (ORDER BY id) AS n, `+
		strings.ReplaceAll(linkColumns, "l.", "")+`
		FROM (SELECT l.id AS id, `+linkColumns+` FROM links l
			WHERE l.content_id = (SELECT id FROM contents WHERE content_oid = ?) ORDER BY l.id LIMIT ?, ?)
		ORDER BY n`, []any{oid.String(), after, oid.String(), after + 1}, func(r *sql.Rows) (any, []string, error) {
		var o string
		var n int
		l, err := scanLink(r, &o, &n)
		return l, []string{strconv.Itoa(n)}, err
	})
	return typed[store.LinkRecord](got), next, err
}

// LinksTargeting implements store.ContentReader.
func (c *Contents) LinksTargeting(ctx context.Context, path string, p store.Page) ([]store.LinkRecord, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listTargeting, 2)
	if err != nil {
		return nil, "", err
	}
	afterOID, after := "", -1
	if key != nil {
		if after, err = strconv.Atoi(key[1]); err != nil || after < 0 {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		afterOID = key[0]
	}
	// The cursor predicate sits in the inner select (seek past the link of rank `after` by id), so only the page's
	// rows pay for their ordinal.
	got, next, err := c.list(ctx, listTargeting, p, `SELECT oid, (SELECT count(*) FROM links k WHERE k.content_id = cid
			AND k.id < lid) AS n, `+strings.ReplaceAll(linkColumns, "l.", "")+`
		FROM (SELECT c.content_oid AS oid, c.id AS cid, l.id AS lid, `+linkColumns+`
			FROM links l JOIN contents c ON c.id = l.content_id WHERE l.target_path = ?
			AND (c.content_oid > ? OR (c.content_oid = ? AND l.id > (SELECT id FROM links
				WHERE content_id = c.id ORDER BY id LIMIT 1 OFFSET ?)))
			ORDER BY c.content_oid, l.id LIMIT ?)
		ORDER BY oid, lid`,
		[]any{path, afterOID, afterOID, after}, func(r *sql.Rows) (any, []string, error) {
			var o string
			var n int
			l, err := scanLink(r, &o, &n)
			return l, []string{o, strconv.Itoa(n)}, err
		})
	return typed[store.LinkRecord](got), next, err
}

func scanSymbol(r *sql.Rows, n *int) (store.SymbolRecord, error) {
	var s store.SymbolRecord
	var oid string
	var container, sig, sigHash, bodyHash, docComment sql.NullString
	var exported sql.NullInt64
	if err := r.Scan(&oid, n, &s.Name, &s.QualifiedName, &s.Kind, &container, &s.StartLine, &s.EndLine, &sig,
		&sigHash, &bodyHash, &docComment, &exported); err != nil {
		return s, err
	}
	var err error
	if s.ContentOID, err = core.ParseContentOID(oid); err != nil {
		return s, err
	}
	s.Container, s.Signature, s.SignatureHash, s.BodyHash, s.DocComment = container.String, sig.String,
		sigHash.String, bodyHash.String, docComment.String
	if exported.Valid {
		b := exported.Int64 == 1
		s.Exported = &b
	}
	return s, nil
}

// symbolQuery selects code symbols with their rank in the adapter's order within their content (rows are inserted
// in that order); where filters and seeks in the inner, limited select, so only the page's rows compute a rank.
func symbolQuery(where string) string {
	return `SELECT content_oid, (SELECT count(*) FROM code_symbols k WHERE k.content_oid = t.content_oid
				AND k.id < t.id) AS n, name, qualified_name, kind, container, start_line, end_line, signature,
			signature_hash, body_hash, doc_comment, is_exported
		FROM (SELECT s.id AS id, s.content_oid AS content_oid, name, qualified_name, kind, container, start_line,
				end_line, signature, signature_hash, body_hash, doc_comment, is_exported
			FROM code_symbols s WHERE ` + where + ` ORDER BY s.content_oid, s.id LIMIT ?) t ORDER BY t.content_oid, t.id`
}

// Symbols implements store.ContentReader.
func (c *Contents) Symbols(ctx context.Context, oid core.ContentOID, p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
	after, err := intKey(p.Cursor, listSymbols)
	if err != nil {
		return nil, "", err
	}
	if err := c.requireContent(ctx, oid); err != nil {
		return nil, "", err
	}
	got, next, err := c.list(ctx, listSymbols, p, symbolQuery(`s.content_oid = ? AND (? < 0 OR s.id > (SELECT id FROM code_symbols
			WHERE content_oid = s.content_oid ORDER BY id LIMIT 1 OFFSET ?))`),
		[]any{oid.String(), after, after}, func(r *sql.Rows) (any, []string, error) {
			var n int
			s, err := scanSymbol(r, &n)
			return s, []string{strconv.Itoa(n)}, err
		})
	return typed[store.SymbolRecord](got), next, err
}

// SymbolsNamed implements store.ContentReader.
func (c *Contents) SymbolsNamed(ctx context.Context, name string, p store.Page) ([]store.SymbolRecord, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listSymbolsNam, 2)
	if err != nil {
		return nil, "", err
	}
	afterOID, after := "", -1
	if key != nil {
		if after, err = strconv.Atoi(key[1]); err != nil || after < 0 {
			return nil, "", fmt.Errorf("%w: %q", store.ErrInvalidCursor, string(p.Cursor))
		}
		afterOID = key[0]
	}
	got, next, err := c.list(ctx, listSymbolsNam, p,
		symbolQuery(`s.name = ? AND (s.content_oid > ? OR (s.content_oid = ? AND s.id > (SELECT id FROM code_symbols
			WHERE content_oid = s.content_oid ORDER BY id LIMIT 1 OFFSET ?)))`),
		[]any{name, afterOID, afterOID, after}, func(r *sql.Rows) (any, []string, error) {
			var n int
			s, err := scanSymbol(r, &n)
			return s, []string{s.ContentOID.String(), strconv.Itoa(n)}, err
		})
	return typed[store.SymbolRecord](got), next, err
}

// Facts implements store.ContentReader.
func (c *Contents) Facts(ctx context.Context, snapshot store.SnapshotKey, p store.Page) ([]store.FactRecord, store.Cursor, error) {
	key, err := decodeCursor(p.Cursor, listFacts, 2)
	if err != nil {
		return nil, "", err
	}
	q, args, err := snapshotLookup(c.repo, snapshot)
	if err != nil {
		return nil, "", err
	}
	var id int64
	var def int
	switch err := c.db.Readers().QueryRowContext(ctx, q, args...).Scan(&id, &def); {
	case errors.Is(err, sql.ErrNoRows):
		return nil, "", notFound("snapshot " + string(snapshot.Kind) + ":" + snapshot.Name)
	case err != nil:
		return nil, "", err
	}
	afterKey, afterPath := "", ""
	if key != nil {
		afterKey, afterPath = key[0], key[1]
	}
	got, next, err := c.list(ctx, listFacts, p, `SELECT key, value, source_path, source_line, rule_id FROM facts
		WHERE snapshot_id = ? AND (key > ? OR (key = ? AND source_path > ?)) ORDER BY key, source_path LIMIT ?`,
		[]any{id, afterKey, afterKey, afterPath}, func(r *sql.Rows) (any, []string, error) {
			var f store.FactRecord
			var line sql.NullInt64
			if err := r.Scan(&f.Key, &f.Value, &f.SourcePath, &line, &f.RuleID); err != nil {
				return nil, nil, err
			}
			f.SourceLine = int(line.Int64)
			return f, []string{f.Key, f.SourcePath}, nil
		})
	return typed[store.FactRecord](got), next, err
}

// Signals implements store.ContentReader.
func (c *Contents) Signals(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]store.ContentSignals, error) {
	out := map[core.ContentOID]store.ContentSignals{}
	for chunk := range chunksOf(oids, chunkOIDs) {
		args := make([]any, len(chunk))
		for i, o := range chunk {
			args[i] = o.String()
		}
		rows, err := c.db.Readers().QueryContext(ctx, `SELECT content_oid, normalized_sha256, minhash, title, title_source
			FROM contents WHERE content_oid IN (`+placeholders(len(chunk))+`)`, args...)
		if err != nil {
			return nil, err
		}
		for rows.Next() {
			var s store.ContentSignals
			var oid string
			var mh []byte
			var title, src sql.NullString
			if err := rows.Scan(&oid, &s.NormalizedSHA256, &mh, &title, &src); err != nil {
				_ = rows.Close()
				return nil, err
			}
			o, err := core.ParseContentOID(oid)
			if err != nil {
				_ = rows.Close()
				return nil, err
			}
			s.MinHash, s.Title, s.TitleSource = DecodeMinHash(mh), title.String, src.String
			out[o] = s
		}
		if err := rows.Close(); err != nil {
			return nil, err
		}
	}
	return out, nil
}
