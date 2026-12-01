package attribution

import "testing"

func TestDecide(t *testing.T) {
	weather := Ref{ID: "system:weather", Name: "Weather"}
	readme := Ref{ID: "doc:d1", Name: "README.md"}
	ev := []Evidence{{Ref: "doc:d1#S2", Quote: "Weather fetches the forecast", Text: "Weather fetches the forecast every hour."}}
	base := Attribution{Kind: SystemSummary, Subject: weather, Target: readme, Confidence: 0.95, Margin: 0.6, Evidence: ev, Source: Heuristic}

	with := func(f func(*Attribution)) Attribution { a := base; f(&a); return a }
	cases := []struct {
		name   string
		a      Attribution
		want   Verdict
		reason string
	}{
		{"strong heuristic", base, Show, ""},
		{"weak heuristic", with(func(a *Attribution) { a.Confidence = 0.5 }), NotSure, "Not sure which document describes Weather."},
		{"close race", with(func(a *Attribution) { a.Margin = 0.05 }), NotSure, "Not sure which document describes Weather."},
		{"no evidence", with(func(a *Attribution) { a.Evidence = nil }), NotSure, "Not sure which document describes Weather."},
		{"no candidate", with(func(a *Attribution) { a.Target = Ref{} }), Hide, "Plumb found no document that describes Weather."},
		{"ai with real quote", with(func(a *Attribution) { a.Source = AI }), Show, ""},
		{"ai with made-up quote", with(func(a *Attribution) {
			a.Source = AI
			a.Evidence = []Evidence{{Ref: "doc:d1#S2", Quote: "Weather is the billing service", Text: ev[0].Text}}
		}), NotSure, "Not sure which document describes Weather."},
		{"person beats a weak score", with(func(a *Attribution) { a.Source = Person; a.Confidence = 0; a.Evidence = nil }), Show, "You chose this."},
		{"person says none", with(func(a *Attribution) { a.Source = Person; a.Target = Ref{} }), Hide, "You chose to leave this out for Weather."},
		{"unknown kind", with(func(a *Attribution) { a.Kind = "pack.new" }), NotSure, "Not sure about this link for Weather."},
	}
	for _, c := range cases {
		d := Decide(c.a)
		if d.Verdict != c.want || d.Reason != c.reason {
			t.Errorf("%s: got %s %q, want %s %q", c.name, d.Verdict, d.Reason, c.want, c.reason)
		}
		if d.Verdict != Show && d.Target != nil {
			t.Errorf("%s: a %s decision carries a value %+v", c.name, d.Verdict, *d.Target)
		}
		if d.Verdict == NotSure && (d.Why == "" || d.Next == "") {
			t.Errorf("%s: not sure without a why or a next step: %+v", c.name, d)
		}
	}

	// Plumb's match and the AI disagree: neither is shown; a person's choice settles it.
	other := with(func(a *Attribution) { a.Source = AI; a.Target = Ref{ID: "doc:d2"}; a.Evidence = ev })
	if _, d := Settle([]Attribution{base, other}); d.Verdict != NotSure || d.Target != nil {
		t.Fatalf("disagreement: %+v", d)
	}
	picked := with(func(a *Attribution) { a.Source = Person; a.Target = Ref{ID: "doc:d2"} })
	if _, d := Settle([]Attribution{base, other, picked}); d.Verdict != Show || d.Target.ID != "doc:d2" {
		t.Fatalf("person choice: %+v", d)
	}
}
