package doc

import (
	"errors"
	"fmt"
	"slices"
)

// ErrInvalid is wrapped by every Validate error in this package and in the other content contract packages.
var ErrInvalid = errors.New("invalid value")

// CheckEnum returns nil when v is one of all, otherwise an error wrapping
// ErrInvalid that names the enum. The other contract packages use it for
// their own string enums.
func CheckEnum[T ~string](name string, v T, all []T) error {
	if slices.Contains(all, v) {
		return nil
	}
	return fmt.Errorf("%s %q: %w", name, string(v), ErrInvalid)
}

// Encoding is the detected encoding of the original bytes (contents.source_encoding, APP_DESIGN §10.17).
type Encoding string

// The encodings markdown/text detects.
const (
	EncodingUTF8    Encoding = "utf-8"
	EncodingUTF8BOM Encoding = "utf-8-bom"
	EncodingUTF16LE Encoding = "utf-16le"
	EncodingUTF16BE Encoding = "utf-16be"
	EncodingLatin1  Encoding = "latin1"
)

// Encodings lists every Encoding.
func Encodings() []Encoding {
	return []Encoding{EncodingUTF8, EncodingUTF8BOM, EncodingUTF16LE, EncodingUTF16BE, EncodingLatin1}
}

// Validate reports whether e is a known encoding.
func (e Encoding) Validate() error { return CheckEnum("encoding", e, Encodings()) }

// LineEndings is the line terminator style of the original bytes (contents.line_endings).
type LineEndings string

// The values of the contents.line_endings CHECK.
const (
	LineEndingsLF    LineEndings = "lf"
	LineEndingsCRLF  LineEndings = "crlf"
	LineEndingsMixed LineEndings = "mixed"
	LineEndingsCR    LineEndings = "cr"
)

// AllLineEndings lists every LineEndings value.
func AllLineEndings() []LineEndings {
	return []LineEndings{LineEndingsLF, LineEndingsCRLF, LineEndingsMixed, LineEndingsCR}
}

// Validate reports whether l is a known line-ending style.
func (l LineEndings) Validate() error { return CheckEnum("line endings", l, AllLineEndings()) }

// ParseStatus says how much of a content was parsed (contents.parse_status).
type ParseStatus string

// The values of the contents.parse_status CHECK.
const (
	// ParseComplete: the whole document was parsed.
	ParseComplete ParseStatus = "complete"
	// ParsePartialTimeout: the work budget or the context deadline ran out; the records
	// cover a prefix of the document.
	ParsePartialTimeout ParseStatus = "partial_timeout"
	// ParseSourceOnly: the document was not parsed (too large); only content-level facts are set.
	ParseSourceOnly ParseStatus = "source_only"
)

// ParseStatuses lists every ParseStatus.
func ParseStatuses() []ParseStatus {
	return []ParseStatus{ParseComplete, ParsePartialTimeout, ParseSourceOnly}
}

// Validate reports whether s is a known parse status.
func (s ParseStatus) Validate() error { return CheckEnum("parse status", s, ParseStatuses()) }

// TitleSource says where a content's title came from (contents.title_source).
type TitleSource string

// The values of the contents.title_source CHECK.
const (
	TitleFromFrontmatter TitleSource = "frontmatter"
	TitleFromH1          TitleSource = "h1"
	TitleFromSetext      TitleSource = "setext"
	TitleFromFilename    TitleSource = "filename"
	TitleFromAdapter     TitleSource = "adapter"
)

// TitleSources lists every TitleSource.
func TitleSources() []TitleSource {
	return []TitleSource{TitleFromFrontmatter, TitleFromH1, TitleFromSetext, TitleFromFilename, TitleFromAdapter}
}

// Validate reports whether s is a known title source.
func (s TitleSource) Validate() error { return CheckEnum("title source", s, TitleSources()) }

// GeneratedReason says why a content counts as generated (contents.generated_reason). The
// empty value means not generated. Only GeneratedMarker can be detected from the bytes alone;
// the other two need the snapshot (M3b).
type GeneratedReason string

// The values of contents.generated_reason.
const (
	NotGenerated               GeneratedReason = ""
	GeneratedLinguist          GeneratedReason = "linguist-generated"
	GeneratedTemplateSignature GeneratedReason = "template-signature"
	GeneratedMarker            GeneratedReason = "marker"
)

// GeneratedReasons lists every GeneratedReason, NotGenerated included.
func GeneratedReasons() []GeneratedReason {
	return []GeneratedReason{NotGenerated, GeneratedLinguist, GeneratedTemplateSignature, GeneratedMarker}
}

// Validate reports whether r is a known reason (or NotGenerated).
func (r GeneratedReason) Validate() error {
	return CheckEnum("generated reason", r, GeneratedReasons())
}

// Basis is the provenance of a record (BUILD_PROMPT never-break rule 4). M3a emits only
// BasisObserved and BasisInferred; the other values exist because the tables allow them.
type Basis string

// The basis values of the claims, decisions and ideas CHECKs (claims allow only observed and hypothesis).
const (
	BasisObserved   Basis = "observed"
	BasisInferred   Basis = "inferred"
	BasisHypothesis Basis = "hypothesis"
	BasisAttested   Basis = "attested"
)

// Bases lists every Basis.
func Bases() []Basis { return []Basis{BasisObserved, BasisInferred, BasisHypothesis, BasisAttested} }

// Validate reports whether b is a known basis.
func (b Basis) Validate() error { return CheckEnum("basis", b, Bases()) }
