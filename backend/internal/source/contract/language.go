// Package contract is the seam between the source adapter and the code
// extractors: the language table, the Symbol and Comment records, and the
// Extractor and Highlighter interfaces. Implementations live in
// source/treesitter (cgo builds only), source/heuristic (every build) and
// source/highlight.
package contract

import (
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
)

// Language is a source language, named as tree-sitter grammars and Markdown info strings name them.
type Language string

// The v1 tree-sitter languages (6 families) and the heuristic-only languages (APP_DESIGN §10.4).
const (
	Swift      Language = "swift"
	TypeScript Language = "typescript"
	TSX        Language = "tsx"
	JavaScript Language = "javascript"
	Python     Language = "python"
	Go         Language = "go"
	Rust       Language = "rust"
	C          Language = "c"
	CPP        Language = "cpp"

	Java       Language = "java"
	Kotlin     Language = "kotlin"
	Ruby       Language = "ruby"
	CSharp     Language = "csharp"
	PHP        Language = "php"
	Bash       Language = "bash"
	ObjectiveC Language = "objc"
	Scala      Language = "scala"
	Dart       Language = "dart"
	Lua        Language = "lua"
)

// Family is a v1 tree-sitter family: one grammar module set shared by related languages.
type Family string

// The 6 v1 families. A language with no family uses the heuristic extractor, labelled partial.
const (
	NoFamily         Family = ""
	FamilySwift      Family = "swift"
	FamilyTypeScript Family = "typescript" // TypeScript, TSX and JavaScript
	FamilyPython     Family = "python"
	FamilyGo         Family = "go"
	FamilyRust       Family = "rust"
	FamilyC          Family = "c" // C and C++
)

// Families lists the 6 v1 families.
func Families() []Family {
	return []Family{FamilySwift, FamilyTypeScript, FamilyPython, FamilyGo, FamilyRust, FamilyC}
}

// LanguageInfo is one row of the language table.
type LanguageInfo struct {
	Language Language
	Family   Family
	// Extensions are lowercase, with the dot.
	Extensions []string
}

// table is the language table, in a fixed order. ".h" maps to C (decisions/m3a-01-adapter-contract.md).
var table = []LanguageInfo{
	{Swift, FamilySwift, []string{".swift"}},
	{TypeScript, FamilyTypeScript, []string{".ts", ".mts", ".cts"}},
	{TSX, FamilyTypeScript, []string{".tsx"}},
	{JavaScript, FamilyTypeScript, []string{".js", ".mjs", ".cjs", ".jsx"}},
	{Python, FamilyPython, []string{".py", ".pyi"}},
	{Go, FamilyGo, []string{".go"}},
	{Rust, FamilyRust, []string{".rs"}},
	{C, FamilyC, []string{".c", ".h"}},
	{CPP, FamilyC, []string{".cc", ".cpp", ".cxx", ".c++", ".hh", ".hpp", ".hxx", ".h++", ".ipp"}},
	{Java, NoFamily, []string{".java"}},
	{Kotlin, NoFamily, []string{".kt", ".kts"}},
	{Ruby, NoFamily, []string{".rb", ".rake"}},
	{CSharp, NoFamily, []string{".cs"}},
	{PHP, NoFamily, []string{".php"}},
	{Bash, NoFamily, []string{".sh", ".bash", ".zsh"}},
	{ObjectiveC, NoFamily, []string{".m", ".mm"}},
	{Scala, NoFamily, []string{".scala", ".sc"}},
	{Dart, NoFamily, []string{".dart"}},
	{Lua, NoFamily, []string{".lua"}},
}

// Languages returns a copy of the language table in its fixed order.
func Languages() []LanguageInfo {
	out := make([]LanguageInfo, len(table))
	for i, row := range table {
		row.Extensions = append([]string(nil), row.Extensions...)
		out[i] = row
	}
	return out
}

func info(l Language) (LanguageInfo, bool) {
	for _, row := range table {
		if row.Language == l {
			return row, true
		}
	}
	return LanguageInfo{}, false
}

// Validate reports whether l is in the language table.
func (l Language) Validate() error {
	langs := make([]Language, len(table))
	for i, row := range table {
		langs[i] = row.Language
	}
	return doc.CheckEnum("language", l, langs)
}

// Family returns l's v1 tree-sitter family, or NoFamily for a heuristic-only language.
func (l Language) Family() Family {
	row, _ := info(l)
	return row.Family
}

// HasGrammar reports whether l is in one of the 6 v1 tree-sitter families.
func (l Language) HasGrammar() bool { return l.Family() != NoFamily }

// LanguageOf returns the language of a path by its extension (case-insensitive).
func LanguageOf(p core.RepoPath) (Language, bool) {
	ext := strings.ToLower(p.Ext())
	if ext == "" {
		return "", false
	}
	for _, row := range table {
		if slices.Contains(row.Extensions, ext) {
			return row.Language, true
		}
	}
	return "", false
}
