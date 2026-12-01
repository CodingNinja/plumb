package rules_test

import (
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/rules"
)

var now = time.Date(2026, 11, 27, 0, 0, 0, 0, time.UTC)

// Every registered rule has plain words, and they follow design/copy/finding-cards.md (no jargon without a gloss).
func TestEveryRegisteredRuleHasPlainCopy(t *testing.T) {
	banned := []string{"orphan", "island", "provenance", "drift", "fingerprint", "authority score", "ledger", "heuristic", "reference"}
	for _, r := range derive.FindingRules() {
		id := r.ID.String()
		if r.Label == "" || r.Description == "" {
			t.Errorf("%s: Label and Description are required", id)
			continue
		}
		if strings.HasSuffix(r.Label, ".") || len(r.Label) > 60 {
			t.Errorf("%s: label %q must be short and have no full stop", id, r.Label)
		}
		if !strings.HasSuffix(r.Description, ".") || strings.ContainsAny(r.Description, "{}") || len(r.Description) > 200 {
			t.Errorf("%s: description %q must be one sentence with no placeholders", id, r.Description)
		}
		for _, w := range banned {
			if strings.Contains(strings.ToLower(r.Label+" "+r.Description), w) {
				t.Errorf("%s: %q uses %q, which needs a plain word", id, r.Label+" / "+r.Description, w)
			}
		}
	}
}

func TestCatalogIsOneCorePackOfEveryRegisteredRule(t *testing.T) {
	got := rules.Catalog(now)
	if len(got.Packs) != 1 || got.Packs[0].ID != engine.PackCore {
		t.Fatalf("packs = %+v, want only core", got.Packs)
	}
	if want := len(derive.FindingRules()); len(got.Packs[0].Rules) != want {
		t.Fatalf("core lists %d rules, registry has %d", len(got.Packs[0].Rules), want)
	}
	if err := got.Validate(); err != nil {
		t.Fatalf("result breaks the schema: %v", err)
	}
}

func TestBuildGroupsPacksAndOrdersThem(t *testing.T) {
	mk := func(id, pack, label string) engine.Rule {
		return engine.Rule{ID: engine.MustRuleID(id), Pack: pack, Label: label, Description: "A thing.",
			Category: engine.CategoryIntegrity, DefaultSeverity: engine.Low, Basis: engine.Observed}
	}
	got := rules.Build([]engine.Rule{
		mk("integrity.b@1", "zeta", "B"), mk("integrity.a@1", "alpha", "A"),
		mk("integrity.z@1", engine.PackCore, "Zed"), mk("integrity.y@1", engine.PackCore, "Why"),
	}, now)
	var ids []string
	for _, p := range got.Packs {
		ids = append(ids, p.ID)
	}
	if strings.Join(ids, ",") != "core,alpha,zeta" {
		t.Fatalf("pack order = %v, want core first then by title", ids)
	}
	if got.Packs[0].Rules[0].Label != "Why" {
		t.Fatalf("rules not ordered by label: %+v", got.Packs[0].Rules)
	}
	if got.Packs[1].Title != "alpha" || got.Packs[1].Summary == "" {
		t.Fatalf("an unknown pack shows under its id with a summary: %+v", got.Packs[1])
	}
}

func TestRuleWithoutWordsStillReadable(t *testing.T) {
	r := engine.Rule{ID: engine.MustRuleID("integrity.broken_link@1"), Pack: engine.PackCore, Category: engine.CategoryIntegrity,
		DefaultSeverity: engine.Low, Basis: engine.Observed}
	got := rules.Build([]engine.Rule{r}, now).Packs[0].Rules[0]
	if got.Label != "integrity broken link" || got.Description == "" || got.RuleVersion != 1 || got.Basis != gen.BasisObserved {
		t.Fatalf("entry = %+v", got)
	}
}
