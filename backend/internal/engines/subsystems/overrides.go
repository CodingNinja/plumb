package subsystems

import (
	"cmp"
	"encoding/json/v2"
	"fmt"
	"slices"
	"strings"
)

// The override ops (ledger subsystem_overrides.op).
const (
	OpRename     = "rename"
	OpMerge      = "merge"
	OpSplit      = "split"
	OpNotASystem = "not_a_system"
)

// Override is one human subsystem override (only human rows reach this package: the adapter reads Ledger.Human()).
type Override struct {
	ID, Op, Key, Value string
	At                 int64
}

// SplitSpec is the JSON value of a split override: the parts, each with a title and one root path under the
// split subsystem's roots.
type SplitSpec struct {
	Parts []SplitPart `json:"parts"`
}

// SplitPart is one part of a split.
type SplitPart struct {
	Title string `json:"title"`
	Root  string `json:"root"`
}

// ApplyOverrides applies overrides in order (At, then ID) to res and returns the new result; res is not changed.
// An override naming an unknown subsystem, a merge into itself or into an unknown key, and a malformed or empty
// value are skipped (a stale override is not an error). files are needed only to recount a split. Each change adds
// an "override <id>" reason to the derivation.
func ApplyOverrides(res *Result, overrides []Override, files []File, docPaths map[string]string) Result {
	subs := make(map[string]Subsystem, len(res.Subsystems))
	for _, s := range res.Subsystems {
		s.Roots, s.Reasons = slices.Clone(s.Roots), slices.Clone(s.Reasons)
		subs[s.Key] = s
	}
	mem := map[string]map[string]Member{}
	for _, m := range res.Members {
		if mem[m.Subsystem] == nil {
			mem[m.Subsystem] = map[string]Member{}
		}
		mem[m.Subsystem][m.Doc] = m
	}
	ovs := slices.Clone(overrides)
	slices.SortFunc(ovs, func(a, b Override) int { return cmp.Or(cmp.Compare(a.At, b.At), cmp.Compare(a.ID, b.ID)) })
	for _, o := range ovs {
		s, ok := subs[o.Key]
		if !ok {
			continue
		}
		note := fmt.Sprintf("%s%s: %s", OverrideReasonPrefix, o.ID, o.Op)
		switch o.Op {
		case OpRename:
			if strings.TrimSpace(o.Value) == "" {
				continue
			}
			s.Title, s.TitleBasis = strings.TrimSpace(o.Value), "user"
			s.Reasons = append(s.Reasons, note)
			subs[o.Key] = s
		case OpNotASystem:
			delete(subs, o.Key)
			delete(mem, o.Key)
			for k, c := range subs {
				if c.Parent == o.Key {
					c.Parent = s.Parent
					subs[k] = c
				}
			}
		case OpMerge:
			t, ok := subs[o.Value]
			if !ok || o.Value == o.Key {
				continue
			}
			t.Roots = sortedUnion(t.Roots, s.Roots)
			t.Files += s.Files
			t.Lines += s.Lines
			t.Reasons = append(t.Reasons, note+" "+o.Key)
			subs[o.Value] = t
			if mem[o.Value] == nil {
				mem[o.Value] = map[string]Member{}
			}
			for d, m := range mem[o.Key] {
				if old, ok := mem[o.Value][d]; !ok || m.Weight > old.Weight {
					m.Subsystem = o.Value
					mem[o.Value][d] = m
				}
			}
			delete(subs, o.Key)
			delete(mem, o.Key)
			for k, c := range subs {
				if c.Parent == o.Key {
					c.Parent = o.Value
					subs[k] = c
				}
			}
		case OpSplit:
			applySplit(subs, mem, &s, o, note, files, docPaths)
		}
	}
	out := Result{}
	for _, s := range subs {
		out.Subsystems = append(out.Subsystems, s)
	}
	slices.SortFunc(out.Subsystems, func(a, b Subsystem) int { return cmp.Compare(a.Key, b.Key) })
	for _, byDoc := range mem {
		for _, m := range byDoc {
			if _, ok := subs[m.Subsystem]; ok {
				out.Members = append(out.Members, m)
			}
		}
	}
	slices.SortFunc(out.Members, func(a, b Member) int { return cmp.Or(cmp.Compare(a.Subsystem, b.Subsystem), cmp.Compare(a.Doc, b.Doc)) })
	return out
}

func applySplit(subs map[string]Subsystem, mem map[string]map[string]Member, s *Subsystem, o Override, note string, files []File, docPaths map[string]string) {
	var spec SplitSpec
	if err := json.Unmarshal([]byte(o.Value), &spec); err != nil || len(spec.Parts) < 2 {
		return
	}
	var parts []Subsystem
	seen := map[string]bool{}
	for _, p := range spec.Parts {
		root := strings.Trim(p.Root, "/")
		if root == "" || strings.TrimSpace(p.Title) == "" || seen[root] || !underAny(s.Roots, root) {
			return
		}
		seen[root] = true
		key := Slug(root)
		if _, taken := subs[key]; taken && key != o.Key {
			return
		}
		parts = append(parts, Subsystem{
			Key: key, Title: strings.TrimSpace(p.Title), TitleBasis: "user", Kind: s.Kind, Roots: []string{root},
			Manifest: s.Manifest, Parent: s.Parent, Rule: s.Rule,
			Reasons: append(slices.Clone(s.Reasons), note),
		})
	}
	// Recount files for the parts; files outside every part stay with the first part's remainder: the original
	// subsystem keeps what no part claims only if it still has roots, which a split of whole roots never leaves.
	roots := map[string]int{}
	for i := range parts {
		roots[parts[i].Roots[0]] = i
	}
	for _, f := range files {
		if !underAny(s.Roots, f.Path) {
			continue
		}
		if i, ok := longestRootIdx(roots, f.Path); ok {
			parts[i].Files++
			parts[i].Lines += f.Lines
		}
	}
	delete(subs, o.Key)
	for _, p := range parts {
		subs[p.Key] = p
	}
	for k, c := range subs {
		if c.Parent == o.Key {
			c.Parent = parts[0].Key
			subs[k] = c
		}
	}
	old := mem[o.Key]
	delete(mem, o.Key)
	for d, m := range old {
		target := parts[0].Key
		if i, ok := longestRootIdx(roots, docPaths[d]); ok {
			target = parts[i].Key
		}
		m.Subsystem = target
		if mem[target] == nil {
			mem[target] = map[string]Member{}
		}
		mem[target][d] = m
	}
}

// underAny reports whether path equals or lies below one of roots.
func underAny(roots []string, path string) bool {
	for _, r := range roots {
		if path == r || strings.HasPrefix(path, r+"/") {
			return true
		}
	}
	return false
}

func sortedUnion(a, b []string) []string {
	out := slices.Concat(a, b)
	slices.Sort(out)
	return slices.Compact(out)
}
