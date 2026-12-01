//go:build cgo

package treesitter

import (
	"embed"
	"fmt"
	"strings"
	"sync"
	"unsafe"

	ts "github.com/tree-sitter/go-tree-sitter"
	tsc "github.com/tree-sitter/tree-sitter-c/bindings/go"
	tscpp "github.com/tree-sitter/tree-sitter-cpp/bindings/go"
	tsgo "github.com/tree-sitter/tree-sitter-go/bindings/go"
	tsjs "github.com/tree-sitter/tree-sitter-javascript/bindings/go"
	tspython "github.com/tree-sitter/tree-sitter-python/bindings/go"
	tsrust "github.com/tree-sitter/tree-sitter-rust/bindings/go"
	tstypescript "github.com/tree-sitter/tree-sitter-typescript/bindings/go"

	"plumb.app/backend/internal/source/contract"
	tsswift "plumb.app/backend/internal/source/treesitter/grammars/swift"
)

//go:embed queries
var queryFiles embed.FS

// grammarSpec describes one grammar: the language it parses, the extractor
// version (bumped whenever the grammar module, a query or this package's
// extraction rules change what the extractor returns), the query directory,
// the qualified-name separator and the C entry point.
type grammarSpec struct {
	lang     contract.Language
	version  int
	queryDir string
	sep      string
	pointer  func() unsafe.Pointer
}

var grammarSpecs = []grammarSpec{
	{contract.Swift, 1, "swift", ".", tsswift.Language},
	{contract.TypeScript, 1, "typescript", ".", tstypescript.LanguageTypescript},
	{contract.TSX, 1, "typescript", ".", tstypescript.LanguageTSX},
	{contract.JavaScript, 1, "javascript", ".", tsjs.Language},
	{contract.Python, 1, "python", ".", tspython.Language},
	{contract.Go, 1, "go", ".", tsgo.Language},
	{contract.Rust, 1, "rust", "::", tsrust.Language},
	{contract.C, 1, "c", "::", tsc.Language},
	{contract.CPP, 1, "cpp", "::", tscpp.Language},
}

// captureRole is what a tags.scm capture means (queries/README.md).
type captureRole int

const (
	roleIgnore captureRole = iota
	roleName
	roleDefinition
	roleScopeType
	roleScopeNamespace
	roleContainer
	roleBody
)

// grammar is a loaded grammar: its language, compiled tags query and parsers.
type grammar struct {
	spec     grammarSpec
	id       string
	language *ts.Language
	query    *ts.Query
	roles    []captureRole
	kinds    []contract.SymbolKind // per capture; set for roleDefinition
	parsers  *parserPool
}

func loadGrammar(spec grammarSpec) (*grammar, error) {
	language := ts.NewLanguage(spec.pointer())
	src, err := queryFiles.ReadFile("queries/" + spec.queryDir + "/tags.scm")
	if err != nil {
		return nil, fmt.Errorf("treesitter: %s tags query: %w", spec.lang, err)
	}
	q, qerr := ts.NewQuery(language, string(src))
	if qerr != nil {
		return nil, fmt.Errorf("treesitter: %s tags query: %w", spec.lang, *qerr)
	}
	g := &grammar{
		spec:     spec,
		id:       fmt.Sprintf("ts:%s@%d", spec.lang, spec.version),
		language: language,
		query:    q,
		parsers:  newParserPool(language),
	}
	for _, name := range q.CaptureNames() {
		role, kind, err := parseCapture(name)
		if err != nil {
			q.Close()
			return nil, fmt.Errorf("treesitter: %s tags query: %w", spec.lang, err)
		}
		g.roles = append(g.roles, role)
		g.kinds = append(g.kinds, kind)
	}
	return g, nil
}

func parseCapture(name string) (captureRole, contract.SymbolKind, error) {
	switch {
	case name == "name":
		return roleName, "", nil
	case name == "scope.type":
		return roleScopeType, "", nil
	case name == "scope.namespace":
		return roleScopeNamespace, "", nil
	case name == "container":
		return roleContainer, "", nil
	case name == "body":
		return roleBody, "", nil
	case strings.HasPrefix(name, "_"):
		return roleIgnore, "", nil
	case strings.HasPrefix(name, "definition."):
		kind := contract.SymbolKind(strings.TrimPrefix(name, "definition."))
		if err := kind.Validate(); err != nil {
			return roleIgnore, "", fmt.Errorf("capture @%s: %w", name, err)
		}
		return roleDefinition, kind, nil
	default:
		return roleIgnore, "", fmt.Errorf("unknown capture @%s", name)
	}
}

// registry holds every grammar, loaded once on first use.
type registry struct {
	grammars map[contract.Language]*grammar
	err      error
}

var loadRegistry = sync.OnceValue(func() *registry {
	r := &registry{grammars: make(map[contract.Language]*grammar, len(grammarSpecs))}
	for _, spec := range grammarSpecs {
		g, err := loadGrammar(spec)
		if err != nil {
			r.err = err
			return r
		}
		r.grammars[spec.lang] = g
	}
	return r
})
