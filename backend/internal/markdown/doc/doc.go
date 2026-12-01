// Package doc holds the value types of one parsed Markdown document: the
// ParsedDocument that markdown/parse builds from a content's bytes (APP_DESIGN
// §10.3) and every record inside it (sections, anchors, links and mentions,
// code blocks, math, prose text blocks, claim candidates, directives and
// epistemic labels).
//
// The package is data only. Values are plain structs and string enums, safe to
// share between goroutines once built, and they marshal deterministically with
// json/v2 (every collection is a slice in document order; no maps). Every
// SourceRange refers to the ORIGINAL file bytes (decisions/m3a-01-source-ranges-unit.md).
//
// Keys that need a doc_uid (claim_key, directive_key, APP_DESIGN §9.1.1) are
// not stored here: a parse is per content OID and knows no doc_uid. The
// records carry the normalised text the key is hashed from, and the callers in
// markdown/claims and markdown/directives compute the key with the DocUID as
// an argument.
package doc
