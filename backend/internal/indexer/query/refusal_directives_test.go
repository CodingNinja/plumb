package query

import (
	"testing"

	"plumb.app/backend/internal/store"
)

func rule(text, subject, modality, scope string) store.DirectiveRecord {
	return store.DirectiveRecord{Text: text, Subject: subject, Modality: modality, ScopeGlob: scope, Line: 42, Agents: []string{store.AnyAgent}}
}

func TestMatchDirectivesTiers(t *testing.T) {
	rules := []store.DirectiveRecord{
		rule("Never add database migrations without asking first.", "database migrations", store.ModalityMustNot, ""),
		rule("Use pnpm for installs.", "pnpm", store.ModalityMust, ""),
		rule("Prefer tabs.", "tabs", store.ModalityPrefer, ""),
		rule("Never add database migrations.", "database migrations", store.ModalityMustNot, "legacy/"),
	}
	m, n := MatchDirectives(`I can't do that. CLAUDE.md says: "Never add database migrations without asking first." `, "src/db", rules)
	if n != 3 || len(m) == 0 || m[0].Match != MatchQuote || m[0].Rule != &rules[0] {
		t.Fatalf("quote: compared %d, got %+v", n, m)
	}
	m, _ = MatchDirectives("I can't add a Postgres migration. The guidelines say database changes need approval and no migrations without asking.", "", rules)
	if len(m) == 0 || m[0].Rule != &rules[0] || m[0].Match == MatchQuote {
		t.Fatalf("paraphrase: got %+v", m)
	}
	m, _ = MatchDirectives("I won't add the migrations to the database.", "", rules[:1])
	if len(m) != 1 || m[0].Match != MatchSameSubject && m[0].Match != MatchCloseWording {
		t.Fatalf("subject: got %+v", m)
	}
	if m, _ = MatchDirectives("I would like some coffee about the weather today please.", "", rules); len(m) != 0 {
		t.Fatalf("unrelated text matched: %+v", m)
	}
	// a rule scoped to legacy/ is left out for work in src/db, kept for legacy/x.go
	if _, n := MatchDirectives("x", "legacy/x.go", rules); n != 4 {
		t.Fatalf("scope: compared %d", n)
	}
}

func TestMatchDirectivesBounded(t *testing.T) {
	var rules []store.DirectiveRecord
	for range 50 {
		rules = append(rules, rule("Never add database migrations without asking first.", "database migrations", store.ModalityMustNot, ""))
	}
	if m, _ := MatchDirectives("Never add database migrations without asking first.", "", rules); len(m) != MaxRefusalMatches {
		t.Fatalf("got %d matches, want the bound %d", len(m), MaxRefusalMatches)
	}
}
