// Package imports is the pure engine behind the code edges of the graph (rule imports@1, m89-09): it reads the import
// statements of Go, Swift, TypeScript/JavaScript and Python source files and resolves each one to a file of the same
// snapshot ("billing/invoice.go imports accounts/ledger.go") or to an outside package ("redis").
//
// The package reads nothing (no store, no git, no clock): the adapter in indexer/derive (eng_imports.go) passes the
// file paths, the go.mod module lines and the bytes of the files it parses. Parsing is line based, one pass per file,
// no type checking: an import the rules cannot place is left out rather than guessed. Rules and limits:
// decisions/m89-09-data-gaps-backend.md.
package imports

import (
	"bytes"
	"path"
	"regexp"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Rule is the rule id of every edge this engine writes (relationships.rule_id). It is an edge-only rule.
var Rule = engine.MustRuleID("imports@1")

// The languages this package reads.
const (
	LangGo     = "go"
	LangSwift  = "swift"
	LangTS     = "ts"
	LangPython = "python"
)

// MaxFileBytes is the largest file parsed; a bigger one (generated code, a bundle) is skipped.
const MaxFileBytes = 1 << 20

// LangOf is the language of a path by its extension, "" for one this package does not read.
func LangOf(p string) string {
	switch path.Ext(p) {
	case ".go":
		return LangGo
	case ".swift":
		return LangSwift
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts":
		return LangTS
	case ".py":
		return LangPython
	}
	return ""
}

// Import is one import statement: what it names as written (Spec) and its 1-based line.
type Import struct {
	Spec string
	Line int
	Raw  string
}

var (
	goSingle   = regexp.MustCompile(`^import\s+(?:[\w.]+\s+)?"([^"]+)"`)
	goInBlock  = regexp.MustCompile(`^(?:[\w.]+\s+)?"([^"]+)"`)
	swiftRe    = regexp.MustCompile(`^(?:@[\w]+(?:\([^)]*\))?\s+)*import\s+(?:(?:typealias|struct|class|enum|protocol|let|var|func)\s+)?([A-Za-z_]\w*)`)
	tsFrom     = regexp.MustCompile(`(?:^|[\s}*])from\s+['"]([^'"\n]+)['"]`)
	tsBare     = regexp.MustCompile(`^\s*import\s+['"]([^'"\n]+)['"]`)
	tsCall     = regexp.MustCompile(`\b(?:require|import)\(\s*['"]([^'"\n]+)['"]\s*\)`)
	pyImport   = regexp.MustCompile(`^import\s+([\w.]+(?:\s+as\s+\w+)?(?:\s*,\s*[\w.]+(?:\s+as\s+\w+)?)*)`)
	pyFrom     = regexp.MustCompile(`^from\s+(\.*)([\w.]*)\s+import\s+\(?\s*([\w\s,*]*)`)
	pyAsSuffix = regexp.MustCompile(`\s+as\s+\w+$`)
)

// Parse returns the imports of src, a file in lang, in line order. The same spec twice keeps the first line.
func Parse(lang string, src []byte) []Import {
	var out []Import
	seen := map[string]bool{}
	add := func(spec string, line int, raw string) {
		if spec = strings.TrimSpace(spec); spec != "" && !seen[spec] {
			seen[spec] = true
			out = append(out, Import{Spec: spec, Line: line, Raw: strings.TrimSpace(raw)})
		}
	}
	inBlock, inComment := false, false
	for n, raw := range bytes.Split(src, []byte("\n")) {
		line := strings.TrimSpace(string(raw))
		ln := n + 1
		if lang != LangPython {
			if inComment {
				if i := strings.Index(line, "*/"); i >= 0 {
					line, inComment = strings.TrimSpace(line[i+2:]), false
				} else {
					continue
				}
			}
			if strings.HasPrefix(line, "/*") && !strings.Contains(line, "*/") {
				inComment = true
				continue
			}
			if strings.HasPrefix(line, "//") {
				continue
			}
		} else if strings.HasPrefix(line, "#") {
			continue
		}
		switch lang {
		case LangGo:
			switch {
			case inBlock && strings.HasPrefix(line, ")"):
				inBlock = false
			case inBlock:
				if m := goInBlock.FindStringSubmatch(line); m != nil {
					add(m[1], ln, line)
				}
			case strings.HasPrefix(line, "import ("), line == "import(":
				inBlock = true
			case strings.HasPrefix(line, "import"):
				if m := goSingle.FindStringSubmatch(line); m != nil {
					add(m[1], ln, line)
				}
			case strings.HasPrefix(line, "func "), strings.HasPrefix(line, "type "), strings.HasPrefix(line, "var "),
				strings.HasPrefix(line, "const "):
				return out // imports come before the first declaration
			}
		case LangSwift:
			if m := swiftRe.FindStringSubmatch(line); m != nil {
				add(m[1], ln, line)
			}
		case LangTS:
			for _, re := range []*regexp.Regexp{tsFrom, tsBare, tsCall} {
				for _, m := range re.FindAllStringSubmatch(line, -1) {
					add(m[1], ln, line)
				}
			}
		case LangPython:
			if m := pyFrom.FindStringSubmatch(line); m != nil {
				dots, mod := m[1], m[2]
				if mod != "" {
					add(dots+mod, ln, line)
					continue
				}
				for name := range strings.SplitSeq(m[3], ",") { // from . import a, b: each name may be a module
					if name = pyAsSuffix.ReplaceAllString(strings.TrimSpace(name), ""); name != "" && name != "*" {
						add(dots+name, ln, line)
					}
				}
			} else if m := pyImport.FindStringSubmatch(line); m != nil {
				for part := range strings.SplitSeq(m[1], ",") {
					add(pyAsSuffix.ReplaceAllString(strings.TrimSpace(part), ""), ln, line)
				}
			}
		}
	}
	return out
}

// GoModule returns the module path of a go.mod file's bytes, "" when it has none.
func GoModule(src []byte) string {
	for raw := range bytes.SplitSeq(src, []byte("\n")) {
		line := strings.TrimSpace(string(raw))
		if rest, ok := strings.CutPrefix(line, "module"); ok && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
			return strings.Trim(strings.TrimSpace(strings.SplitN(strings.TrimSpace(rest), "//", 2)[0]), `"`)
		}
	}
	return ""
}
