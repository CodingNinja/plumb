package linkres

import (
	"path"
	"slices"
	"strings"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/markdown/parse"
)

// Status is a link_resolutions.status value (APP_DESIGN §9.2).
type Status string

// The statuses. external_ok and external_broken are written by the consented
// external check, never by Resolve.
const (
	OK                Status = "ok"
	OKNotCheckedOut   Status = "ok_not_checked_out"
	MissingFile       Status = "missing_file"
	MissingAnchor     Status = "missing_anchor"
	CaseMismatch      Status = "case_mismatch"
	Ambiguous         Status = "ambiguous"
	OutsideRepo       Status = "outside_repo"
	IgnoredTarget     Status = "ignored_target"
	ExternalUnchecked Status = "external_unchecked"
	ExternalOK        Status = "external_ok"
	ExternalBroken    Status = "external_broken"
	MissingSymbol     Status = "missing_symbol"
	MissingCommand    Status = "missing_command"
)

// Availability says whether a path that is in the snapshot tree can be read
// from the disk right now.
type Availability int

// The availabilities of a tree-present path.
const (
	// OnDisk: the file is materialised.
	OnDisk Availability = iota
	// Dataless: a cloud placeholder (APFS dataless file).
	Dataless
	// NotCheckedOut: outside the sparse-checkout cone.
	NotCheckedOut
	// BlobUnavailable: a partial-clone blob that is not local.
	BlobUnavailable
)

// Commands are the repo's command facts (scripts, make and just targets, the
// package manager), taken from facts and not from the disk.
type Commands struct {
	// Scripts are the package.json script names.
	Scripts []string
	// MakeTargets and JustTargets are the declared targets and recipes.
	MakeTargets []string
	JustTargets []string
	// PackageManager is "npm", "pnpm", "yarn" or "bun"; "" when unknown.
	PackageManager string
}

// Oracle is what the links pass knows about the snapshot, in memory. Paths are
// repo-relative and "/" separated. Every method must be a pure lookup.
type Oracle interface {
	// InTree reports whether path is a file in the snapshot tree and how
	// available it is on disk.
	InTree(path string) (Availability, bool)
	// IsDir reports whether path is a directory of the snapshot tree.
	IsDir(path string) bool
	// CaseFold returns the tree files whose path equals path ignoring case.
	CaseFold(path string) []string
	// DefaultTreeHasExact reports whether the default-branch tree has path
	// with exactly this case.
	DefaultTreeHasExact(path string) bool
	// IgnoredOnDisk reports whether path is git-ignored but present on disk.
	IgnoredOnDisk(path string) bool
	// Anchors returns the heading anchors of the document at path; ok is
	// false when path is not an anchored document.
	Anchors(path string) (anchors map[string]struct{}, ok bool)
	// DocAt returns the document uid at path, or "".
	DocAt(path string) string
	// Stems returns the document paths whose file stem is stem.
	Stems(stem string) []string
	// RenameSuccessor returns where lineage says path went.
	RenameSuccessor(path string) (string, bool)
	// SymbolsNamed returns the keys of the symbols called name.
	SymbolsNamed(name string) []string
	// Commands returns the command facts.
	Commands() Commands
	// PathsEndingWith returns the files whose path ends with suffix on a
	// path-component boundary (the path itself included).
	PathsEndingWith(suffix string) []string
}

// dirSuffixer is an Oracle that can also say whether some folder's path ends with a given suffix on a path-component
// boundary, so a mention of a folder from below the root resolves like a mention of a file does.
type dirSuffixer interface {
	DirEndingWith(suffix string) bool
}

// Link is the part of a parsed link the resolver needs.
type Link struct {
	Kind doc.LinkKind
	Raw  string
	// Destination is the destination or mention text as written; wikilinks
	// carry their page name here.
	Destination string
	// TargetPath is the target as written and cleaned: "/" first for a
	// root-relative target, else relative to FromDocPath's directory (it may
	// start with "../"). Path mentions name a path as written, unjoined.
	TargetPath   string
	TargetAnchor string
	External     bool
	// FromDocPath is the repo-relative path of the document holding the link.
	FromDocPath string
}

// Resolution is one link_resolutions row (minus the ids).
type Resolution struct {
	Status          Status
	TargetPath      string
	TargetDoc       string
	TargetSymbolKey string
	// Candidates lists the other possible targets, sorted: the paths of an
	// ambiguous or case-mismatched link, the keys of an ambiguous symbol.
	Candidates []string
	// RenamedTo is where lineage says a missing target went.
	RenamedTo string
}

// Resolve resolves one link against o, in the order of APP_DESIGN §10.5.
func Resolve(l *Link, o Oracle) Resolution {
	if l.External || l.Kind == doc.LinkURLMention {
		return Resolution{Status: ExternalUnchecked}
	}
	switch l.Kind {
	case doc.LinkWikilink:
		return resolveWikilink(l, o)
	case doc.LinkPathMention:
		return resolvePathMention(l, o)
	case doc.LinkSymbolMention:
		return resolveSymbol(l, o)
	case doc.LinkCommandMention:
		return resolveCommand(l, o)
	default: // inline, reference, autolink, image, html, import
		return resolveRelative(l, o)
	}
}

// escapes reports whether a cleaned path was left climbing out of the root.
func escapes(p string) bool { return p == ".." || strings.HasPrefix(p, "../") }

// Written is the stored form of a written link destination (links.target_path): the path parse.NormalizeTarget
// gives with no document directory, "/" first when the destination is root-relative, or "" when it names no path
// (external, a pure fragment, empty). It does not depend on where the document sits, so a content stored once per
// blob holds the same links at every path; Join resolves it for one path.
func Written(dest string) string {
	t := parse.NormalizeTarget("", dest)
	switch {
	case t.External || t.Path == "":
		return ""
	case strings.HasPrefix(strings.TrimSpace(dest), "/"):
		return "/" + t.Path
	}
	return t.Path
}

// Join resolves a target as written (Link.TargetPath of a relative link)
// against the document at fromDocPath: a root-relative target drops its "/",
// any other is joined with the document's directory. A target that climbs out
// of the root keeps its leading "../". It gives what parse.NormalizeTarget
// gives for the destination written in a document at fromDocPath.
func Join(target, fromDocPath string) string {
	if target == "" {
		return ""
	}
	var p string
	if rest, ok := strings.CutPrefix(target, "/"); ok {
		p = path.Join(".", rest)
	} else {
		p = path.Join(path.Dir(strings.TrimPrefix(fromDocPath, "/")), target)
	}
	if p == "" {
		return "."
	}
	return p
}

func resolveRelative(l *Link, o Oracle) Resolution {
	p := Join(l.TargetPath, l.FromDocPath)
	if p == "" {
		if l.TargetAnchor == "" {
			// The adapter kept no path and no fragment for a relative,
			// non-external destination: it could not keep it inside the root.
			return Resolution{Status: OutsideRepo}
		}
		p = l.FromDocPath // a pure #fragment points into the same document
	}
	if escapes(p) {
		return Resolution{Status: OutsideRepo}
	}
	if av, ok := o.InTree(p); ok {
		return present(p, av, l.TargetAnchor, o)
	}
	if folds := withoutPath(sorted(o.CaseFold(p)), p); len(folds) > 0 {
		if o.DefaultTreeHasExact(p) {
			// A case-only rename in progress on a case-insensitive disk:
			// the link is right on the default branch (§10.17).
			return Resolution{Status: OK, TargetPath: p, TargetDoc: o.DocAt(p)}
		}
		return Resolution{Status: CaseMismatch, TargetPath: folds[0], TargetDoc: o.DocAt(folds[0]), Candidates: folds}
	}
	if o.IgnoredOnDisk(p) {
		return Resolution{Status: IgnoredTarget, TargetPath: p}
	}
	if o.IsDir(p) {
		return Resolution{Status: OK, TargetPath: p}
	}
	r := Resolution{Status: MissingFile, TargetPath: p}
	r.RenamedTo, _ = o.RenameSuccessor(p)
	return r
}

// present resolves a target that is in the tree.
func present(p string, av Availability, anchor string, o Oracle) Resolution {
	r := Resolution{Status: OK, TargetPath: p, TargetDoc: o.DocAt(p)}
	if av != OnDisk {
		r.Status = OKNotCheckedOut
		return r
	}
	if anchor != "" && !hasAnchor(o, p, anchor) {
		r.Status = MissingAnchor
	}
	return r
}

// hasAnchor is true when the target is not an anchored document (a line
// anchor into source, say) or has the heading anchor, compared exactly or
// ignoring case as GitHub's fragment scrolling does.
func hasAnchor(o Oracle, p, anchor string) bool {
	set, ok := o.Anchors(p)
	if !ok {
		return true
	}
	if _, hit := set[anchor]; hit {
		return true
	}
	low := anchor
	for a := range set {
		if strings.EqualFold(a, low) {
			return true
		}
	}
	return false
}

func resolveWikilink(l *Link, o Oracle) Resolution {
	name := strings.TrimSpace(l.Destination)
	if name == "" {
		name = strings.TrimSpace(l.TargetPath)
	}
	stem := strings.TrimSuffix(name, ".md")
	cands := sorted(o.Stems(stem))
	switch len(cands) {
	case 0:
		return Resolution{Status: MissingFile}
	case 1:
		av, ok := o.InTree(cands[0])
		if !ok {
			av = OnDisk
		}
		return present(cands[0], av, l.TargetAnchor, o)
	}
	return Resolution{Status: Ambiguous, Candidates: cands}
}

func resolvePathMention(l *Link, o Oracle) Resolution {
	p := l.TargetPath
	if p == "" {
		p = strings.TrimSpace(l.Destination)
	}
	if p == "" || escapes(p) {
		return Resolution{Status: MissingFile, TargetPath: p}
	}
	cands := sorted(o.PathsEndingWith(p))
	if slices.Contains(cands, p) {
		cands = []string{p} // a full path from the root names exactly one file
	}
	switch len(cands) {
	case 0:
		if d := strings.TrimRight(p, "/"); d != "" && o.IsDir(d) {
			return Resolution{Status: OK, TargetPath: d} // a mention of a directory
		}
		if d := strings.TrimRight(p, "/"); d != "" {
			// A folder named from below the root ("codegen/py_runtime/" for workbench/pkg/codegen/py_runtime), the
			// way a file's trailing path already resolves.
			if s, ok := o.(dirSuffixer); ok && s.DirEndingWith(d) {
				return Resolution{Status: OK, TargetPath: d}
			}
		}
		r := Resolution{Status: MissingFile, TargetPath: p}
		r.RenamedTo, _ = o.RenameSuccessor(p)
		return r
	case 1:
		av, ok := o.InTree(cands[0])
		if !ok {
			av = OnDisk
		}
		return present(cands[0], av, "", o)
	}
	return Resolution{Status: Ambiguous, Candidates: cands}
}

func resolveSymbol(l *Link, o Oracle) Resolution {
	name := strings.Trim(strings.TrimSpace(firstNonEmpty(l.Destination, l.Raw)), "`")
	if parse.ForeignDotted(name) {
		return Resolution{Status: MissingSymbol}
	}
	if i := strings.IndexByte(name, '('); i >= 0 {
		name = name[:i]
	}
	keys := sorted(o.SymbolsNamed(name))
	if len(keys) == 0 {
		if i := strings.LastIndexAny(name, ".:#"); i >= 0 && i < len(name)-1 {
			keys = sorted(o.SymbolsNamed(name[i+1:]))
		}
	}
	if len(keys) == 0 {
		return Resolution{Status: MissingSymbol}
	}
	r := Resolution{Status: OK, TargetSymbolKey: keys[0]}
	if len(keys) > 1 {
		r.Candidates = keys
	}
	return r
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// sorted returns a sorted, de-duplicated copy of s.
func sorted(s []string) []string {
	out := slices.Clone(s)
	slices.Sort(out)
	return slices.Compact(out)
}

func withoutPath(s []string, p string) []string {
	return slices.DeleteFunc(s, func(x string) bool { return x == p })
}
