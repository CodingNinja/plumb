package imports

import (
	"cmp"
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
)

// Resolver places imports among the files of one snapshot. Build it once per run with NewResolver.
type Resolver struct {
	files map[string]bool
	// dirFirst is the first file (by path) of each directory with that extension: dir + "\x00" + ext.
	dirFirst map[string]string
	// goMods maps a module path to its go.mod directory ("" for the root).
	goMods []goMod
	// swiftTargets maps a SwiftPM target name to the first .swift file of each Sources/<name> directory.
	swiftTargets map[string][]string
}

type goMod struct{ module, dir string }

// NewResolver indexes paths (every file of the snapshot) and modules (go.mod directory -> module path).
func NewResolver(paths []string, modules map[string]string) *Resolver {
	r := &Resolver{files: make(map[string]bool, len(paths)), dirFirst: map[string]string{}, swiftTargets: map[string][]string{}}
	sorted := slices.Clone(paths)
	slices.Sort(sorted)
	seenTarget := map[string]bool{}
	for _, p := range sorted {
		r.files[p] = true
		dir, ext := path.Dir(p), path.Ext(p)
		if ext == ".go" && strings.HasSuffix(p, "_test.go") {
			continue
		}
		if k := dir + "\x00" + ext; r.dirFirst[k] == "" {
			r.dirFirst[k] = p
		}
		if ext == ".swift" {
			if root, name, ok := swiftTarget(p); ok && !seenTarget[root] {
				seenTarget[root] = true
				r.swiftTargets[name] = append(r.swiftTargets[name], p)
			}
		}
	}
	for dir, m := range modules {
		if m != "" {
			r.goMods = append(r.goMods, goMod{module: m, dir: dir})
		}
	}
	slices.SortFunc(r.goMods, func(a, b goMod) int {
		return cmp.Or(cmp.Compare(len(b.module), len(a.module)), cmp.Compare(a.dir, b.dir))
	})
	return r
}

// swiftTarget finds the Sources/<name> (or Tests/<name>) directory p is in: root is that directory.
func swiftTarget(p string) (root, name string, ok bool) {
	parts := strings.Split(p, "/")
	for i := len(parts) - 2; i >= 1; i-- {
		if parts[i-1] == "Sources" || parts[i-1] == "Tests" {
			return strings.Join(parts[:i+1], "/"), parts[i], true
		}
	}
	return "", "", false
}

// Target is where an import leads: a file of the snapshot (File) or an outside package (Package), never both. Both
// empty means the import is left out: the standard library, the file itself, or one the rules cannot place.
type Target struct{ File, Package string }

// Resolve places the import spec of the file from (in lang).
func (r *Resolver) Resolve(lang, from, spec string) Target {
	var t Target
	switch lang {
	case LangGo:
		t = r.goTarget(spec)
	case LangSwift:
		t = r.swiftTarget(from, spec)
	case LangTS:
		t = r.tsTarget(from, spec)
	case LangPython:
		t = r.pyTarget(from, spec)
	}
	if t.File == from {
		return Target{}
	}
	return t
}

func (r *Resolver) goTarget(spec string) Target {
	for _, m := range r.goMods {
		if rest, ok := strings.CutPrefix(spec, m.module); ok && (rest == "" || rest[0] == '/') {
			dir := path.Clean(path.Join(m.dir, strings.TrimPrefix(rest, "/")))
			if dir == "." {
				dir = "."
			}
			if f := r.dirFirst[dir+"\x00.go"]; f != "" {
				return Target{File: f}
			}
			return Target{} // the module's own package, not in this snapshot (a build tag or a deleted folder)
		}
	}
	first, _, _ := strings.Cut(spec, "/")
	if !strings.Contains(first, ".") {
		return Target{} // the standard library
	}
	return Target{Package: spec}
}

func (r *Resolver) swiftTarget(from, module string) Target {
	cands := r.swiftTargets[module]
	if len(cands) == 0 {
		if swiftSystem[module] {
			return Target{}
		}
		return Target{Package: module}
	}
	best, bestLen := "", -1
	for _, c := range cands {
		if n := commonPrefix(c, from); n > bestLen {
			best, bestLen = c, n
		}
	}
	if root, _, ok := swiftTarget(from); ok && strings.HasPrefix(best, root+"/") {
		return Target{} // the file's own target
	}
	return Target{File: best}
}

var tsExts = []string{"", ".ts", ".tsx", ".d.ts", ".js", ".jsx", ".mjs", ".cjs", "/index.ts", "/index.tsx", "/index.js", "/index.jsx"}

func (r *Resolver) tsTarget(from, spec string) Target {
	if strings.HasPrefix(spec, "./") || strings.HasPrefix(spec, "../") || spec == "." || spec == ".." {
		base := path.Join(path.Dir(from), spec)
		if strings.HasPrefix(base, "../") || base == ".." {
			return Target{}
		}
		stems := []string{base}
		if ext := path.Ext(base); ext == ".js" || ext == ".jsx" || ext == ".mjs" || ext == ".cjs" {
			stems = append(stems, strings.TrimSuffix(base, ext)) // ESM TypeScript writes ./x.js for x.ts
		}
		for _, s := range stems {
			for _, e := range tsExts {
				if r.files[s+e] && !strings.HasSuffix(s+e, "/") {
					return Target{File: s + e}
				}
			}
		}
		return Target{}
	}
	if strings.HasPrefix(spec, "node:") || strings.HasPrefix(spec, "/") || strings.Contains(spec, ":") {
		return Target{}
	}
	parts := strings.Split(spec, "/")
	name := parts[0]
	if strings.HasPrefix(name, "@") && len(parts) > 1 {
		name += "/" + parts[1]
	}
	if nodeBuiltin[name] || name == "@" || strings.HasPrefix(name, "@/") || name == "~" {
		return Target{}
	}
	return Target{Package: name}
}

func (r *Resolver) pyTarget(from, spec string) Target {
	dots := len(spec) - len(strings.TrimLeft(spec, "."))
	mod := strings.ReplaceAll(spec[dots:], ".", "/")
	try := func(dir string) string {
		base := path.Join(dir, mod)
		if mod == "" {
			base = dir
		}
		for _, c := range []string{base + ".py", path.Join(base, "__init__.py")} {
			if c = strings.TrimPrefix(c, "./"); r.files[c] {
				return c
			}
		}
		return ""
	}
	dir := path.Dir(from)
	if dots > 0 {
		for range dots - 1 {
			dir = path.Dir(dir)
		}
		if f := try(dir); f != "" {
			return Target{File: f}
		}
		return Target{}
	}
	for d := dir; ; d = path.Dir(d) {
		if f := try(d); f != "" {
			return Target{File: f}
		}
		if d == "." || d == "/" || d == "" {
			break
		}
	}
	top, _, _ := strings.Cut(spec, ".")
	if pyStdlib[top] {
		return Target{}
	}
	return Target{Package: top}
}

func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// File is one source file to read: its path, language and bytes.
type File struct {
	Path, Lang string
	Src        []byte
}

// Edges returns the imports@1 edges of files: a file -> file DEPENDS_ON for an import of another file of the
// snapshot, a file -> dependency DEPENDS_ON for an outside package, one edge per (file, target) with the first
// line as evidence, direct tier (the statement is in the file).
func (r *Resolver) Edges(files []File) []engine.Edge {
	var out []engine.Edge
	for i := range files {
		f := &files[i]
		seen := map[engine.Node]bool{}
		for _, im := range Parse(f.Lang, f.Src) {
			t := r.Resolve(f.Lang, f.Path, im.Spec)
			dst := engine.Node{Kind: engine.NodeFile, ID: t.File}
			if t.File == "" {
				if t.Package == "" {
					continue
				}
				dst = engine.Node{Kind: engine.NodeDependency, ID: t.Package}
			}
			if seen[dst] {
				continue
			}
			seen[dst] = true
			out = append(out, engine.Edge{
				Src: engine.Node{Kind: engine.NodeFile, ID: f.Path}, Type: engine.EdgeDependsOn, Dst: dst,
				Tier: engine.Direct, Confidence: 1,
				Evidence: &engine.Evidence{Kind: engine.EvidenceLiteralMatch, Path: f.Path, StartLine: im.Line, EndLine: im.Line,
					Excerpt: cut(im.Raw, 200)},
			})
		}
	}
	slices.SortFunc(out, func(a, b engine.Edge) int {
		return cmp.Or(cmp.Compare(a.Src.ID, b.Src.ID), cmp.Compare(a.Dst.Kind, b.Dst.Kind), cmp.Compare(a.Dst.ID, b.Dst.ID))
	})
	return out
}

func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n]
}
