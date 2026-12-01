package store

import (
	"context"
	"time"

	"plumb.app/backend/internal/core"
)

// ContentUnitRows is the most contents a backend writes in one unit of a bulk write (AM1 §12 S10, S31). A content
// counts as one row however many sections, links and symbols it has; a step is never split.
const ContentUnitRows = 500

// MinHashValues is the number of values in a stored MinHash signature (§10.5: MinHash 128).
const MinHashValues = 128

// AnchorMinHashValues is how many leading MinHash values a ledger anchor keeps (§9.4 doc_anchors).
const AnchorMinHashValues = 16

// AnchorPrefix returns the ledger anchor's MinHash prefix of a stored signature: its first AnchorMinHashValues
// values. A stored value is already the HIGH 32 bits of a 64-bit mixer output (decisions/m1-01-minhash-mixers.md),
// so the prefix is the HIGH 32 bits of the first 16 64-bit values. It returns nil for a signature of any other length.
func AnchorPrefix(minhash []uint32) []uint32 {
	if len(minhash) != MinHashValues {
		return nil
	}
	return append([]uint32(nil), minhash[:AnchorMinHashValues]...)
}

// NoParent is SectionRecord.ParentOrdinal and LinkRecord.SectionOrdinal for "none".
const NoParent = -1

// ContentWriter writes the per-content records of one repository's index: contents, sections, their SimHash and
// MinHash bands, links, source parses, code symbols and facts. Rows are content-addressed (keyed by the content's git
// blob oid) and versioned by the adapter that produced them (S26): re-extracting a content replaces all its child
// rows in the same unit, so a run can be repeated. Every write appends one change-feed row per content, or per
// facts snapshot, in the same unit (S4); child rows never get feed rows of their own. The search tables
// (section_text, fts_*) are projections fed from the feed (S2, S3) and are never written here.
type ContentWriter interface {
	// Update runs fn, which records writes on the ContentTx, and then applies them in order in units of at most
	// ContentUnitRows contents, each atomic with its feed rows and applied on the repository's writer lane (S31).
	// If fn returns an error, or a call on the ContentTx rejects its input, nothing is written. A write of up to
	// ContentUnitRows contents is one unit and so all or nothing; a larger one can stop between units, leaving the
	// earlier ones applied. Every write is idempotent, so a re-run completes it.
	Update(ctx context.Context, fn func(ContentTx) error) error
}

// ContentTx is the write handle of one ContentWriter.Update. It is valid only until fn returns, and nothing is
// read inside it. Feed entities: "content" (entity id the content oid, content hash the hash of its adapter
// id, adapter version and normalized_sha256, plus its generated reason) and "facts" (entity id the snapshot's
// SnapshotKey, view id its ViewID). Both use view "primary" for content; the facts view is the snapshot's.
type ContentTx interface {
	// PutContent adds the content or replaces it by oid, together with every child row: sections, bands, links,
	// the source parse and its symbols are all deleted and written again from c. A stored generated reason is
	// kept when c has none.
	PutContent(c *ContentRecord) error
	// SetGenerated marks a stored content as generated with the given reason (linguist-generated,
	// template-signature, marker); an empty reason clears the mark. An unknown oid fails with ErrNotFound when
	// the write is applied.
	SetGenerated(oid core.ContentOID, reason string) error
	// ReplaceFacts makes the stored facts of the snapshot exactly facts. An unknown snapshot fails with
	// ErrNotFound when the write is applied.
	ReplaceFacts(snapshot SnapshotKey, facts []FactRecord) error
	// DropUnreferenced deletes every stored content, with its child rows and source parse, that no snapshot file
	// and no snapshot document references and whose oid keep does not name (the historical blobs the run still
	// needs): blobs that edits, renames, deletions and moved refs left behind, which a cold index of the same state
	// would not hold. One OpDelete feed row per dropped content.
	DropUnreferenced(keep []core.ContentOID) error
}

// ContentReader reads what ContentWriter wrote. Lists take a Page (S9, S10) and return the cursor of the next
// page, empty after the last. It never returns row ids (S8).
type ContentReader interface {
	// Content returns the content's row and source parse; Sections, Links and Symbols are nil (they are paged:
	// use the list methods). An unknown oid fails with ErrNotFound.
	Content(ctx context.Context, oid core.ContentOID) (ContentRecord, error)
	// NeedsExtraction returns, in the order given and without repeats, the oids that have no stored row or a row
	// extracted by an older version of the adapter (S26). A row of another adapter id counts as needing
	// extraction too; a newer stored version does not.
	NeedsExtraction(ctx context.Context, oids []core.ContentOID, adapter AdapterVersion) ([]core.ContentOID, error)
	// Sections lists a content's sections by ordinal.
	Sections(ctx context.Context, oid core.ContentOID, page Page) ([]SectionRecord, Cursor, error)
	// Links lists a content's links by ordinal; Link.Key is the link's natural id.
	Links(ctx context.Context, oid core.ContentOID, page Page) ([]LinkRecord, Cursor, error)
	// LinksTargeting lists the links, over all contents, whose target path as written is path (the links_target
	// index), by content oid then ordinal. A relative target is relative to wherever the content sits, so reverse
	// invalidation reads LinkResolutionReader.InboundSources instead.
	LinksTargeting(ctx context.Context, path string, page Page) ([]LinkRecord, Cursor, error)
	// Symbols lists a content's code symbols in the adapter's order.
	Symbols(ctx context.Context, oid core.ContentOID, page Page) ([]SymbolRecord, Cursor, error)
	// SymbolsNamed lists the code symbols called name (code_symbols_name), by content oid, then the adapter's order.
	// Symbol mentions resolve against this data, never against the search index (S2).
	SymbolsNamed(ctx context.Context, name string, page Page) ([]SymbolRecord, Cursor, error)
	// Facts lists a snapshot's facts by key, then source path. An unknown snapshot fails with ErrNotFound.
	Facts(ctx context.Context, snapshot SnapshotKey, page Page) ([]FactRecord, Cursor, error)
	// Signals returns the lineage and re-attachment signals of the stored contents among oids; unknown oids are
	// absent from the result. At most MaxLimit oids are accepted.
	Signals(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]ContentSignals, error)
}

// AdapterVersion names an adapter and its version (S26).
type AdapterVersion struct {
	ID      string
	Version int
}

// ContentFeature is one named value of a content's structure feature vector.
type ContentFeature struct {
	Name  string
	Value float64
}

// ContentRecord is a contents row with, when written, its children. Enumerated fields hold the §9.2 CHECK values
// as text. A zero SimHash means none (it is stored as NULL); MinHash is empty or MinHashValues long.
type ContentRecord struct {
	OID                      core.ContentOID
	AdapterID                string
	AdapterVersion           int
	ByteSize, LineCount      int
	WordCount                int
	Title                    string
	TitleSource              string // frontmatter, h1, setext, filename, adapter, or ""
	FirstParagraph           string
	Frontmatter              string // JSON, "" when there is none
	FrontmatterError         string
	NormalizedSHA256         string
	MinHash                  []uint32
	SimHash                  uint64
	TasksTotal, TasksChecked int
	HasMermaid, HasMath      bool
	StructureFeatures        []ContentFeature
	HedgeDensity             float64
	SourceEncoding           string // utf-8 when empty
	LineEndings              string // lf when empty
	Language                 string // BCP 47, "" if unknown
	GeneratedReason          string // "" if not generated
	IsLFSPointer             bool
	ParseStatus              string // complete when empty
	ParseMS                  float64
	ParsedAt                 time.Time // required; UTC milliseconds are stored
	Sections                 []SectionRecord
	Links                    []LinkRecord
	Symbols                  []SymbolRecord
	SourceParse              *SourceParseRecord
}

// SectionRecord is a sections row. ParentOrdinal is NoParent for a top-level section; a zero SimHash means none.
type SectionRecord struct {
	Ordinal, ParentOrdinal, Level int
	Heading, Anchor, Path         string
	StartLine, EndLine            int
	StartByte, EndByte            int
	WordCount                     int
	BodySHA256                    string
	SimHash                       uint64
}

// LinkKey is the natural id of a link: its content and its position in the adapter's link order (S8).
type LinkKey struct {
	ContentOID core.ContentOID
	Ordinal    int
}

// LinkRecord is a links row. On write Key.ContentOID is ignored and the ordinal is the position in the content's
// Links; on read both are set. SectionOrdinal is NoParent for a link outside every section.
type LinkRecord struct {
	Key            LinkKey
	SectionOrdinal int
	Kind           string
	Raw            string
	// TargetPath is the target as written (linkres.Written): "/" first when root-relative, else relative to the
	// directory of the document holding the content; "" for no path. Resolution is per snapshot (link_resolutions).
	TargetPath        string
	TargetAnchor      string
	IsExternal        bool
	ContextSupersedes bool
	Line, Col         int
	StartByte         int
	EndByte           int
}

// SourceParseRecord is a source_parses row (the content_oid is the owning content's).
type SourceParseRecord struct {
	Language    string
	Extractor   string // "ts:swift@3", "heuristic@1"
	SymbolCount int
	ParseMS     float64
	ParsedAt    time.Time
}

// SymbolRecord is a code_symbols row. Exported is nil when it cannot be told. On read ContentOID is set.
type SymbolRecord struct {
	ContentOID                         core.ContentOID
	Name, QualifiedName, Kind          string
	Container                          string
	StartLine, EndLine                 int
	Signature, SignatureHash, BodyHash string
	DocComment                         string
	Exported                           *bool
}

// FactRecord is a facts row of one snapshot. SourceLine is 0 when the fact comes from the file's presence.
type FactRecord struct {
	Key, Value, SourcePath string
	SourceLine             int
	RuleID                 string
}

// ContentSignals are the stored signals lineage and re-attachment compare (§9.1.2, §10.8).
type ContentSignals struct {
	NormalizedSHA256 string
	MinHash          []uint32
	Title            string
	TitleSource      string
}
