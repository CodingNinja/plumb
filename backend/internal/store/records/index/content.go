package index

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/binary"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
)

// Feed entity kinds the content store emits (S4): one row per written content, one per replaced facts set.
const (
	EntityContent = "content"
	EntityFacts   = "facts"
)

// LSH shape (§10.5): MinHash 32 bands of 4 rows, SimHash 4 bands of 16 bits.
const (
	minHashBands    = 32
	minHashRows     = 4
	simHashBands    = 4
	simHashBandBits = 16
)

// Contents is the SQLite implementation of store.ContentWriter and store.ContentReader for one repository's index.
type Contents struct {
	db   *infra.DB
	repo string
}

var (
	_ store.ContentWriter = (*Contents)(nil)
	_ store.ContentReader = (*Contents)(nil)
)

// NewContents returns the content store of repository repoID on db, which must be an opened index database with a
// writer lane; a read-only DB serves only the reader side. repoID is the repository the feed rows carry.
func NewContents(db *infra.DB, repoID string) (*Contents, error) {
	if db == nil || db.Kind() != infra.KindIndex {
		return nil, errors.New("index: need an open index database")
	}
	if repoID == "" {
		return nil, errors.New("index: need a repository id")
	}
	return &Contents{db: db, repo: repoID}, nil
}

// contentRecorder is the store.ContentTx handed to the caller's function: it checks and records the writes, which
// Update applies after the function returns.
type contentRecorder struct {
	steps []contentStep
	err   error
}

type contentStep struct {
	rows int
	run  func(*unit) error
}

var _ store.ContentTx = (*contentRecorder)(nil)

func (r *contentRecorder) fail(err error) error {
	if r.err == nil {
		r.err = err
	}
	return err
}

// Update implements store.ContentWriter.
func (c *Contents) Update(ctx context.Context, fn func(store.ContentTx) error) error {
	rec := &contentRecorder{}
	if err := fn(rec); err != nil {
		return err
	}
	if rec.err != nil {
		return rec.err
	}
	var pending []contentStep
	rows := 0
	flush := func() error {
		steps := pending
		pending, rows = nil, 0
		if len(steps) == 0 {
			return nil
		}
		return c.db.Update(ctx, func(tx *infra.Tx) error {
			u := &unit{tx: tx, repo: c.repo, snapshots: map[store.SnapshotKey]snapshotRow{}}
			for _, s := range steps {
				if err := s.run(u); err != nil {
					return err
				}
			}
			return nil
		})
	}
	for _, s := range rec.steps {
		if rows > 0 && rows+s.rows > store.ContentUnitRows {
			if err := flush(); err != nil {
				return err
			}
		}
		pending, rows = append(pending, s), rows+s.rows
		if rows >= store.ContentUnitRows {
			if err := flush(); err != nil {
				return err
			}
		}
	}
	return flush()
}

var (
	titleSources  = []string{"", "frontmatter", "h1", "setext", "filename", "adapter"}
	lineEndings   = []string{"lf", "crlf", "mixed", "cr"}
	parseStatuses = []string{"complete", "partial_timeout", "source_only"}
	linkKinds     = []string{"inline", "reference", "autolink", "image", "wikilink", "html", "path_mention", "symbol_mention", "url_mention", "command_mention", "import"}
)

func checkEnum(what, v string, allowed []string) error {
	if !slices.Contains(allowed, v) {
		return fmt.Errorf("index: unknown %s %q", what, v)
	}
	return nil
}

// normalized returns c with its defaults filled, or an error if it cannot be stored.
func normalizeContent(c *store.ContentRecord) (store.ContentRecord, error) {
	n := *c
	switch {
	case n.OID.IsZero():
		return n, errors.New("index: a content needs an oid")
	case n.AdapterID == "" || n.AdapterVersion < 1:
		return n, fmt.Errorf("index: content %s needs an adapter id and a version of at least 1", n.OID)
	case n.NormalizedSHA256 == "":
		return n, fmt.Errorf("index: content %s needs a normalized sha256", n.OID)
	case n.ParsedAt.IsZero():
		return n, fmt.Errorf("index: content %s needs a parse time", n.OID)
	case len(n.MinHash) != 0 && len(n.MinHash) != store.MinHashValues:
		return n, fmt.Errorf("index: content %s has %d minhash values, want %d or none", n.OID, len(n.MinHash), store.MinHashValues)
	case n.SourceParse == nil && len(n.Symbols) > 0:
		return n, fmt.Errorf("index: content %s has symbols but no source parse", n.OID)
	}
	if n.SourceEncoding == "" {
		n.SourceEncoding = "utf-8"
	}
	if n.LineEndings == "" {
		n.LineEndings = "lf"
	}
	if n.ParseStatus == "" {
		n.ParseStatus = "complete"
	}
	for _, e := range []error{
		checkEnum("title source", n.TitleSource, titleSources),
		checkEnum("line endings", n.LineEndings, lineEndings),
		checkEnum("parse status", n.ParseStatus, parseStatuses),
	} {
		if e != nil {
			return n, e
		}
	}
	seen := map[int]bool{}
	for i := range n.Sections {
		s := &n.Sections[i]
		if seen[s.Ordinal] {
			return n, fmt.Errorf("index: content %s has two sections with ordinal %d", n.OID, s.Ordinal)
		}
		seen[s.Ordinal] = true
	}
	for i := range n.Links {
		if err := checkEnum("link kind", n.Links[i].Kind, linkKinds); err != nil {
			return n, err
		}
	}
	return n, nil
}

// PutContent implements store.ContentTx.
func (r *contentRecorder) PutContent(c *store.ContentRecord) error {
	n, err := normalizeContent(c)
	if err != nil {
		return r.fail(err)
	}
	features := "[]"
	if len(n.StructureFeatures) > 0 {
		b, err := json.Marshal(n.StructureFeatures)
		if err != nil {
			return r.fail(err)
		}
		features = string(b)
	}
	n.Sections, n.Links, n.Symbols = slices.Clone(n.Sections), slices.Clone(n.Links), slices.Clone(n.Symbols)
	r.steps = append(r.steps, contentStep{rows: 1, run: func(u *unit) error { return putContent(u, &n, features) }})
	return nil
}

func putContent(u *unit, c *store.ContentRecord, features string) error {
	var minhash any
	if len(c.MinHash) > 0 {
		minhash = EncodeMinHash(c.MinHash)
	}
	var id int64
	err := u.tx.QueryRow(`INSERT INTO contents(content_oid, adapter_id, adapter_version, byte_size, line_count,
			word_count, title, title_source, first_paragraph, frontmatter, frontmatter_error, normalized_sha256,
			minhash, simhash, tasks_total, tasks_checked, has_mermaid, has_math, structure_features, hedge_density,
			source_encoding, line_endings, doc_language, is_generated, generated_reason, is_lfs_pointer, parse_status,
			parse_ms, parsed_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(content_oid) DO UPDATE SET adapter_id = excluded.adapter_id,
			adapter_version = excluded.adapter_version, byte_size = excluded.byte_size,
			line_count = excluded.line_count, word_count = excluded.word_count, title = excluded.title,
			title_source = excluded.title_source, first_paragraph = excluded.first_paragraph,
			frontmatter = excluded.frontmatter, frontmatter_error = excluded.frontmatter_error,
			normalized_sha256 = excluded.normalized_sha256, minhash = excluded.minhash, simhash = excluded.simhash,
			tasks_total = excluded.tasks_total, tasks_checked = excluded.tasks_checked,
			has_mermaid = excluded.has_mermaid, has_math = excluded.has_math,
			structure_features = excluded.structure_features, hedge_density = excluded.hedge_density,
			source_encoding = excluded.source_encoding, line_endings = excluded.line_endings,
			doc_language = excluded.doc_language,
			is_generated = CASE WHEN excluded.is_generated = 1 THEN 1 ELSE contents.is_generated END,
			generated_reason = COALESCE(excluded.generated_reason, contents.generated_reason),
			is_lfs_pointer = excluded.is_lfs_pointer, parse_status = excluded.parse_status,
			parse_ms = excluded.parse_ms, parsed_at = excluded.parsed_at
		RETURNING id`,
		c.OID.String(), c.AdapterID, c.AdapterVersion, c.ByteSize, c.LineCount, c.WordCount, nullStr(c.Title),
		nullStr(c.TitleSource), nullStr(c.FirstParagraph), nullStr(c.Frontmatter), nullStr(c.FrontmatterError),
		c.NormalizedSHA256, minhash, simhashValue(c.SimHash), c.TasksTotal, c.TasksChecked, boolInt(c.HasMermaid),
		boolInt(c.HasMath), features, c.HedgeDensity, c.SourceEncoding, c.LineEndings, nullStr(c.Language),
		boolInt(c.GeneratedReason != ""), nullStr(c.GeneratedReason), boolInt(c.IsLFSPointer), c.ParseStatus,
		c.ParseMS, c.ParsedAt.UTC().UnixMilli()).Scan(&id)
	if err != nil {
		return err
	}
	// Re-extraction: every child row of this content goes first; sections take their SimHash bands with them.
	for _, q := range []string{
		`DELETE FROM sections WHERE content_id = ?`, `DELETE FROM links WHERE content_id = ?`,
		`DELETE FROM minhash_bands WHERE content_id = ?`,
	} {
		if err := u.exec(q, id); err != nil {
			return err
		}
	}
	if err := u.exec(`DELETE FROM source_parses WHERE content_oid = ?`, c.OID.String()); err != nil {
		return err
	}
	if len(c.MinHash) > 0 {
		for band := range minHashBands {
			if err := u.exec(`INSERT INTO minhash_bands(band, bucket, content_id) VALUES (?, ?, ?)`,
				band, MinHashBucket(c.MinHash, band), id); err != nil {
				return err
			}
		}
	}
	for i := range c.Sections {
		if err := putSection(u, id, &c.Sections[i]); err != nil {
			return err
		}
	}
	for i := range c.Links {
		if err := putLink(u, id, &c.Links[i]); err != nil {
			return err
		}
	}
	if err := putSourceParse(u, c); err != nil {
		return err
	}
	hash, err := contentHash(u, c.OID)
	if err != nil {
		return err
	}
	return u.emit(EntityContent, c.OID.String(), ViewPrimary, store.OpUpsert, hash)
}

func putSection(u *unit, contentID int64, s *store.SectionRecord) error {
	parent := any(nil)
	if s.ParentOrdinal != store.NoParent {
		parent = s.ParentOrdinal
	}
	res, err := u.tx.Exec(`INSERT INTO sections(content_id, ordinal, parent_ordinal, level, heading, anchor,
			section_path, start_line, end_line, start_byte, end_byte, word_count, body_sha256, simhash)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		contentID, s.Ordinal, parent, s.Level, nullStr(s.Heading), nullStr(s.Anchor), s.Path, s.StartLine, s.EndLine,
		s.StartByte, s.EndByte, s.WordCount, s.BodySHA256, simhashValue(s.SimHash))
	if err != nil {
		return err
	}
	if s.SimHash == 0 {
		return nil
	}
	sectionID, err := res.LastInsertId()
	if err != nil {
		return err
	}
	for band := range simHashBands {
		if err := u.exec(`INSERT INTO simhash_bands(band, value, section_id) VALUES (?, ?, ?)`,
			band, SimHashBand(s.SimHash, band), sectionID); err != nil {
			return err
		}
	}
	return nil
}

func putLink(u *unit, contentID int64, l *store.LinkRecord) error {
	section := any(nil)
	if l.SectionOrdinal != store.NoParent {
		section = l.SectionOrdinal
	}
	return u.exec(`INSERT INTO links(content_id, section_ordinal, kind, raw, target_path, target_anchor,
			is_external, context_supersedes, line, col, start_byte, end_byte)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		contentID, section, l.Kind, l.Raw, nullStr(l.TargetPath), nullStr(l.TargetAnchor),
		boolInt(l.IsExternal), boolInt(l.ContextSupersedes), l.Line, l.Col, l.StartByte, l.EndByte)
}

func putSourceParse(u *unit, c *store.ContentRecord) error {
	sp := c.SourceParse
	if sp == nil {
		return nil
	}
	at := sp.ParsedAt
	if at.IsZero() {
		at = c.ParsedAt
	}
	if err := u.exec(`INSERT INTO source_parses(content_oid, language, extractor, symbol_count, parse_ms, parsed_at)
		VALUES (?, ?, ?, ?, ?, ?)`, c.OID.String(), sp.Language, sp.Extractor, sp.SymbolCount, sp.ParseMS,
		at.UTC().UnixMilli()); err != nil {
		return err
	}
	for i := range c.Symbols {
		s := &c.Symbols[i]
		var exported any
		if s.Exported != nil {
			exported = boolInt(*s.Exported)
		}
		if err := u.exec(`INSERT INTO code_symbols(content_oid, name, qualified_name, kind, container, start_line,
				end_line, signature, signature_hash, body_hash, doc_comment, is_exported)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.OID.String(), s.Name, s.QualifiedName, s.Kind,
			nullStr(s.Container), s.StartLine, s.EndLine, nullStr(s.Signature), nullStr(s.SignatureHash),
			nullStr(s.BodyHash), nullStr(s.DocComment), exported); err != nil {
			return err
		}
	}
	return nil
}

// contentHash is the feed's content hash of a stored content: it changes when the adapter version, the normalized
// text or the generated mark does, so a projection can skip a rewrite that changed none of them.
func contentHash(u *unit, oid core.ContentOID) (string, error) {
	var adapter, sum string
	var version int
	var reason *string
	err := u.tx.QueryRow(`SELECT adapter_id, adapter_version, normalized_sha256, generated_reason FROM contents
		WHERE content_oid = ?`, oid.String()).Scan(&adapter, &version, &sum, &reason)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s\x00%d\x00%s\x00", adapter, version, sum)
	if reason != nil {
		h.Write([]byte(*reason))
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// SetGenerated implements store.ContentTx.
func (r *contentRecorder) SetGenerated(oid core.ContentOID, reason string) error {
	if oid.IsZero() {
		return r.fail(errors.New("index: SetGenerated needs a content oid"))
	}
	r.steps = append(r.steps, contentStep{rows: 1, run: func(u *unit) error {
		res, err := u.tx.Exec(`UPDATE contents SET is_generated = ?, generated_reason = ? WHERE content_oid = ?`,
			boolInt(reason != ""), nullStr(reason), oid.String())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return notFound("content " + oid.String())
		}
		hash, err := contentHash(u, oid)
		if err != nil {
			return err
		}
		return u.emit(EntityContent, oid.String(), ViewPrimary, store.OpUpsert, hash)
	}})
	return nil
}

// DropUnreferenced implements store.ContentTx.
func (r *contentRecorder) DropUnreferenced(keep []core.ContentOID) error {
	oids := make([]string, 0, len(keep))
	for _, o := range keep {
		if o.IsZero() {
			return r.fail(errors.New("index: DropUnreferenced: zero content oid"))
		}
		oids = append(oids, o.String())
	}
	slices.Sort(oids)
	keepJSON, err := json.Marshal(slices.Compact(oids))
	if err != nil {
		return r.fail(err)
	}
	r.steps = append(r.steps, contentStep{rows: 1, run: func(u *unit) error { return dropUnreferenced(u, string(keepJSON)) }})
	return nil
}

func dropUnreferenced(u *unit, keepJSON string) error {
	type gone struct {
		id  int64
		oid string
	}
	drop, err := queryAll(u, func(rows *sql.Rows) (gone, error) {
		var g gone
		err := rows.Scan(&g.id, &g.oid)
		return g, err
	}, `SELECT c.id, c.content_oid FROM contents c
		WHERE NOT EXISTS (SELECT 1 FROM snapshot_files f WHERE f.content_oid = c.content_oid)
			AND NOT EXISTS (SELECT 1 FROM snapshot_documents d WHERE d.content_id = c.id)
			AND c.content_oid NOT IN (SELECT value FROM json_each(?))
		ORDER BY c.content_oid`, keepJSON)
	if err != nil {
		return err
	}
	for _, g := range drop {
		for _, q := range []string{
			`DELETE FROM sections WHERE content_id = ?`, `DELETE FROM links WHERE content_id = ?`,
			`DELETE FROM minhash_bands WHERE content_id = ?`, `DELETE FROM contents WHERE id = ?`,
		} {
			if err := u.exec(q, g.id); err != nil {
				return err
			}
		}
		if err := u.exec(`DELETE FROM source_parses WHERE content_oid = ?`, g.oid); err != nil {
			return err
		}
		if err := u.emit(EntityContent, g.oid, ViewPrimary, store.OpDelete, ""); err != nil {
			return err
		}
	}
	return nil
}

// ReplaceFacts implements store.ContentTx.
func (r *contentRecorder) ReplaceFacts(snapshot store.SnapshotKey, facts []store.FactRecord) error {
	if !snapshot.Kind.Valid() {
		return r.fail(fmt.Errorf("index: unknown snapshot kind %q", snapshot.Kind))
	}
	seen := map[[2]string]bool{}
	for i := range facts {
		f := &facts[i]
		k := [2]string{f.Key, f.SourcePath}
		if f.Key == "" || f.SourcePath == "" || f.RuleID == "" {
			return r.fail(errors.New("index: a fact needs a key, a source path and a rule id"))
		}
		if seen[k] {
			return r.fail(fmt.Errorf("index: two facts with key %q and source path %q", f.Key, f.SourcePath))
		}
		seen[k] = true
	}
	facts = slices.Clone(facts)
	r.steps = append(r.steps, contentStep{rows: max(1, len(facts)), run: func(u *unit) error {
		snap, err := u.snapshot(snapshot)
		if err != nil {
			return err
		}
		if err := u.exec(`DELETE FROM facts WHERE snapshot_id = ?`, snap.id); err != nil {
			return err
		}
		for i := range facts {
			f := &facts[i]
			line := any(nil)
			if f.SourceLine > 0 {
				line = f.SourceLine
			}
			if err := u.exec(`INSERT INTO facts(snapshot_id, key, value, source_path, source_line, rule_id)
				VALUES (?, ?, ?, ?, ?, ?)`, snap.id, f.Key, f.Value, f.SourcePath, line, f.RuleID); err != nil {
				return err
			}
		}
		id, view := string(snapshot.Kind)+":"+snapshot.Name, snapshot.ViewID()
		if snap.primary {
			view = ViewPrimary // the default snapshot's changes are the primary view's
		}
		if len(facts) == 0 {
			return u.emit(EntityFacts, id, view, store.OpDelete, "")
		}
		return u.emit(EntityFacts, id, view, store.OpUpsert, factsHash(facts))
	}})
	return nil
}

// factsHash is the hash of the facts in canonical (key, source path) order.
func factsHash(facts []store.FactRecord) string {
	sorted := slices.Clone(facts)
	slices.SortFunc(sorted, func(a, b store.FactRecord) int {
		if c := compareStr(a.Key, b.Key); c != 0 {
			return c
		}
		return compareStr(a.SourcePath, b.SourcePath)
	})
	h := sha256.New()
	for i := range sorted {
		f := &sorted[i]
		_, _ = fmt.Fprintf(h, "%s\x00%s\x00%s\x00%d\x00%s\x00", f.Key, f.Value, f.SourcePath, f.SourceLine, f.RuleID)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func compareStr(a, b string) int {
	switch {
	case a < b:
		return -1
	case a > b:
		return 1
	default:
		return 0
	}
}

// simhashValue stores a 64-bit SimHash as the INTEGER with the same bit pattern; zero means none (NULL).
func simhashValue(v uint64) any {
	if v == 0 {
		return nil
	}
	return int64(v) //nolint:gosec // G115: the bit pattern is the point.
}

// EncodeMinHash is the stored layout of a MinHash signature: each value as 4 little-endian bytes, in order.
func EncodeMinHash(v []uint32) []byte {
	b := make([]byte, 0, 4*len(v))
	for _, x := range v {
		b = binary.LittleEndian.AppendUint32(b, x)
	}
	return b
}

// DecodeMinHash reverses EncodeMinHash; it returns nil if b is not store.MinHashValues values long.
func DecodeMinHash(b []byte) []uint32 {
	if len(b) != 4*store.MinHashValues {
		return nil
	}
	v := make([]uint32, store.MinHashValues)
	for i := range v {
		v[i] = binary.LittleEndian.Uint32(b[4*i:])
	}
	return v
}

// MinHashBucket is band's bucket: 64-bit FNV-1a over the band's 4 values as little-endian bytes, as the INTEGER
// with that bit pattern.
func MinHashBucket(v []uint32, band int) int64 {
	const offset, prime = 14695981039346656037, 1099511628211
	h := uint64(offset)
	for _, x := range v[band*minHashRows : (band+1)*minHashRows] {
		for i := range 4 {
			h = (h ^ uint64(x>>(8*i)&0xff)) * prime
		}
	}
	return int64(h) //nolint:gosec // G115: the bit pattern is the point.
}

// SimHashBand is the 16-bit value of band (0 = lowest bits) of a SimHash.
func SimHashBand(v uint64, band int) int64 {
	return int64((v >> (simHashBandBits * band)) & (1<<simHashBandBits - 1))
}
