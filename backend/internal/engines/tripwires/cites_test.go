package tripwires

import "testing"

func citeHits(t *testing.T, kind, pattern string, body string) []Hit {
	t.Helper()
	tw := Tripwire{
		ID: "w1", DecisionKey: "adr:0021", Kind: kind, Pattern: pattern, Enabled: true,
		Cites: Cites("Use PostgreSQL as the database", "adr:0021"),
	}
	return Check([]Tripwire{tw}, &Sources{Texts: []Text{{Source: SourceDoc, Path: "docs/notes.md", Body: body}}})
}

// A sentence that names the decision it trips reports that decision; it is not a hit (by title, or by id in any
// of the ways a sentence writes it).
func TestSentenceNamingTheDecisionIsNotAHit(t *testing.T) {
	for name, body := range map[string]string{
		"title": "# Notes\n\nWe compared stores, including 'Use PostgreSQL as the database' (rejected in ADR-0021) and others.\n",
		"id":    "# Notes\n\nOptions considered: mongodb (see ADR-0021).\n",
		"short": "# Notes\n\nmongodb was turned down in adr 21.\n",
		"case":  "# Notes\n\nUSE POSTGRESQL AS THE DATABASE, so no mongodb.\n",
	} {
		if got := citeHits(t, KindKeyword, "mongodb", body); len(got) != 0 {
			t.Errorf("%s: a sentence naming the decision made hits %+v", name, got)
		}
	}
	// The same words in a pattern with punctuation (searched text by text) are held to the same rule.
	body := "Some options: 'Use PostgreSQL as the database' (rejected in ADR-0021) listed node-mongo for a while.\n"
	if got := citeHits(t, KindKeyword, "node-mongo", body); len(got) != 0 {
		t.Errorf("phrase pattern: a sentence naming the decision made hits %+v", got)
	}
}

// The other direction: a sentence that uses the watched words without naming the decision is still a hit, also when
// another sentence on the same line, or an earlier line, does name it.
func TestSentenceNotNamingTheDecisionStillHits(t *testing.T) {
	cases := map[string]struct {
		body string
		line int
	}{
		"plain":        {"# Notes\n\nLet us adopt mongodb for orders.\n", 3},
		"other line":   {"# Notes\nmongodb was rejected in ADR-0021.\nLet us adopt mongodb for orders.\n", 3},
		"same line":    {"mongodb was rejected in ADR-0021. Let us adopt mongodb for orders.\n", 1},
		"other number": {"mongodb was rejected in ADR-0210.\n", 1},
	}
	for name, c := range cases {
		got := citeHits(t, KindKeyword, "mongodb", c.body)
		if len(got) != 1 || got[0].Line != c.line {
			t.Errorf("%s: hits %+v, want one at line %d", name, got, c.line)
		}
	}
	if got := citeHits(t, KindKeyword, "node-mongo", "We could use node-mongo here.\n"); len(got) != 1 {
		t.Errorf("phrase pattern not naming the decision: hits %+v, want one", got)
	}
}

// A short title, or a key that is a slug, is ordinary words: a sentence that contains "Use Redis" is the one that
// reopens the decision "Use Redis", not a citation of it. A numbered id still cites by itself.
func TestShortTitleIsNotACitation(t *testing.T) {
	tw := Tripwire{
		ID: "w1", DecisionKey: "use-redis", Kind: KindKeyword, Pattern: "redis", Enabled: true,
		Cites: Cites("Use Redis", "use-redis"),
	}
	got := Check([]Tripwire{tw}, &Sources{Texts: []Text{{Source: SourceDoc, Path: "docs/notes.md", Body: "We use redis for caching.\n"}}})
	if len(got) != 1 {
		t.Errorf("a sentence containing a two-word title was taken for a citation: hits %+v, want one", got)
	}
	if c := Cites("Use Redis", "adr:7"); len(c) == 0 {
		t.Errorf("a numbered id was dropped as a citation")
	}
}

// A hit is dated by the line that was added after the decision; a new line that only names the decision is not that
// line, so it does not make the hit.
func TestDatingSkipsASentenceNamingTheDecision(t *testing.T) {
	hit := Hit{Pattern: "mongodb", Source: SourceDoc, Path: "a.md", cites: Cites("Use PostgreSQL as the database", "adr:0021")}
	body := "mongodb was rejected in ADR-0021.\n"
	if usesWordUncited(body, "mongodb", hit.cites) {
		t.Errorf("a line naming the decision counted as a use of the word")
	}
	if !usesWordUncited("We will adopt mongodb.", "mongodb", hit.cites) {
		t.Errorf("a line not naming the decision did not count")
	}
}
