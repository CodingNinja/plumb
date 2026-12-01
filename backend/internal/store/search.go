package store

import (
	"context"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
)

// The limits of SearchIndex.Search (S10): the default page and the most hits one query returns.
const (
	SearchDefaultLimit = 10
	SearchMaxLimit     = 100
)

// SearchSnippetMax is the most characters (runes) of a SearchHit.Snippet.
const SearchSnippetMax = 240

// Search hit kinds, and the values of SearchQuery.Kinds.
const (
	SearchKindDoc     = "doc"
	SearchKindSection = "section"
)

// SearchIndex is the exact-search projection of one repository's index (AM1 S2, S3): the text of every content's
// sections and its path and title, indexed for full text. It is separate from the data interfaces: search may lag
// the data, is never joined to it in one statement, and never shares a transaction with it. Rows are
// content-addressed (one set per content oid), so which of them a snapshot can see is the caller's filter, not
// something the index knows. Callers reach it through kit.As on the repository's index handle.
//
// Hits carry natural keys only (content oid, ordinal, path); no row id leaves the store (S8).
type SearchIndex interface {
	// Projected returns the members of oids that already have projection rows. At most MaxLimit oids are
	// accepted. Callers project the contents of a snapshot that are not in the result: content rows never
	// change, so projecting again is an idempotent replay.
	Projected(ctx context.Context, oids []core.ContentOID) (map[core.ContentOID]bool, error)
	// ProjectContent replaces the content's projection rows with t, in one projection transaction that is never
	// the data's transaction. An unknown content, or a section ordinal the content does not have, fails with
	// ErrNotFound and writes nothing.
	ProjectContent(ctx context.Context, t SectionTexts) error
	// Search returns at most q.Limit hits, best first. User text is data, never FTS syntax: each word matches the
	// start of a word ("palet" finds "palette"), text in double quotes is an exact phrase, and a query without a word
	// returns no hits. Every word must occur, unless q.AnyWords.
	Search(ctx context.Context, q SearchQuery) ([]SearchHit, error)
	// Names returns the names (path, title and section headings) of those of oids that are projected, for a name
	// index (decisions/b2-33-fuzzy-search.md); contents without projection rows are absent. At most MaxLimit oids.
	Names(ctx context.Context, oids []core.ContentOID) ([]ContentNames, error)
	// Rebuild clears every projection row. Callers project again (catch-up over the snapshot's contents).
	Rebuild(ctx context.Context) error
}

// SectionTexts is the searchable text of one content: its path and title, and the text of its sections.
type SectionTexts struct {
	OID      core.ContentOID
	Path     string
	Title    string
	Sections []SectionText
}

// SectionText is the text of one section: Body is the section's own text, without its heading line.
type SectionText struct {
	Ordinal int
	Heading string
	Body    string
}

// SearchQuery asks for hits.
type SearchQuery struct {
	Text string
	// Kinds limits the hits to SearchKindDoc (path or title contains the text) and/or SearchKindSection (the
	// text of a section); empty means both.
	Kinds []string
	// PathPrefix keeps only hits whose path starts with it.
	PathPrefix string
	// Limit is the most hits: 0 or less means SearchDefaultLimit, and more than SearchMaxLimit is clamped.
	Limit int
	// AnyWords asks for sections holding at least one of the words, ranked by full-text weight (more and rarer
	// words first): the fallback after an every-word search found too little. Doc hits ignore it.
	AnyWords bool
}

// TextRange is matched runes [Start, End) of a snippet.
type TextRange struct{ Start, End int }

// ContentNames are the names of one projected content.
type ContentNames struct {
	OID      core.ContentOID
	Path     string
	Title    string
	Headings []SectionName
}

// SectionName is one section's heading and first line.
type SectionName struct {
	Ordinal int
	Heading string
	Line    int
}

// SearchHit is one hit. Score is higher for a better match and comparable within one result only.
type SearchHit struct {
	Kind    string
	OID     core.ContentOID
	Path    string
	Title   string
	Ordinal int    // sections only
	Heading string // sections only
	Snippet string // at most SearchSnippetMax characters, plain text
	// SnippetRanges are the snippet's matched runes, sorted (for a prefix word, the typed part of the word).
	SnippetRanges []TextRange
	Line          int // sections only: the section's first line
	Score         float64
	Terms         []string // the query's words, lower-cased
}

// SearchPicks is the search learning of knowledge.recordPick (decisions/b2-33-fuzzy-search.md): which hit the user
// opened for which typed query, per repository, kept in cache.sqlite (never the ledger). Like Alfred's knowledge, a
// pick counts for every prefix of the query it was made with, so typing the start of it again finds it.
type SearchPicks interface {
	// RecordPick adds one pick of p.ItemID under every prefix of p.Query (normalised by PickQuery, at most
	// PickQueryMax runes) at p.LastAt. Each prefix keeps its PicksPerQuery most recent items.
	RecordPick(ctx context.Context, p SearchPick) error
	// Picks returns the items picked under exactly this query prefix (PickQuery normalises it), most recent first.
	Picks(ctx context.Context, repoID, query string) ([]SearchPick, error)
}

// The bounds of SearchPicks.
const (
	PickQueryMax  = 48
	PicksPerQuery = 20
)

// SearchPick is one remembered pick.
type SearchPick struct {
	RepoID, Query, ItemID, Kind string
	Count                       int
	LastAt                      time.Time
}

// PickQuery is the normal form of a query for picks: lower case, single spaces, trimmed, at most PickQueryMax runes.
func PickQuery(q string) string {
	s := strings.Join(strings.Fields(strings.ToLower(q)), " ")
	if r := []rune(s); len(r) > PickQueryMax {
		s = strings.TrimSpace(string(r[:PickQueryMax]))
	}
	return s
}
