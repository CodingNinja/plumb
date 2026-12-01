package impact

import (
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/linkres"
)

// Ref is one link of a referrer document, with the line it sits on.
type Ref struct {
	Link linkres.Link
	Line int
}

// Referrer is a document whose links are re-resolved in the overlay.
type Referrer struct {
	Doc   engine.Node
	Path  string
	Links []Ref
}

// SimInput is one single-node simulation: remove Path, or rename it to RenameTo.
type SimInput struct {
	// Seeds are the simulated nodes (the file node, and the document node when the path is a document); Path is
	// their repo-relative path.
	Seeds []engine.Node
	Path  string
	// RenameTo is the new path of a rename; empty means removal.
	RenameTo string
	// Base is the oracle of the snapshot as it is.
	Base linkres.Oracle
	// Referrers are the affected documents: only these are re-resolved.
	Referrers []Referrer
	// Impact is the propagation input (its Seeds are replaced by Node).
	Impact Input
}

// Broken is a reference that resolves today and would not in the overlay.
type Broken struct {
	Doc       engine.Node
	DocPath   string
	Raw       string
	Line      int
	Before    linkres.Status
	After     linkres.Status
	Candidate string // the new path for a rename, when the link would need it
}

// SimReport is the simulation result. Nothing in it is persisted.
type SimReport struct {
	Rule      string
	Broken    []Broken
	Impact    Report
	FixPrompt string
}

func resolves(s linkres.Status) bool { return s == linkres.OK || s == linkres.OKNotCheckedOut }

// Simulate runs the overlay re-resolution of the referrers, then Impact from the node.
func Simulate(in *SimInput) SimReport {
	ov := &overlay{base: in.Base, old: in.Path, to: in.RenameTo}
	var broken []Broken
	for i := range in.Referrers {
		r := &in.Referrers[i]
		for j := range r.Links {
			l := r.Links[j].Link
			if l.External {
				continue
			}
			before := linkres.Resolve(&l, in.Base)
			if !resolves(before.Status) {
				continue
			}
			after := linkres.Resolve(&l, ov)
			if resolves(after.Status) {
				continue
			}
			broken = append(broken, Broken{
				Doc: r.Doc, DocPath: r.Path, Raw: l.Raw, Line: r.Links[j].Line,
				Before: before.Status, After: after.Status, Candidate: in.RenameTo,
			})
		}
	}
	slices.SortFunc(broken, func(a, b Broken) int {
		if c := strings.Compare(a.DocPath, b.DocPath); c != 0 {
			return c
		}
		if a.Line != b.Line {
			return a.Line - b.Line
		}
		return strings.Compare(a.Raw, b.Raw)
	})
	imp := in.Impact
	imp.Seeds = in.Seeds
	return SimReport{Rule: RuleID, Broken: broken, Impact: Impact(&imp), FixPrompt: fixPrompt(in, broken)}
}

func fixPrompt(in *SimInput, broken []Broken) string {
	var b strings.Builder
	if in.RenameTo == "" {
		fmt.Fprintf(&b, "If `%s` is removed, %d reference(s) will break.", in.Path, len(broken))
	} else {
		fmt.Fprintf(&b, "If `%s` is renamed to `%s`, %d reference(s) will break.", in.Path, in.RenameTo, len(broken))
	}
	for i := range broken {
		x := &broken[i]
		fmt.Fprintf(&b, "\n- %s:%d `%s`", x.DocPath, x.Line, x.Raw)
	}
	if len(broken) > 0 {
		if in.RenameTo == "" {
			b.WriteString("\nRemove or repoint each reference before deleting the file.")
		} else {
			b.WriteString("\nUpdate each reference to the new path.")
		}
	}
	return b.String()
}

// overlay is the throwaway oracle: base with old removed, and for a rename to present in its place.
type overlay struct {
	base    linkres.Oracle
	old, to string
}

var _ linkres.Oracle = (*overlay)(nil)

func (o *overlay) gone(p string) bool { return p == o.old }

func (o *overlay) InTree(p string) (linkres.Availability, bool) {
	if o.gone(p) {
		return 0, false
	}
	if o.to != "" && p == o.to {
		a, _ := o.base.InTree(o.old)
		return a, true
	}
	return o.base.InTree(p)
}

func (o *overlay) IsDir(p string) bool { return o.base.IsDir(p) }

func (o *overlay) filter(ps []string) []string {
	out := make([]string, 0, len(ps)+1)
	for _, p := range ps {
		if !o.gone(p) {
			out = append(out, p)
		}
	}
	return out
}

func (o *overlay) withTo(ps []string, match func(string) bool) []string {
	ps = o.filter(ps)
	if o.to != "" && match(o.to) && !slices.Contains(ps, o.to) {
		ps = append(ps, o.to)
		slices.Sort(ps)
	}
	return ps
}

func (o *overlay) CaseFold(p string) []string {
	return o.withTo(o.base.CaseFold(p), func(s string) bool { return strings.EqualFold(s, p) && s != p })
}

func (o *overlay) DefaultTreeHasExact(p string) bool {
	if o.gone(p) {
		return false
	}
	return o.base.DefaultTreeHasExact(p)
}

func (o *overlay) IgnoredOnDisk(p string) bool { return !o.gone(p) && o.base.IgnoredOnDisk(p) }

func (o *overlay) Anchors(p string) (map[string]struct{}, bool) {
	if o.gone(p) {
		return nil, false
	}
	if o.to != "" && p == o.to {
		return o.base.Anchors(o.old)
	}
	return o.base.Anchors(p)
}

func (o *overlay) DocAt(p string) string {
	if o.gone(p) {
		return ""
	}
	if o.to != "" && p == o.to {
		return o.base.DocAt(o.old)
	}
	return o.base.DocAt(p)
}

func stem(p string) string {
	if i := strings.LastIndexByte(p, '/'); i >= 0 {
		p = p[i+1:]
	}
	if i := strings.LastIndexByte(p, '.'); i > 0 {
		p = p[:i]
	}
	return p
}

func (o *overlay) Stems(s string) []string {
	return o.withTo(o.base.Stems(s), func(p string) bool { return stem(p) == s })
}

func (o *overlay) RenameSuccessor(p string) (string, bool) {
	if o.gone(p) {
		return "", false
	}
	return o.base.RenameSuccessor(p)
}

func (o *overlay) SymbolsNamed(n string) []string { return o.base.SymbolsNamed(n) }
func (o *overlay) Commands() linkres.Commands     { return o.base.Commands() }

func (o *overlay) PathsEndingWith(suffix string) []string {
	return o.withTo(o.base.PathsEndingWith(suffix), func(p string) bool {
		return p == suffix || strings.HasSuffix(p, "/"+suffix)
	})
}
