package agentinstr

import (
	_ "embed" // AgentConventions.json
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
)

//go:embed AgentConventions.json
var conventionsJSON []byte

// The scope kinds of an Entry.
const (
	// ScopeDir scopes the file to its directory subtree.
	ScopeDir = "dir"
	// ScopeRoot scopes the file to the whole repository.
	ScopeRoot = "root"
	// ScopeFrontmatter reads the scope from the file's front matter.
	ScopeFrontmatter = "frontmatter"
)

// LayerTree is the Entry layer of a file that is "root" at the repository
// root and "nested" below it.
const LayerTree = "tree"

// Entry is one discovery pattern of a tool. Every entry carries verify: the
// convention is the spec's best knowledge and must be checked against each
// tool's current documentation (APP_DESIGN section 4.5.10).
type Entry struct {
	// Glob is a repo-relative pattern; "**" matches any number of directories.
	Glob string `json:"glob"`
	// Role is instructions, rule, command or subagent.
	Role string `json:"role"`
	// Layer is the stack layer the file occupies, or LayerTree.
	Layer string `json:"layer"`
	// Scope is ScopeDir, ScopeRoot or ScopeFrontmatter.
	Scope string `json:"scope"`
	// GlobsKey is the front matter key that holds the scope globs, and
	// AlwaysKey the key that makes the file apply everywhere (ScopeFrontmatter).
	GlobsKey  string `json:"globs_key"`
	AlwaysKey string `json:"always_key"`
	// Imports is set when the tool resolves @path imports.
	Imports bool `json:"imports"`
	Verify  bool `json:"verify"`
}

// Tool is one agent tool: its precedence stack, lowest precedence first (the
// stack engine is M5; this is the data), and its discovery entries.
type Tool struct {
	ID    string   `json:"id"`
	Stack []string `json:"stack"`
	Files []Entry  `json:"files"`
}

// Conventions is the parsed AgentConventions.json.
type Conventions struct {
	Schema int    `json:"schema"`
	Source string `json:"source"`
	Tools  []Tool `json:"tools"`
}

var load = sync.OnceValues(func() (Conventions, error) {
	var c Conventions
	if err := json.Unmarshal(conventionsJSON, &c); err != nil {
		return Conventions{}, fmt.Errorf("agentinstr: AgentConventions.json: %w", err)
	}
	for _, t := range c.Tools {
		for _, e := range t.Files {
			if !e.Verify {
				return Conventions{}, fmt.Errorf("agentinstr: %s %q lacks verify: true", t.ID, e.Glob)
			}
			if e.Layer != LayerTree && !slices.Contains(t.Stack, e.Layer) {
				return Conventions{}, fmt.Errorf("agentinstr: %s %q layer %q is not in the stack", t.ID, e.Glob, e.Layer)
			}
		}
	}
	return c, nil
})

// Load returns the embedded conventions.
func Load() (Conventions, error) { return load() }

// Contract returns the conventions in the shape of contract.Context, one row
// per tool and pattern.
func (c Conventions) Contract() contract.Conventions {
	out := contract.Conventions{InstructionFiles: []contract.InstructionFileConvention{}}
	for _, t := range c.Tools {
		for _, e := range t.Files {
			out.InstructionFiles = append(out.InstructionFiles, contract.InstructionFileConvention{
				Agent: t.ID, Glob: e.Glob, Imports: e.Imports,
			})
		}
	}
	return out
}

// Match is one tool whose pattern matches a path.
type Match struct {
	Tool  *Tool
	Entry *Entry
}

// Layer is the stack layer of the matched file at path: LayerTree entries
// are "root" at the repository root and "nested" below it.
func (m Match) Layer(path core.RepoPath) string {
	if m.Entry.Layer != LayerTree {
		return m.Entry.Layer
	}
	if strings.Contains(path.String(), "/") {
		return "nested"
	}
	return "root"
}

// Discover returns every tool whose conventions match path, in the order of
// the data (one match per tool: its first matching entry).
func (c Conventions) Discover(path core.RepoPath) []Match {
	var out []Match
	p := path.String()
	for i := range c.Tools {
		t := &c.Tools[i]
		for j := range t.Files {
			if e := &t.Files[j]; matchGlob(e.Glob, p) {
				out = append(out, Match{Tool: t, Entry: e})
				break
			}
		}
	}
	return out
}

// matchGlob matches a slash-separated path against a pattern whose segments
// are path.Match patterns, except that a "**" segment matches zero or more
// directories.
func matchGlob(pattern, p string) bool {
	return matchSegs(strings.Split(pattern, "/"), strings.Split(p, "/"))
}

func matchSegs(pat, segs []string) bool {
	for len(pat) > 0 {
		if pat[0] == "**" {
			rest := pat[1:]
			if len(rest) == 0 {
				return true
			}
			for i := 0; i <= len(segs); i++ {
				if matchSegs(rest, segs[i:]) {
					return true
				}
			}
			return false
		}
		if len(segs) == 0 || !matchSeg(pat[0], segs[0]) {
			return false
		}
		pat, segs = pat[1:], segs[1:]
	}
	return len(segs) == 0
}

// matchSeg matches one segment: "*" matches any run of characters.
func matchSeg(pat, s string) bool {
	if !strings.Contains(pat, "*") {
		return pat == s
	}
	parts := strings.Split(pat, "*")
	if !strings.HasPrefix(s, parts[0]) {
		return false
	}
	s = s[len(parts[0]):]
	last := parts[len(parts)-1]
	for _, mid := range parts[1 : len(parts)-1] {
		i := strings.Index(s, mid)
		if i < 0 {
			return false
		}
		s = s[i+len(mid):]
	}
	return len(parts) == 1 || strings.HasSuffix(s, last)
}
