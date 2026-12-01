package instructions

import (
	"cmp"
	"slices"
	"strings"
)

// Tool is one agent tool of the conventions: its stack layers, lowest precedence first.
type Tool struct {
	ID    string
	Stack []string
}

// Membership says that a file is an instruction file of one tool.
type Membership struct {
	Tool string
	// Layer is one of the tool's Stack layers ("root" or "nested" already resolved for tree files).
	Layer string
	// Globs are the scope globs: "**" for the whole repository, "dir/**" for a directory subtree, file globs for
	// rule files. Empty means the file names no scope (attached by hand): it is in no automatic stack.
	Globs []string
	// Imports is true when the tool follows @path imports of this file.
	Imports bool
}

// Import is one @import of a file.
type Import struct {
	// Raw is the import as written ("@docs/rules.md" without the "@").
	Raw string
	// Resolved is true when link_resolutions resolves it to a file.
	Resolved bool
	// TargetDoc and TargetPath name the document the import resolved to; "" when it is not a document.
	TargetDoc, TargetPath string
}

// File is one instruction file of a snapshot, or a document one of them imports (no Members: it is in a stack
// only through its importer).
type File struct {
	Doc, Path string
	Bytes     int
	Members   []Membership
	Imports   []Import
}

// Entry is one document of a stack, in reading order.
type Entry struct {
	Doc, Path     string
	TokensEst     int
	Imports       []string
	BrokenImports []string
}

// Stack is the effective stack of one agent in one directory ("" is the repository root).
type Stack struct {
	Agent, Directory string
	Entries          []Entry
	TokensEst        int
}

// Tokens is the token estimate of n bytes: ceil(n / 3.6).
func Tokens(n int) int {
	if n <= 0 {
		return 0
	}
	return (n*10 + 35) / 36
}

// SplitGlobs splits a scope fact ("a/**,b/**") at the commas outside braces.
func SplitGlobs(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '{':
			depth++
		case '}':
			depth = max(depth-1, 0)
		case ',':
			if depth == 0 {
				out = appendGlob(out, s[start:i])
				start = i + 1
			}
		}
	}
	return appendGlob(out, s[start:])
}

func appendGlob(out []string, g string) []string {
	if g = strings.TrimSpace(g); g != "" {
		out = append(out, g)
	}
	return out
}

// Prefix is the literal directory prefix of a glob: the leading segments without a wildcard, not counting the
// last segment of a glob that names a file ("src/a.ts" has prefix "src"; "a/b/**" has "a/b"; "**/*.ts" has "").
func Prefix(glob string) string {
	segs := strings.Split(strings.Trim(glob, "/"), "/")
	var lit []string
	wild := false
	for _, s := range segs {
		if strings.ContainsAny(s, "*?[{") {
			wild = true
			break
		}
		lit = append(lit, s)
	}
	if !wild && len(lit) > 0 {
		lit = lit[:len(lit)-1]
	}
	return strings.Join(lit, "/")
}

// within reports whether dir is prefix or below it ("" is the root and contains everything).
func within(dir, prefix string) bool {
	return prefix == "" || dir == prefix || strings.HasPrefix(dir, prefix+"/")
}

func depth(dir string) int {
	if dir == "" {
		return 0
	}
	return strings.Count(dir, "/") + 1
}

// applies reports whether the membership puts its file in the stack of dir: some scope glob has a literal prefix
// that is dir or one of its ancestors.
func (m *Membership) applies(dir string) bool {
	for _, g := range m.Globs {
		if within(dir, Prefix(g)) {
			return true
		}
	}
	return false
}

// Stacks computes the stacks of every agent. A stack is computed for each directory where some file's scope begins
// (the literal prefix of one of its globs) and kept only when it differs from the stack of the nearest kept
// ancestor directory: the stack of any other directory is the stack of its longest kept prefix (Lookup). Agents
// with no file in scope anywhere get no stack. The result is ordered by agent, then directory.
func Stacks(tools []Tool, files []File) []Stack {
	byDoc := make(map[string]*File, len(files))
	for i := range files {
		byDoc[files[i].Doc] = &files[i]
	}
	var out []Stack
	for _, t := range tools {
		dirs := map[string]struct{}{"": {}}
		for i := range files {
			for _, m := range files[i].Members {
				if m.Tool != t.ID {
					continue
				}
				for _, g := range m.Globs {
					dirs[Prefix(g)] = struct{}{}
				}
			}
		}
		order := make([]string, 0, len(dirs))
		for d := range dirs {
			order = append(order, d)
		}
		slices.SortFunc(order, func(a, b string) int {
			return cmp.Or(cmp.Compare(depth(a), depth(b)), cmp.Compare(a, b))
		})
		kept := map[string]*Stack{}
		for _, d := range order {
			s := stackAt(t, files, byDoc, d)
			if s == nil {
				continue
			}
			if parent := nearest(kept, d); parent != nil && sameEntries(parent, s) {
				continue
			}
			kept[d] = s
		}
		for _, d := range order {
			if s, ok := kept[d]; ok {
				out = append(out, *s)
			}
		}
	}
	slices.SortFunc(out, func(a, b Stack) int {
		return cmp.Or(cmp.Compare(a.Agent, b.Agent), cmp.Compare(a.Directory, b.Directory))
	})
	return out
}

// Lookup returns the stack that holds in dir: the one of its longest kept prefix, from the stacks of one agent.
func Lookup(stacks []Stack, agent, dir string) (Stack, bool) {
	var best *Stack
	for i := range stacks {
		s := &stacks[i]
		if s.Agent == agent && within(dir, s.Directory) && (best == nil || len(s.Directory) > len(best.Directory)) {
			best = s
		}
	}
	if best == nil {
		return Stack{}, false
	}
	return *best, true
}

func nearest(kept map[string]*Stack, dir string) *Stack {
	for d := dir; ; {
		i := strings.LastIndexByte(d, '/')
		if i < 0 {
			if d == "" {
				return nil
			}
			d = ""
		} else {
			d = d[:i]
		}
		if s, ok := kept[d]; ok {
			return s
		}
	}
}

func sameEntries(a, b *Stack) bool {
	return slices.EqualFunc(a.Entries, b.Entries, func(x, y Entry) bool { return x.Doc == y.Doc })
}

type placed struct {
	f     *File
	m     *Membership
	layer int
}

// stackAt builds the stack of one tool in dir, or nil when no file applies.
func stackAt(t Tool, files []File, byDoc map[string]*File, dir string) *Stack {
	var ps []placed
	for i := range files {
		f := &files[i]
		for j := range f.Members {
			m := &f.Members[j]
			if m.Tool != t.ID || !m.applies(dir) {
				continue
			}
			ps = append(ps, placed{f, m, slices.Index(t.Stack, m.Layer)})
			break
		}
	}
	if len(ps) == 0 {
		return nil
	}
	// Reading order: stack layer, then the shallower scope first, then path.
	slices.SortFunc(ps, func(a, b placed) int {
		return cmp.Or(
			cmp.Compare(a.layer, b.layer),
			cmp.Compare(depth(Prefix(a.m.Globs[0])), depth(Prefix(b.m.Globs[0]))),
			cmp.Compare(a.f.Path, b.f.Path),
		)
	})
	s := &Stack{Agent: t.ID, Directory: dir}
	seen := map[string]bool{}
	var add func(f *File, follow bool, hops int)
	add = func(f *File, follow bool, hops int) {
		if seen[f.Doc] {
			return
		}
		seen[f.Doc] = true
		e := Entry{Doc: f.Doc, Path: f.Path, TokensEst: Tokens(f.Bytes)}
		if follow {
			for _, im := range f.Imports {
				if im.Resolved {
					e.Imports = append(e.Imports, im.Raw)
				} else {
					e.BrokenImports = append(e.BrokenImports, im.Raw)
				}
			}
		}
		s.Entries = append(s.Entries, e)
		s.TokensEst += e.TokensEst
		if !follow || hops >= MaxImportDepth {
			return
		}
		for _, im := range f.Imports {
			if g, ok := byDoc[im.TargetDoc]; ok && im.Resolved && im.TargetDoc != "" {
				add(g, true, hops+1)
			}
		}
	}
	for _, p := range ps {
		add(p.f, p.m.Imports, 0)
	}
	return s
}
