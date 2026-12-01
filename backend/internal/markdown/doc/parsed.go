package doc

// NoSection is the SectionOrdinal of a record outside every section, and the
// Parent of a section without one. Ordinal 0 is the level-0 preamble, so it
// cannot mean "none".
const NoSection = -1

// ParsedDocument is the result of one parse of one content (APP_DESIGN §10.3):
// a pure function of the bytes, the path and the parse options. Collections
// are in document order (by Range.StartByte).
type ParsedDocument struct {
	// Encoding and BOMLength describe the original bytes; BOMLength is 0, 2 or 3.
	Encoding    Encoding    `json:"encoding"`
	BOMLength   int         `json:"bom_length"`
	LineEndings LineEndings `json:"line_endings"`
	ParseStatus ParseStatus `json:"parse_status"`

	// ByteSize is the length of the original bytes; LineCount counts original
	// lines; WordCount counts words of the plain prose (contents row).
	ByteSize  int `json:"byte_size"`
	LineCount int `json:"line_count"`
	WordCount int `json:"word_count"`

	// Frontmatter is nil when the document has none. FrontmatterError holds
	// the reader's message when the block is present but malformed (an info
	// finding, never fatal); Frontmatter then still carries the Range.
	Frontmatter      *Frontmatter `json:"frontmatter"`
	FrontmatterError string       `json:"frontmatter_error"`

	Title       string      `json:"title"`
	TitleSource TitleSource `json:"title_source"`
	// FirstParagraph is the first prose paragraph's plain text, at most 600 characters.
	FirstParagraph string `json:"first_paragraph"`

	Sections   []Section   `json:"sections"`
	Anchors    []Anchor    `json:"anchors"`
	Links      []Link      `json:"links"`
	CodeBlocks []CodeBlock `json:"code_blocks"`
	Math       []Math      `json:"math"`
	// TextBlocks are the prose blocks: the input of claims and directives.
	TextBlocks      []TextBlock      `json:"text_blocks"`
	Claims          []Claim          `json:"claims"`
	Directives      []Directive      `json:"directives"`
	EpistemicLabels []EpistemicLabel `json:"epistemic_labels"`

	// Language is the dominant language as a BCP 47 tag ("en", "de", "ja"), or
	// "" when undetermined (contents.doc_language).
	Language string `json:"language"`
	// Generated is GeneratedMarker when a generated-file marker was found, else NotGenerated.
	Generated GeneratedReason `json:"generated"`
}

// TaskCounts counts GFM task list items (`- [ ]`, `- [x]`).
type TaskCounts struct {
	Total   int `json:"total"`
	Checked int `json:"checked"`
}

// Section is a heading and the blocks up to the next heading of the same or a
// higher level (sections row). Ordinal 0 with Level 0 is the preamble before
// the first heading, present only when it holds content.
type Section struct {
	Ordinal int `json:"ordinal"`
	// Parent is the ordinal of the enclosing section, or NoSection.
	Parent int `json:"parent"`
	// Level is 0 for the preamble, otherwise 1-6.
	Level   int    `json:"level"`
	Heading string `json:"heading"`
	// Anchor is the slug of the heading ("" for the preamble).
	Anchor string `json:"anchor"`
	// Path is the ancestors' headings and this heading joined with " › ".
	Path string `json:"path"`
	// Range spans the whole section; HeadingRange only the heading line(s).
	Range        SourceRange `json:"range"`
	HeadingRange SourceRange `json:"heading_range"`
	WordCount    int         `json:"word_count"`
	// BodySHA256 is the lowercase hex SHA-256 of the section's normalised body.
	BodySHA256 string `json:"body_sha256"`
	// SimHash is the section's 64-bit simhash, 0 until markdown/fingerprint sets it.
	SimHash uint64     `json:"simhash"`
	Tasks   TaskCounts `json:"tasks"`
}

// AnchorSource says how an anchor was defined.
type AnchorSource string

// Anchor sources (APP_DESIGN §10.3).
const (
	AnchorHeading  AnchorSource = "heading"   // GitHub slug of a heading
	AnchorCustomID AnchorSource = "custom_id" // {#custom-id}
	AnchorHTMLName AnchorSource = "html_name" // <a name="...">
	AnchorHTMLID   AnchorSource = "html_id"   // id="..." on an HTML element
)

// AnchorSources lists every AnchorSource.
func AnchorSources() []AnchorSource {
	return []AnchorSource{AnchorHeading, AnchorCustomID, AnchorHTMLName, AnchorHTMLID}
}

// Validate reports whether s is a known anchor source.
func (s AnchorSource) Validate() error { return CheckEnum("anchor source", s, AnchorSources()) }

// Anchor is a link target inside the document.
type Anchor struct {
	Slug           string       `json:"slug"`
	Source         AnchorSource `json:"source"`
	SectionOrdinal int          `json:"section_ordinal"`
	Range          SourceRange  `json:"range"`
}

// LinkKind is exactly the links.kind CHECK.
type LinkKind string

// The values of the links.kind CHECK (APP_DESIGN §9.1).
const (
	LinkInline         LinkKind = "inline"
	LinkReference      LinkKind = "reference"
	LinkAutolink       LinkKind = "autolink"
	LinkImage          LinkKind = "image"
	LinkWikilink       LinkKind = "wikilink"
	LinkHTML           LinkKind = "html"
	LinkPathMention    LinkKind = "path_mention"
	LinkSymbolMention  LinkKind = "symbol_mention"
	LinkURLMention     LinkKind = "url_mention"
	LinkCommandMention LinkKind = "command_mention"
	LinkImport         LinkKind = "import"
)

// LinkKinds lists every LinkKind in the order of the CHECK.
func LinkKinds() []LinkKind {
	return []LinkKind{
		LinkInline, LinkReference, LinkAutolink, LinkImage, LinkWikilink, LinkHTML,
		LinkPathMention, LinkSymbolMention, LinkURLMention, LinkCommandMention, LinkImport,
	}
}

// Validate reports whether k is a known link kind.
func (k LinkKind) Validate() error { return CheckEnum("link kind", k, LinkKinds()) }

// IsMention reports whether k is one of the structural mention kinds (not written as a real link).
func (k LinkKind) IsMention() bool {
	switch k {
	case LinkPathMention, LinkSymbolMention, LinkURLMention, LinkCommandMention:
		return true
	case LinkInline, LinkReference, LinkAutolink, LinkImage, LinkWikilink, LinkHTML, LinkImport:
		return false
	}
	return false
}

// Link is a link or a mention (links row). Resolution against the snapshot's
// file tree is M3b's job; a parse only splits and cleans the destination.
type Link struct {
	Kind           LinkKind `json:"kind"`
	SectionOrdinal int      `json:"section_ordinal"`
	// Raw is the source text of the link or mention as written.
	Raw string `json:"raw"`
	// Destination is the URL, path or name as written (after unescaping).
	Destination string `json:"destination"`
	// Text is the link text, image alt text or wikilink alias.
	Text string `json:"text"`
	// TargetPath is the repo-relative path the destination names, resolved
	// against the document's directory and cleaned; "" for external links,
	// pure fragments and mentions that name no path.
	TargetPath string `json:"target_path"`
	// TargetAnchor is the fragment without "#", or "".
	TargetAnchor string `json:"target_anchor"`
	IsExternal   bool   `json:"is_external"`
	// ContextSupersedes is set when the surrounding sentence matches
	// supersed|replac|obsolet|deprecat|see instead.
	ContextSupersedes bool        `json:"context_supersedes"`
	Range             SourceRange `json:"range"`
}

// CodeBlock is a fenced or indented code block.
type CodeBlock struct {
	SectionOrdinal int `json:"section_ordinal"`
	// Info is the whole info string ("" for indented blocks); Language its first word, lowercased.
	Info     string `json:"info"`
	Language string `json:"language"`
	Fenced   bool   `json:"fenced"`
	// IsMermaid is set for ```mermaid blocks.
	IsMermaid bool `json:"is_mermaid"`
	// Text is the block's content as UTF-8 with LF line endings.
	Text string `json:"text"`
	// Range spans the whole block, fences included; ContentRange only the content lines.
	Range        SourceRange `json:"range"`
	ContentRange SourceRange `json:"content_range"`
}

// MathSyntax says how a math span was written.
type MathSyntax string

// Math syntaxes (APP_DESIGN §10.3).
const (
	MathFence        MathSyntax = "fence"         // ```math
	MathDoubleDollar MathSyntax = "double_dollar" // $$…$$
	MathDollar       MathSyntax = "dollar"        // inline $…$
)

// MathSyntaxes lists every MathSyntax.
func MathSyntaxes() []MathSyntax { return []MathSyntax{MathFence, MathDoubleDollar, MathDollar} }

// Validate reports whether s is a known math syntax.
func (s MathSyntax) Validate() error { return CheckEnum("math syntax", s, MathSyntaxes()) }

// Math is a math block or inline math span (never inside code).
type Math struct {
	SectionOrdinal int        `json:"section_ordinal"`
	Syntax         MathSyntax `json:"syntax"`
	Display        bool       `json:"display"`
	// TeX is the source between the delimiters.
	TeX   string      `json:"tex"`
	Range SourceRange `json:"range"`
}

// TextBlockKind is the Markdown block a TextBlock came from.
type TextBlockKind string

// Text block kinds.
const (
	TextParagraph  TextBlockKind = "paragraph"
	TextHeading    TextBlockKind = "heading"
	TextListItem   TextBlockKind = "list_item"
	TextBlockQuote TextBlockKind = "block_quote"
	TextTableCell  TextBlockKind = "table_cell"
)

// TextBlockKinds lists every TextBlockKind.
func TextBlockKinds() []TextBlockKind {
	return []TextBlockKind{TextParagraph, TextHeading, TextListItem, TextBlockQuote, TextTableCell}
}

// Validate reports whether k is a known text block kind.
func (k TextBlockKind) Validate() error { return CheckEnum("text block kind", k, TextBlockKinds()) }

// SpanKind is the inline origin of a run of plain text.
type SpanKind string

// Span kinds.
const (
	SpanText SpanKind = "text" // ordinary prose, emphasis and strong included
	SpanCode SpanKind = "code" // a code span's content
	SpanLink SpanKind = "link" // link or image text
)

// SpanKinds lists every SpanKind.
func SpanKinds() []SpanKind { return []SpanKind{SpanText, SpanCode, SpanLink} }

// Validate reports whether k is a known span kind.
func (k SpanKind) Validate() error { return CheckEnum("span kind", k, SpanKinds()) }

// TextSpan maps the bytes [TextStart, TextEnd) of a TextBlock's Text to the
// original source bytes they came from.
type TextSpan struct {
	TextStart int         `json:"text_start"`
	TextEnd   int         `json:"text_end"`
	Kind      SpanKind    `json:"kind"`
	Source    SourceRange `json:"source"`
}

// TextBlock is one prose block reduced to plain text, with spans back to the
// source: the input of claim and directive extraction. Text is UTF-8 with
// markup removed; soft line breaks become single spaces.
type TextBlock struct {
	Kind           TextBlockKind `json:"kind"`
	SectionOrdinal int           `json:"section_ordinal"`
	Text           string        `json:"text"`
	// Spans cover Text in order without overlap; bytes of Text not covered
	// (inserted separators) map to no source.
	Spans []TextSpan  `json:"spans"`
	Range SourceRange `json:"range"`
}

// Assertion is how strongly a claim is stated (claims.assertion).
type Assertion string

// The values of the claims.assertion CHECK.
const (
	Asserted    Assertion = "asserted"
	Hedged      Assertion = "hedged"
	Speculative Assertion = "speculative"
)

// Assertions lists every Assertion.
func Assertions() []Assertion { return []Assertion{Asserted, Hedged, Speculative} }

// Validate reports whether a is a known assertion strength.
func (a Assertion) Validate() error { return CheckEnum("assertion", a, Assertions()) }

// AssertionSource says what decided the Assertion (claims.assertion_source).
type AssertionSource string

// The values of the claims.assertion_source CHECK.
const (
	AssertionFromLexicon        AssertionSource = "lexicon"
	AssertionFromRepoVocabulary AssertionSource = "repo_vocabulary"
	AssertionFromSection        AssertionSource = "section"
)

// AssertionSources lists every AssertionSource.
func AssertionSources() []AssertionSource {
	return []AssertionSource{AssertionFromLexicon, AssertionFromRepoVocabulary, AssertionFromSection}
}

// Validate reports whether s is a known assertion source.
func (s AssertionSource) Validate() error {
	return CheckEnum("assertion source", s, AssertionSources())
}

// TokenKind is the kind of a checkable token in a claim (claims.checkable_tokens).
type TokenKind string

// The checkable token kinds of APP_DESIGN §9.1.
const (
	TokenIdentifier TokenKind = "identifier"
	TokenPath       TokenKind = "path"
	TokenNumberUnit TokenKind = "number_unit"
	TokenHex        TokenKind = "hex"
	TokenEndpoint   TokenKind = "endpoint"
	TokenConfigKey  TokenKind = "config_key"
	TokenVersion    TokenKind = "version"
	TokenFlag       TokenKind = "flag"
	TokenCommand    TokenKind = "command"
)

// TokenKinds lists every TokenKind.
func TokenKinds() []TokenKind {
	return []TokenKind{
		TokenIdentifier, TokenPath, TokenNumberUnit, TokenHex, TokenEndpoint,
		TokenConfigKey, TokenVersion, TokenFlag, TokenCommand,
	}
}

// Validate reports whether k is a known token kind.
func (k TokenKind) Validate() error { return CheckEnum("token kind", k, TokenKinds()) }

// CheckableToken is a value in a claim that can be checked against the repo.
type CheckableToken struct {
	Kind  TokenKind `json:"kind"`
	Value string    `json:"value"`
}

// Claim is a claim candidate (claims row without content_id, doc_id and
// claim_key; APP_DESIGN §10.9). The key is sha256(doc_uid + MaskedText),
// computed by markdown/claims with the DocUID as an argument.
type Claim struct {
	SectionOrdinal int    `json:"section_ordinal"`
	Text           string `json:"text"`
	// MaskedText is the normalised text with numbers, hex and identifiers
	// masked: the claim_key input. ValueSignature changes when a masked value does.
	MaskedText      string           `json:"masked_text"`
	ValueSignature  string           `json:"value_signature"`
	CheckableTokens []CheckableToken `json:"checkable_tokens"`
	Assertion       Assertion        `json:"assertion"`
	HedgeCues       []string         `json:"hedge_cues"`
	AssertionSource AssertionSource  `json:"assertion_source"`
	// EpistemicLabel is the repo's own label when one applies ("READ", "INFERRED", …), else "".
	EpistemicLabel string      `json:"epistemic_label"`
	QuotePrefix    string      `json:"quote_prefix"`
	QuoteSuffix    string      `json:"quote_suffix"`
	Range          SourceRange `json:"range"`
	// Extractor is the rule id and version, for example "rule:checkable-sentence@1".
	Extractor string `json:"extractor"`
	Basis     Basis  `json:"basis"`
}

// Modality is a directive's force (directives.modality).
type Modality string

// The values of the directives.modality CHECK.
const (
	ModalityMust    Modality = "must"
	ModalityMustNot Modality = "must_not"
	ModalityShould  Modality = "should"
	ModalityPrefer  Modality = "prefer"
	ModalityAvoid   Modality = "avoid"
	ModalityInfo    Modality = "info"
)

// Modalities lists every Modality.
func Modalities() []Modality {
	return []Modality{ModalityMust, ModalityMustNot, ModalityShould, ModalityPrefer, ModalityAvoid, ModalityInfo}
}

// Validate reports whether m is a known modality.
func (m Modality) Validate() error { return CheckEnum("modality", m, Modalities()) }

// SubjectTokenKind is the lexicon a directive subject token matched (directives.subject_tokens).
type SubjectTokenKind string

// Subject token kinds.
const (
	SubjectPackageManager SubjectTokenKind = "package_manager"
	SubjectFramework      SubjectTokenKind = "framework"
	SubjectCommand        SubjectTokenKind = "command"
	SubjectPath           SubjectTokenKind = "path"
)

// SubjectTokenKinds lists every SubjectTokenKind.
func SubjectTokenKinds() []SubjectTokenKind {
	return []SubjectTokenKind{SubjectPackageManager, SubjectFramework, SubjectCommand, SubjectPath}
}

// Validate reports whether k is a known subject token kind.
func (k SubjectTokenKind) Validate() error {
	return CheckEnum("subject token kind", k, SubjectTokenKinds())
}

// SubjectToken is one lexicon hit in a directive or decision option.
type SubjectToken struct {
	Kind  SubjectTokenKind `json:"kind"`
	Value string           `json:"value"`
}

// Directive is an instruction in an agent file (directives row without
// content_id, doc_id, directive_key and the blame-derived origin; APP_DESIGN
// §10.8). The key is sha256(doc_uid + NormalisedText), computed by
// markdown/directives with the DocUID as an argument.
type Directive struct {
	SectionOrdinal int    `json:"section_ordinal"`
	Text           string `json:"text"`
	NormalisedText string `json:"normalised_text"`
	// Modality is the directive's force.
	Modality Modality `json:"modality"`
	// Subject is the normalised noun phrase ("database migrations"), or "".
	Subject       string         `json:"subject"`
	SubjectTokens []SubjectToken `json:"subject_tokens"`
	// ScopeGlob and Agents are set by the agent-instructions adapter (from the
	// file's directory, .mdc globs and the conventions); a parse leaves them empty.
	ScopeGlob  string      `json:"scope_glob"`
	Agents     []string    `json:"agents"`
	IsAbsolute bool        `json:"is_absolute"`
	Range      SourceRange `json:"range"`
	RuleID     string      `json:"rule_id"`
}

// EpistemicLabel is a repo-defined certainty label found in the text
// ("READ", "INFERRED", "PROXY", …); M5 decides which labels a repo adopts.
type EpistemicLabel struct {
	Label          string      `json:"label"`
	SectionOrdinal int         `json:"section_ordinal"`
	Range          SourceRange `json:"range"`
}
