package contract

import (
	"context"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// SymbolKind is the code_symbols.kind vocabulary (APP_DESIGN §9.1).
type SymbolKind string

// The code_symbols kinds. The last six are emitted by non-source adapters
// (tests, openapi, config, manifest) through the same record.
const (
	SymbolFunction   SymbolKind = "function"
	SymbolMethod     SymbolKind = "method"
	SymbolClass      SymbolKind = "class"
	SymbolStruct     SymbolKind = "struct"
	SymbolEnum       SymbolKind = "enum"
	SymbolProtocol   SymbolKind = "protocol"
	SymbolInterface  SymbolKind = "interface"
	SymbolType       SymbolKind = "type"
	SymbolConst      SymbolKind = "const"
	SymbolMacro      SymbolKind = "macro"
	SymbolField      SymbolKind = "field"
	SymbolTest       SymbolKind = "test"
	SymbolEndpoint   SymbolKind = "endpoint"
	SymbolConfigKey  SymbolKind = "config_key"
	SymbolDependency SymbolKind = "dependency"
	SymbolScript     SymbolKind = "script"
	SymbolMakeTarget SymbolKind = "make_target"
)

// SymbolKinds lists every SymbolKind in the table's order.
func SymbolKinds() []SymbolKind {
	return []SymbolKind{
		SymbolFunction, SymbolMethod, SymbolClass, SymbolStruct, SymbolEnum, SymbolProtocol, SymbolInterface,
		SymbolType, SymbolConst, SymbolMacro, SymbolField, SymbolTest, SymbolEndpoint, SymbolConfigKey,
		SymbolDependency, SymbolScript, SymbolMakeTarget,
	}
}

// Validate reports whether k is a known symbol kind.
func (k SymbolKind) Validate() error { return doc.CheckEnum("symbol kind", k, SymbolKinds()) }

// Symbol is one code symbol (code_symbols row without content_oid).
type Symbol struct {
	Name          string     `json:"name"`
	QualifiedName string     `json:"qualified_name"`
	Kind          SymbolKind `json:"kind"`
	// Container is the enclosing type or namespace's qualified name, or "".
	Container string `json:"container"`
	// Range spans the declaration; code_symbols stores its start and end lines.
	Range     doc.SourceRange `json:"range"`
	Signature string          `json:"signature"`
	// SignatureHash and BodyHash are lowercase hex SHA-256 of the normalised
	// signature and body; "" when the extractor cannot delimit them.
	SignatureHash string `json:"signature_hash"`
	BodyHash      string `json:"body_hash"`
	DocComment    string `json:"doc_comment"`
	// Exported is nil when the language or extractor cannot tell.
	Exported *bool `json:"exported"`
}

// SymbolKeyHashLen is how many hex characters of the signature hash a symbol key keeps.
const SymbolKeyHashLen = 8

// SymbolKey is the derived symbol id of APP_DESIGN §9.1.1:
// "<path>::<qualified_name>#<signature_hash[0..<8]>". The suffix is added only
// when overloaded is set (the name is not unique in the file) and a signature
// hash exists.
func SymbolKey(p core.RepoPath, qualifiedName, signatureHash string, overloaded bool) string {
	key := p.String() + "::" + qualifiedName
	if overloaded && signatureHash != "" {
		key += "#" + signatureHash[:min(SymbolKeyHashLen, len(signatureHash))]
	}
	return key
}

// CommentKind is the syntactic kind of a comment.
type CommentKind string

// Comment kinds.
const (
	CommentLine  CommentKind = "line"  // // or #
	CommentBlock CommentKind = "block" // /* */
	CommentDoc   CommentKind = "doc"   // ///, /** */, docstrings
)

// CommentKinds lists every CommentKind.
func CommentKinds() []CommentKind { return []CommentKind{CommentLine, CommentBlock, CommentDoc} }

// Validate reports whether k is a known comment kind.
func (k CommentKind) Validate() error { return doc.CheckEnum("comment kind", k, CommentKinds()) }

// Comment is one comment, the input of the code-comments rules (DECISION:,
// WHY:, to-do markers, doc comments). Adjacent line comments are merged into one.
type Comment struct {
	Kind CommentKind `json:"kind"`
	// Text is the comment with its markers and common indentation removed.
	Text  string          `json:"text"`
	Range doc.SourceRange `json:"range"`
	// Documents is the qualified name of the symbol a doc comment is attached to, or "".
	Documents string `json:"documents"`
}

// Parse is the result of extracting one source file.
type Parse struct {
	Language Language `json:"language"`
	// Extractor is the source_parses.extractor id: "ts:<grammar>@<version>"
	// for tree-sitter, "heuristic@<version>" for the heuristic extractor.
	Extractor string    `json:"extractor"`
	Symbols   []Symbol  `json:"symbols"`
	Comments  []Comment `json:"comments"`
	// Partial is set when the result is known to be incomplete: always for
	// the heuristic extractor, and for tree-sitter when the tree has errors or
	// the work budget ran out.
	Partial bool `json:"partial"`
}

// Extractor turns source bytes (UTF-8) into symbols and comments.
// Implementations are safe for concurrent use, honour ctx's deadline and
// bound their work by the input size; they never open files.
type Extractor interface {
	// Supports reports whether this extractor handles lang.
	Supports(lang Language) bool
	// Extract parses src as lang. Symbols and comments are in source order.
	Extract(ctx context.Context, lang Language, src []byte) (Parse, error)
}

// TokenKind is a syntax highlighting token (APP_DESIGN §5.4.9).
type TokenKind string

// The §5.4.9 token set. Bytes not covered by any token are plain.
const (
	TokenKeyword  TokenKind = "keyword"
	TokenString   TokenKind = "string"
	TokenNumber   TokenKind = "number"
	TokenComment  TokenKind = "comment"
	TokenType     TokenKind = "type"
	TokenFunction TokenKind = "function"
	TokenProperty TokenKind = "property"
	TokenPlain    TokenKind = "plain"
)

// TokenKinds lists every TokenKind in the §5.4.9 table's order.
func TokenKinds() []TokenKind {
	return []TokenKind{TokenKeyword, TokenString, TokenNumber, TokenComment, TokenType, TokenFunction, TokenProperty, TokenPlain}
}

// Validate reports whether k is a known token kind.
func (k TokenKind) Validate() error { return doc.CheckEnum("token kind", k, TokenKinds()) }

// Token is a highlighted run [StartByte, EndByte) of the highlighted bytes.
type Token struct {
	Kind      TokenKind `json:"kind"`
	StartByte int       `json:"start_byte"`
	EndByte   int       `json:"end_byte"`
}

// Highlighter maps code to §5.4.9 tokens. Implementations are safe for
// concurrent use. Unknown languages are left plain (no tokens, no error).
type Highlighter interface {
	// Highlight returns non-overlapping tokens in byte order, offsets into src.
	Highlight(ctx context.Context, lang Language, src []byte) ([]Token, error)
}
