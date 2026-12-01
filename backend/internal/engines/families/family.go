package families

import (
	"cmp"
	"maps"
	"slices"
)

// Doc is one document of the snapshot with what the engine needs to know about it.
type Doc struct {
	// ID is the document uid, Path its path in the snapshot and ContentOID its content.
	ID, Path, ContentOID string
	// Intent is snapshot_documents.intent.
	Intent string
	// ChangedAt is the commit time (Unix seconds) of the commit that last changed the content; 0 when unknown.
	ChangedAt int64
	// Inbound is the number of other documents that link to this one (links@1 doc -> doc REFERENCES edges).
	Inbound int
	// Refs are the outbound reference targets, one id per distinct target ("doc:<uid>", "file:<path>",
	// "symbol:<key>"). Order does not matter.
	Refs []string
	// Headings are the heading texts of the document.
	Headings []string
}

// Family is a set of at least MinFamilySize documents of one directory with the same stem.
type Family struct {
	Dir, Stem string
	// Scope is the Families scope value of the members ("" without a scope function).
	Scope string
	// Members are sorted by path; Winner indexes the document that wins (§10.7: most inbound links, then the most
	// recent content change, then the smallest path).
	Members []*Doc
	Winner  int
}

// Families groups docs by (directory, stem) and returns the groups of at least MinFamilySize documents, sorted by
// directory then stem. A document whose stem is empty is in no family. scope is the subsystem seam (m5-31): when it
// is not nil, a document whose scope is not empty is grouped by (scope, stem) alone, so documents in different
// directories of one subsystem can form a family (Dir is then the directory the members share, "" when they differ);
// a document with an empty scope, and every document when scope is nil, is grouped by (directory, stem), the v1 rule.
func Families(docs []Doc, scope func(*Doc) string) []Family {
	type key struct{ dir, scope, stem string }
	groups := map[key][]*Doc{}
	for i := range docs {
		d := &docs[i]
		stem := Stem(d.Path)
		if stem == "" {
			continue
		}
		k := key{dir: Dir(d.Path), stem: stem}
		if scope != nil {
			if k.scope = scope(d); k.scope != "" {
				k.dir = ""
			}
		}
		groups[k] = append(groups[k], d)
	}
	keys := slices.SortedFunc(maps.Keys(groups), func(a, b key) int {
		return cmp.Or(cmp.Compare(a.dir, b.dir), cmp.Compare(a.stem, b.stem), cmp.Compare(a.scope, b.scope))
	})
	var out []Family
	for _, k := range keys {
		members := groups[k]
		if len(members) < MinFamilySize {
			continue
		}
		slices.SortFunc(members, func(a, b *Doc) int { return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.ID, b.ID)) })
		dir := k.dir
		if k.scope != "" {
			dir = Dir(members[0].Path)
			for _, m := range members[1:] {
				if Dir(m.Path) != dir {
					dir = ""
					break
				}
			}
		}
		out = append(out, Family{Dir: dir, Stem: k.stem, Scope: k.scope, Members: members, Winner: winner(members)})
	}
	return out
}

// winner is the index of the winning document of members, which are sorted by path: the most inbound links, then
// the most recent content change (a document with an unknown time loses to one with a known time), then the first
// by path.
func winner(members []*Doc) int {
	best := 0
	for i := 1; i < len(members); i++ {
		a, b := members[i], members[best]
		if c := cmp.Or(cmp.Compare(a.Inbound, b.Inbound), cmp.Compare(a.ChangedAt, b.ChangedAt)); c > 0 {
			best = i
		}
	}
	return best
}
