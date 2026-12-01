package conformance

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestRealVerificationRoundTrip is the Verify sheet and the inspector's lock tab against the real service (lead-88): both
// ops are bound and listed in welcome ops[], an unverified document reads as "unknown" with a proposal and no
// lockfile (nothing is guessed), and documents.verify then documents.verification round-trips the lockfile; repeating
// the verify with the same idempotency outcome records one verification.
func TestRealVerificationRoundTrip(t *testing.T) {
	r := openReal(t, false)
	guardTree(t, r.env.Root)
	p := r.fixtureParams()

	s := r.serve()
	welcome := asAnyStrings(s.Welcome["ops"])
	for _, m := range []string{gen.MethodDocumentsVerification, gen.MethodDocumentsVerify} {
		if !slices.Contains(welcome, m) {
			t.Errorf("welcome ops[] lacks %s", m)
		}
		if !r.bound(m) {
			t.Fatalf("%s is not bound in the real service", m)
		}
	}
	// Over the session, as the Mac app asks: no method-not-found.
	if f := s.request(gen.MethodDocumentsVerification, map[string]any{"scope": r.scope, "doc_uid": p.doc}); f.Error != nil {
		t.Fatalf("documents.verification over the session: %v", f.Error)
	}

	read := map[string]any{"scope": r.scope, "doc_uid": p.doc}
	before := r.ok(gen.MethodDocumentsVerification, read)
	if _, has := before["lockfile"]; has {
		t.Errorf("an unverified document has a lockfile: %v", before["lockfile"])
	}
	if v, _ := before["validity"].(map[string]any); asStr(v, "state") == "verified_current" {
		t.Errorf("an unverified document reads %v", v)
	}
	proposal, _ := before["proposal"].(map[string]any)
	head := asStr(proposal, "head_commit")
	if head == "" {
		t.Fatalf("the proposal has no head_commit: %v", proposal)
	}
	var ids []string
	for _, d := range asList(proposal["dependencies"]) {
		if d["default_checked"] == true {
			ids = append(ids, asStr(d, "dependency_id"))
		}
	}
	if ids == nil {
		ids = []string{}
	}

	verify := func() map[string]any {
		return r.ok(gen.MethodDocumentsVerify, map[string]any{
			"doc_uid": p.doc, "commit": head, "dependency_ids": ids, "note": "checked by hand",
			"_meta": map[string]any{"repo_id": p.repo, "idempotency_key": "lead-88-verify"},
		})
	}
	res := verify()
	if v, _ := res["validity"].(map[string]any); asStr(v, "state") != "verified_current" {
		t.Errorf("verify answered validity %v, want verified_current", v)
	}
	if again := verify(); asStr(again, "judgment_id") != asStr(res, "judgment_id") {
		t.Errorf("verifying twice recorded %s then %s", asStr(res, "judgment_id"), asStr(again, "judgment_id"))
	}

	after := r.ok(gen.MethodDocumentsVerification, read)
	lf, _ := after["lockfile"].(map[string]any)
	if lf == nil || asStr(lf, "commit") != head || asStr(lf, "note") != "checked by hand" {
		t.Fatalf("documents.verification after verify has lockfile %v, want commit %s and the note", lf, head)
	}
	if got := len(asList(lf["entries"])); got != len(ids) {
		t.Errorf("lockfile has %d entries, want the %d locked dependencies", got, len(ids))
	}
	if v, _ := after["validity"].(map[string]any); asStr(v, "state") != "verified_current" {
		t.Errorf("validity after verify %v, want verified_current", v)
	}
}
