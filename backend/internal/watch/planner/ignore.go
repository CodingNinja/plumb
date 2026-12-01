package planner

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUnsupportedPattern reports an ignore pattern the prefilter cannot express (negation or wildcards inside a
// segment). The prefilter only drops whole subtrees; richer matching belongs to git, the oracle.
var ErrUnsupportedPattern = errors.New("unsupported ignore pattern")

// IgnoreTrie is an allocation-free prefix filter over repository-relative, slash-separated paths. A path is ignored
// when it equals or lies below a pattern. The zero value ignores nothing; .git/objects is always ignored once
// built with NewIgnoreTrie. A built trie is immutable and safe for concurrent use.
type IgnoreTrie struct {
	root  *trieNode
	names map[string]struct{} // patterns without a slash: match a segment at any depth
}

type trieNode struct {
	terminal bool
	children map[string]*trieNode
}

// NewIgnoreTrie builds the filter. Pattern forms: "a/b" or "/a/b" (anchored at the root), "a/b/" and "a/b/**" (the
// same), "name" and "**/name" (that name at any depth). Blank lines and "#" comments are skipped. Negation ("!")
// and wildcards inside a segment fail with ErrUnsupportedPattern.
func NewIgnoreTrie(patterns []string) (*IgnoreTrie, error) {
	t := &IgnoreTrie{root: &trieNode{}, names: map[string]struct{}{}}
	t.addAnchored(".git/objects")
	for _, raw := range patterns {
		pat := strings.TrimSpace(raw)
		if pat == "" || strings.HasPrefix(pat, "#") {
			continue
		}
		if strings.ContainsAny(pat, "!?[]\\") {
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedPattern, raw)
		}
		anchored := strings.HasPrefix(pat, "/")
		pat = strings.TrimPrefix(pat, "/")
		if rest, ok := strings.CutPrefix(pat, "**/"); ok {
			pat, anchored = rest, false
		}
		pat = strings.TrimSuffix(strings.TrimSuffix(pat, "/**"), "/")
		if pat == "" || strings.Contains(pat, "*") {
			return nil, fmt.Errorf("%w: %q", ErrUnsupportedPattern, raw)
		}
		if anchored || strings.Contains(pat, "/") {
			t.addAnchored(pat)
		} else {
			t.names[pat] = struct{}{}
		}
	}
	return t, nil
}

func (t *IgnoreTrie) addAnchored(pat string) {
	n := t.root
	for seg := range strings.SplitSeq(pat, "/") {
		next := n.children[seg]
		if next == nil {
			next = &trieNode{}
			if n.children == nil {
				n.children = map[string]*trieNode{}
			}
			n.children[seg] = next
		}
		n = next
	}
	n.terminal = true
}

// Ignored reports whether rel (for example "node_modules/x/y.js") is ignored. It never allocates.
func (t *IgnoreTrie) Ignored(rel string) bool {
	if t == nil || t.root == nil {
		return false
	}
	n := t.root
	for rel != "" {
		seg := rel
		rest := ""
		if i := strings.IndexByte(rel, '/'); i >= 0 {
			seg, rest = rel[:i], rel[i+1:]
		}
		if _, ok := t.names[seg]; ok {
			return true
		}
		if n != nil {
			n = n.children[seg]
			if n != nil && n.terminal {
				return true
			}
		}
		if n == nil && len(t.names) == 0 {
			return false
		}
		rel = rest
	}
	return false
}
