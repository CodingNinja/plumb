package judged

import "testing"

func TestJudge(t *testing.T) {
	for _, c := range []struct {
		name string
		base string
		over []Override
		want string
		ovr  bool
	}{
		{"base", "completed", nil, "completed", false},
		{"unknown base reads as active", "", nil, "active", false},
		{"override wins", "active", []Override{{Lifecycle: "archived", At: 5}}, "archived", true},
		{"newest override wins", "active", []Override{{Lifecycle: "archived", At: 5}, {Lifecycle: "historical", At: 9}}, "historical", true},
		{"tie keeps the first", "active", []Override{{Lifecycle: "archived", At: 5}, {Lifecycle: "historical", At: 5}}, "archived", true},
		{"supersession", "active", []Override{{SupersededBy: "d2", At: 1}}, "superseded", true},
		{"explicit active override", "archived", []Override{{Lifecycle: "active", At: 1}}, "active", true},
		{"invalid lifecycle ignored", "completed", []Override{{Lifecycle: "zombie", At: 1}}, "completed", false},
		{"empty override ignored", "completed", []Override{{At: 1}}, "completed", false},
	} {
		got, ovr := Judge(c.base, c.over)
		if got != c.want || ovr != c.ovr {
			t.Errorf("%s: got %q %v, want %q %v", c.name, got, ovr, c.want, c.ovr)
		}
	}
}

func TestResolveOrder(t *testing.T) {
	const day = 24 * 60 * 60 * 1000
	draft := FinalInput{Base: "active", AgentCreated: true, CreatedMs: 100 * day, AsOfMs: 103 * day}
	for _, c := range []struct {
		name  string
		in    FinalInput
		final string
		basis string
	}{
		{"override beats everything", FinalInput{Base: "active", Overrides: []Override{{Lifecycle: "active", At: 1}}, Band: "stale", Validity: "drifted"}, "active", BasisOverride},
		{"override archived", FinalInput{Base: "active", Overrides: []Override{{Lifecycle: "archived", At: 1}}, Band: "stale"}, "archived", BasisOverride},
		{"base not active beats stale", FinalInput{Base: "completed", Band: "stale"}, "completed", BasisBase},
		{"stale", FinalInput{Base: "active", Band: "stale", Validity: "drifted"}, "needs_review", BasisStale},
		{"evidence broken", FinalInput{Base: "active", Band: "fresh", Validity: "evidence_broken"}, "needs_review", BasisEvidenceBroken},
		{"drifted", FinalInput{Base: "active", Band: "drifting", Validity: "drifted"}, "needs_review", BasisDrifted},
		{"suspected inaccurate is not needs_review", FinalInput{Base: "active", Band: "fresh", Validity: "suspected_inaccurate"}, "active", BasisActive},
		{"needs_review beats draft", withBand(&draft, "stale"), "needs_review", BasisStale},
		{"draft", draft, "draft", BasisDraft},
		{"draft: 7 days is over", func() FinalInput { d := draft; d.AsOfMs = 107 * day; return d }(), "active", BasisActive},
		{"draft: just under 7 days", func() FinalInput { d := draft; d.AsOfMs = 107*day - 1; return d }(), "draft", BasisDraft},
		{"draft: created after as_of", func() FinalInput { d := draft; d.CreatedMs = 104 * day; return d }(), "draft", BasisDraft},
		{"draft: inbound link", func() FinalInput { d := draft; d.HasInbound = true; return d }(), "active", BasisActive},
		{"draft: human commit", func() FinalInput { d := draft; d.HumanCommitSince = true; return d }(), "active", BasisActive},
		{"draft: not agent", func() FinalInput { d := draft; d.AgentCreated = false; return d }(), "active", BasisActive},
		{"draft: unknown creation time", func() FinalInput { d := draft; d.CreatedMs = 0; return d }(), "active", BasisActive},
		{"plain", FinalInput{Base: "active", Band: "fresh", Validity: "verified_current"}, "active", BasisActive},
	} {
		in := c.in
		r := Resolve(&in)
		if r.Final != c.final || r.Basis != c.basis {
			t.Errorf("%s: got %q/%q, want %q/%q", c.name, r.Final, r.Basis, c.final, c.basis)
		}
	}
}

func withBand(in *FinalInput, band string) FinalInput { out := *in; out.Band = band; return out }

func TestSessionArtifact(t *testing.T) {
	for _, c := range []struct {
		name string
		in   SessionInput
		want bool
	}{
		{"summary at root", SessionInput{Path: "SESSION_SUMMARY_1.md", InSession: true}, true},
		{"analysis by name", SessionInput{Path: "AUTH_ANALYSIS.md", InSession: true}, true},
		{"notes by name", SessionInput{Path: "API_NOTES.md", InSession: true}, true},
		{"session prefix", SessionInput{Path: "SESSION.md", InSession: true}, true},
		{"intent investigation", SessionInput{Path: "why-slow.md", Intent: "investigation", InSession: true}, true},
		{"intent plan in notes dir", SessionInput{Path: "notes/step.md", Intent: "plan", InSession: true}, true},
		{"not in a session", SessionInput{Path: "SESSION_SUMMARY_1.md"}, false},
		{"inbound link", SessionInput{Path: "SESSION_SUMMARY_1.md", InSession: true, HasInbound: true}, false},
		{"deep docs path", SessionInput{Path: "docs/guide/API_NOTES.md", InSession: true}, false},
		{"other intent and name", SessionInput{Path: "README.md", Intent: "readme", InSession: true}, false},
		{"lower case name", SessionInput{Path: "my_summary.md", InSession: true}, false},
		{"scratch dir", SessionInput{Path: "scratch/a/b.md", Intent: "session_notes", InSession: true}, true},
	} {
		in := c.in
		if got := SessionArtifact(&in); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
