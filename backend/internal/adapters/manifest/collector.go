package manifest

import (
	"crypto/sha256"
	"encoding/hex"
	"path"
	"sort"
	"strings"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/text"
	srccontract "plumb.app/backend/internal/source/contract"
)

// collector gathers the records of one file. Facts and entities are unique by
// key within a file: the first wins and the rest become diagnostics.
type collector struct {
	n      *text.Normalised
	starts []int // start offset of each line of n.Text
	out    *contract.Output
	diags  []Diagnostic
	// dir is the directory of the file ("." for the repository root).
	dir  string
	rule string
	seen map[string]string // fact key -> value kept
	ents map[string]bool
}

func newCollector(p core.RepoPath, n *text.Normalised, out *contract.Output, rule string) *collector {
	c := &collector{n: n, out: out, dir: path.Dir(p.String()), rule: rule, seen: map[string]string{}, ents: map[string]bool{}, diags: []Diagnostic{}}
	c.starts = append(c.starts, 0)
	for i, b := range n.Text {
		if b == '\n' && i+1 < len(n.Text) {
			c.starts = append(c.starts, i+1)
		}
	}
	return c
}

// lineCount is the number of lines of the text.
func (c *collector) lineCount() int {
	if len(c.n.Text) == 0 {
		return 0
	}
	return len(c.starts)
}

// line returns line i (1-based) without its terminator.
func (c *collector) line(i int) string {
	if i < 1 || i > c.lineCount() {
		return ""
	}
	end := len(c.n.Text)
	if i < len(c.starts) {
		end = c.starts[i] - 1
	}
	return strings.TrimSuffix(string(c.n.Text[c.starts[i-1]:end]), "\n")
}

// lineAt returns the 1-based line holding byte offset off of the text.
func (c *collector) lineAt(off int) int {
	return sort.Search(len(c.starts), func(i int) bool { return c.starts[i] > off })
}

// rng is the range of the whole of line i, or the zero range for line 0.
func (c *collector) rng(i int) doc.SourceRange {
	if i < 1 || i > c.lineCount() {
		return doc.SourceRange{}
	}
	s := c.starts[i-1]
	return c.n.Map.Range(s, s+len(c.line(i)))
}

// fact records a fact; line 0 means the fact comes from the file's presence.
func (c *collector) fact(key, value string, line int) {
	if kept, dup := c.seen[key]; dup {
		c.diags = append(c.diags, Diagnostic{
			Kind: "fact_conflict", Key: key, Value: value, Kept: kept, Line: line, RuleID: c.rule,
			Message: "fact " + key + " is defined more than once in the file; the first value is kept",
		})
		return
	}
	c.seen[key] = value
	c.out.Facts = append(c.out.Facts, contract.Fact{Key: key, Value: value, Line: line, RuleID: c.rule})
}

// dep records a dependency entity "<ecosystem>:<name>".
func (c *collector) dep(ecosystem, name, constraint string, line int) {
	key := ecosystem + ":" + name
	if c.ents[key] {
		c.diags = append(c.diags, Diagnostic{
			Kind: "duplicate_entity", Key: key, Value: constraint, Line: line, RuleID: c.rule,
			Message: "dependency " + key + " is listed more than once in the file; the first is kept",
		})
		return
	}
	c.ents[key] = true
	c.out.Entities = append(c.out.Entities, contract.EntityRecord{
		Kind: contract.EntityDependency, Key: key, Name: name, Value: constraint,
		Range: c.rng(line), RuleID: c.rule, Basis: doc.BasisObserved,
	})
}

// symbol records a script or make-target symbol.
func (c *collector) symbol(kind srccontract.SymbolKind, name, signature string, line int) {
	sum := sha256.Sum256([]byte(signature))
	c.out.Symbols = append(c.out.Symbols, srccontract.Symbol{
		Name: name, QualifiedName: name, Kind: kind, Range: c.rng(line),
		Signature: signature, SignatureHash: hex.EncodeToString(sum[:]),
	})
}

// root records a module root (a subsystem root of §10.10) as the fact
// "module_root:<name>" whose value is the repository-relative directory.
func (c *collector) root(name, rel string, line int) {
	c.fact("module_root:"+name, c.join(rel), line)
}

// join resolves rel against the directory of the file.
func (c *collector) join(rel string) string {
	rel = strings.TrimPrefix(rel, "./")
	if rel == "" {
		return c.dir
	}
	return path.Join(c.dir, rel)
}

func (c *collector) parseError(err error) {
	c.diags = append(c.diags, Diagnostic{Kind: "parse_error", RuleID: c.rule, Message: err.Error()})
}

func unquote(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && (s[0] == '"' || s[0] == '\'') && s[len(s)-1] == s[0] {
		return s[1 : len(s)-1]
	}
	return s
}

// maskComments blanks comments (keeping offsets and newlines) so patterns do
// not match commented-out code. line is the line-comment opener ("//" or
// "#"); block comments "/* */" are masked when block is set. Quoted strings
// are left alone.
func maskComments(src []byte, line string, block bool) []byte {
	out := append([]byte(nil), src...)
	blank := func(from, to int) {
		for i := from; i < to; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	for i := 0; i < len(src); {
		switch {
		case src[i] == '"' || src[i] == '\'':
			q := src[i]
			i++
			for i < len(src) && src[i] != q && src[i] != '\n' {
				if src[i] == '\\' {
					i++
				}
				i++
			}
			i++
		case block && i+1 < len(src) && src[i] == '/' && src[i+1] == '*':
			end := strings.Index(string(src[i+2:]), "*/")
			to := len(src)
			if end >= 0 {
				to = i + 2 + end + 2
			}
			blank(i, to)
			i = to
		case strings.HasPrefix(string(src[i:min(len(src), i+len(line))]), line):
			to := i
			for to < len(src) && src[to] != '\n' {
				to++
			}
			blank(i, to)
			i = to
		default:
			i++
		}
	}
	return out
}
