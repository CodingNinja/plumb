package main

import (
	"strings"
	"unicode"
)

// Model is the catalogue after loading and checking: the one input every target reads.
type Model struct {
	Title       string // "plumb.v1"
	Version     string // info.version, for example "1.0.0"
	Protocol    string // "plumb.v1.<minor>", what session.welcome reports
	Description string
	Framing     Framing
	Permissions []Permission
	CloseCodes  []CloseCode
	Constants   []Constant
	ErrorCodes  []ErrorCode
	Topics      []*Topic
	Methods     []*Method
	Types       []*Type // sorted by name
	byName      map[string]*Type
}

// Framing holds the x-framing constants (AM1 5.2, 5.3).
type Framing struct {
	Subprotocol         string
	Path                string
	MaxTextFrameBytes   int64
	StreamHeaderBytes   int64
	MaxStreamChunkBytes int64
	HandshakeTimeoutMS  int64
	HeartbeatIntervalMS int64
	RequestID           string
}

type Permission struct{ Name, Description string }

// Constant is one x-constants entry: a named string value both ends of the protocol share.
type Constant struct{ Name, Value, Description string }

type CloseCode struct {
	Code              int64
	Name, Description string
}

type ErrorCode struct {
	Name    string // ParseError
	Code    int64
	Message string
	Data    *Type // the error.data schema, when declared
}

type Topic struct {
	Name        string
	Description string
	Permission  string
	Visibility  string
	Area        string
	Params      *Type
	Snapshot    *Type
	Events      []TopicEvent
}

type TopicEvent struct {
	Kind string
	Data *Type
}

type Method struct {
	Name         string
	Summary      string
	Description  string
	Params       *Type // synthesised object type <Method>Params
	ResultName   string
	Result       *Type // nil for notifications
	Direction    string
	Permission   string
	HumanOnly    bool
	Idempotent   bool
	Stream       bool
	Topic        string
	MCPTool      string
	Visibility   string
	Area         string
	Notification bool
}

type TypeKind int

const (
	KindObject TypeKind = iota
	KindEnum
	KindUnion
)

// Type is a named type: one schema file, or the synthesised params of a method.
type Type struct {
	Name        string
	Description string
	Kind        TypeKind
	Fields      []*Field    // KindObject
	Values      []EnumValue // KindEnum
	Open        bool        // KindEnum: unknown values are allowed (x-open-enum)
	Union       *Union      // KindUnion
	Schema      *node       // the schema as written (nil for synthesised params)
	File        string      // schema file name relative to the catalogue, "" when synthesised
}

type EnumValue struct{ Value, Description string }

// Union is a tagged union whose tag is a sibling member of the field that holds it (x-union).
type Union struct {
	Tag      string // the sibling member's JSON name
	From     string // topics.params | topics.snapshot | events.data, or "" when the variants are listed
	Variants []Variant
	TagType  *Type // the closed enum of the tag member, set by the check
	// Indirect is true when a variant reaches the union again without passing through an array or a map, so a
	// value-type target (Swift) must box it.
	Indirect bool
}

type Variant struct {
	Tag  string
	Type *Type
}

// Field is one member of an object type.
type Field struct {
	JSONName    string
	Description string
	Required    bool
	Ref         *TypeRef
	Schema      *node // the member's schema as written
}

type RefKind int

const (
	RefString RefKind = iota
	RefInt
	RefBool
	RefNumber
	RefDateTime
	RefArray
	RefMap
	RefNamed
)

// TypeRef is the type of a field, an array item or a map value, with its constraints.
type TypeRef struct {
	Kind      RefKind
	Named     *Type
	Elem      *TypeRef
	MinLength *int64
	MaxLength *int64
	Minimum   *int64
	Maximum   *int64
	MinItems  *int64 // RefArray
	MaxItems  *int64 // RefArray
	// PageItems marks the array of a paged result (x-page-items, S9): the method takes cursor and limit and the
	// result carries next_cursor.
	PageItems bool
}

// UnionField returns the field holding a union and the sibling tag field, if t has one.
func (t *Type) UnionField() (union, tag *Field) {
	for _, f := range t.Fields {
		if f.Ref.Kind == RefNamed && f.Ref.Named.Kind == KindUnion {
			union = f
		}
	}
	if union == nil {
		return nil, nil
	}
	for _, f := range t.Fields {
		if f.JSONName == union.Ref.Named.Union.Tag {
			tag = f
		}
	}
	return union, tag
}

// initialisms are kept upper case in Go and Swift names.
var initialisms = map[string]bool{"id": true, "url": true, "ms": true, "rpc": true, "mcp": true, "api": true, "uid": true}

// words splits a wire name (snake_case, dotted method names with camelCase verbs, "$/cancel") into lower-case
// words: findings.setState -> findings, set, state.
func words(s string) []string {
	var b strings.Builder
	prev := rune(0)
	for _, r := range s {
		if unicode.IsUpper(r) && unicode.IsLower(prev) {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
		prev = r
	}
	return strings.FieldsFunc(strings.ToLower(b.String()), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r)
	})
}

// pascal turns a wire name into an exported Go or Swift type-style name: subject_id -> SubjectID.
func pascal(s string) string {
	var b strings.Builder
	for _, w := range words(s) {
		b.WriteString(capWord(w))
	}
	return b.String()
}

// camel turns a wire name into a Swift member name: subject_id -> subjectID, url -> url.
func camel(s string) string {
	ws := words(s)
	if len(ws) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(ws[0])
	for _, w := range ws[1:] {
		b.WriteString(capWord(w))
	}
	return b.String()
}

func capWord(w string) string {
	if initialisms[w] {
		return strings.ToUpper(w)
	}
	return strings.ToUpper(w[:1]) + w[1:]
}

// MethodGoName is the Go and Swift type-style name of a method: session.hello -> SessionHello, $/cancel -> Cancel.
func (m *Method) GoName() string { return pascal(m.Name) }
