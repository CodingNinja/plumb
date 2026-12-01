package evidence

import (
	"fmt"

	"plumb.app/backend/internal/intelligence"
)

// ChangeVersion is one side of a document change: its content oid and Markdown.
type ChangeVersion struct {
	ContentOID string
	Markdown   []byte
}

// Change is change.explain's input for one revision of a document: the sentences the revision removed or rewrote
// (role "old") and the ones it added or rewrote (role "new"), each section's changes led by its heading so the model
// sees where a sentence sits. Unchanged sentences are left out, so a long document with a one-line edit is a small
// input. Ref "doc:<uid>#S<n>" numbers the sentence within its own version and Hash is that version's content oid.
// The subject is the change "<uid>@<commit>". Each side gets half the task's evidence budget; a side that needs less
// leaves the rest to the other. ok is false when no sentence differs (a whitespace or code-only edit needs no
// explanation).
func Change(repoID, docUID, commit string, old, new ChangeVersion) (in *intelligence.Input, ok bool) {
	spec, _ := intelligence.Lookup(intelligence.TaskChangeExplain)
	in = &intelligence.Input{
		Task: intelligence.TaskChangeExplain, RepoID: repoID,
		Subject: intelligence.Subject{Kind: "change", ID: docUID + "@" + commit},
	}
	oldS, newS := parse(old.Markdown), parse(new.Markdown)
	oldEv := side(docUID, old.ContentOID, "old", oldS, onlyIn(oldS, newS))
	newEv := side(docUID, new.ContentOID, "new", newS, onlyIn(newS, oldS))
	if len(oldEv) == 0 && len(newEv) == 0 {
		return in, false
	}
	nOld := min(len(oldEv), max(spec.MaxEvidence/2, spec.MaxEvidence-len(newEv)))
	in.Evidence = append(oldEv[:nOld:nOld], newEv[:min(len(newEv), spec.MaxEvidence-nOld)]...)
	return in, true
}

// onlyIn returns the positions of a's sentences that b lacks, counting repeats (a sentence twice in a and once in b
// keeps its second copy).
func onlyIn(a, b []sentence) []int {
	have := map[string]int{}
	for _, s := range b {
		have[s.text]++
	}
	var out []int
	for i, s := range a {
		if have[s.text] > 0 {
			have[s.text]--
			continue
		}
		out = append(out, i)
	}
	return out
}

// side is one version's evidence: the changed sentences in document order, each section's run led by its heading
// (once, and not twice when the heading itself changed).
func side(uid, oid, role string, all []sentence, changed []int) []intelligence.Evidence {
	var ev []intelligence.Evidence
	add := func(i int) {
		ev = append(ev, intelligence.Evidence{Ref: fmt.Sprintf("doc:%s#S%d", uid, i), Hash: oid, Text: all[i].text, Role: role})
	}
	led := -1
	for _, i := range changed {
		if h := all[i].heading; h >= 0 && h != led {
			led = h
			if h != i {
				add(h)
			}
		}
		add(i)
	}
	return ev
}
