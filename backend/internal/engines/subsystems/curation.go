package subsystems

import (
	"cmp"
	"slices"
	"strings"
)

// Corrections from .plumb/curation.json (design/ideas.ai-curator.md section 3): a person said which system a
// document belongs to, or which document is a system's source of truth. Plumb's matching applies them after its own
// guess and the human overrides, so the guess for that item never comes back; deleting the entry returns to the
// guess. A correction is a Person attribution: it wins outright (attribution.Decide).

// The correction kinds this engine applies (curation.KindMembership, curation.KindSourceOfTruth).
const (
	CorrectMembership    = "membership"
	CorrectSourceOfTruth = "source_of_truth"
	// CorrectNone is the answer that means "nothing": the document is in no system, the system has no source of
	// truth (curation.None).
	CorrectNone = "none"
)

// CurationReasonPrefix starts a derivation reason that records an applied correction.
const CurationReasonPrefix = "curation "

// ReasonChosen is the reason of a member a person put in the system (the System page shows it as is).
const ReasonChosen = "You chose this"

// Correction is one entry of the corrections file; the adapter maps curation.Entry to it.
type Correction struct {
	// Kind is CorrectMembership or CorrectSourceOfTruth; other kinds are not this engine's and are skipped.
	Kind string
	// Subject: the document (its path or id) for a membership, the system (its key or name) for a source of truth.
	Subject string
	// Answer: the system (its key or name) for a membership, the document (path or id) for a source of truth; or
	// CorrectNone.
	Answer string
	Who    string
}

// Curated is what ApplyCuration did: the corrections it applied and the ones it skipped (a subject or answer that is
// not in this snapshot, or a kind this engine does not apply).
type Curated struct{ Applied, Skipped int }

// ApplyCuration applies cs in order to res and returns the new result; res is not changed. docs are the snapshot's
// documents, to find a document named by its path. A membership puts the document in that one system (a direct
// member, reason ReasonChosen) and out of every other, or out of all with CorrectNone. A source of truth sets the
// system's Canonical document (and makes it a member), or records that it has none. Each applied correction adds a
// CurationReasonPrefix reason to the system's derivation, so a later run knows to derive again without it.
func ApplyCuration(res *Result, cs []Correction, docs []Doc) (Result, Curated) {
	out := Result{Subsystems: slices.Clone(res.Subsystems), Members: slices.Clone(res.Members)}
	for i := range out.Subsystems {
		out.Subsystems[i].Reasons = slices.Clone(out.Subsystems[i].Reasons)
	}
	var st Curated
	for _, c := range cs {
		ok := false
		switch c.Kind {
		case CorrectMembership:
			ok = curateMembership(&out, c, docs)
		case CorrectSourceOfTruth:
			ok = curateSource(&out, c, docs)
		}
		if ok {
			st.Applied++
		} else {
			st.Skipped++
		}
	}
	slices.SortFunc(out.Members, func(a, b Member) int { return cmp.Or(cmp.Compare(a.Subsystem, b.Subsystem), cmp.Compare(a.Doc, b.Doc)) })
	return out, st
}

func curateMembership(r *Result, c Correction, docs []Doc) bool {
	doc, ok := findDoc(docs, c.Subject)
	if !ok {
		return false
	}
	target := -1
	if !isNone(c.Answer) {
		if target = findSystem(r.Subsystems, c.Answer); target < 0 {
			return false
		}
	}
	note := CurationReasonPrefix + CorrectMembership + " " + doc.Path + ": " + who(c)
	left := map[string]bool{}
	r.Members = slices.DeleteFunc(r.Members, func(m Member) bool {
		if m.Doc == doc.ID {
			left[m.Subsystem] = true
		}
		return m.Doc == doc.ID
	})
	if target < 0 {
		// The note on each system the document left makes a later run derive again once the entry is deleted.
		for i := range r.Subsystems {
			if left[r.Subsystems[i].Key] {
				r.Subsystems[i].Reasons = append(r.Subsystems[i].Reasons, note)
			}
		}
		return true
	}
	s := &r.Subsystems[target]
	r.Members = append(r.Members, Member{Subsystem: s.Key, Doc: doc.ID, Weight: 1, Tier: TierDirect, Reason: ReasonChosen})
	s.Reasons = append(s.Reasons, note)
	return true
}

func curateSource(r *Result, c Correction, docs []Doc) bool {
	i := findSystem(r.Subsystems, c.Subject)
	if i < 0 {
		return false
	}
	s := &r.Subsystems[i]
	if isNone(c.Answer) {
		s.Canonical = ""
		s.Reasons = append(s.Reasons, CurationReasonPrefix+CorrectSourceOfTruth+" none: "+who(c))
		return true
	}
	doc, ok := findDoc(docs, c.Answer)
	if !ok {
		return false
	}
	s.Canonical = doc.ID
	s.Reasons = append(s.Reasons, CurationReasonPrefix+CorrectSourceOfTruth+" "+doc.Path+": "+who(c))
	if !slices.ContainsFunc(r.Members, func(m Member) bool { return m.Subsystem == s.Key && m.Doc == doc.ID }) {
		r.Members = append(r.Members, Member{Subsystem: s.Key, Doc: doc.ID, Weight: 1, Tier: TierDirect, Reason: ReasonChosen})
	}
	return true
}

// ChosenSource reports whether a system's derivation reasons say a person chose its source of truth (Canonical,
// "" for none).
func ChosenSource(reasons []string) bool {
	return slices.ContainsFunc(reasons, func(r string) bool {
		return strings.HasPrefix(r, CurationReasonPrefix+CorrectSourceOfTruth+" ")
	})
}

// HasCuration reports whether res holds a correction applied by an earlier pass.
func HasCuration(res *Result) bool {
	for _, s := range res.Subsystems {
		if slices.ContainsFunc(s.Reasons, func(r string) bool { return strings.HasPrefix(r, CurationReasonPrefix) }) {
			return true
		}
	}
	return false
}

func isNone(s string) bool { return strings.EqualFold(strings.TrimSpace(s), CorrectNone) }

func who(c Correction) string {
	if w := strings.TrimSpace(c.Who); w != "" {
		return w
	}
	return "person"
}

// findDoc finds a document by its path (with or without a leading "./" or "/") or its id ("doc:<uid>" or "<uid>").
func findDoc(docs []Doc, name string) (Doc, bool) {
	n := strings.TrimSpace(name)
	id := strings.TrimPrefix(n, "doc:")
	p := strings.TrimPrefix(strings.TrimPrefix(n, "./"), "/")
	for _, d := range docs {
		if d.Path == p || d.ID == id {
			return d, true
		}
	}
	return Doc{}, false
}

// findSystem finds a system by its key ("system:<key>" or "<key>"), else by its name, ignoring case.
func findSystem(subs []Subsystem, name string) int {
	n := strings.TrimPrefix(strings.TrimSpace(name), "system:")
	if i := slices.IndexFunc(subs, func(s Subsystem) bool { return s.Key == n }); i >= 0 {
		return i
	}
	return slices.IndexFunc(subs, func(s Subsystem) bool { return strings.EqualFold(strings.TrimSpace(s.Title), n) })
}
