package lists_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/lists"
	"plumb.app/backend/internal/store"
)

const fixture = "entropy-small/telltale"

func newCatalogue(t *testing.T) (*daemontest.Env, *kit.Catalogue) {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, f := range lists.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	return env, cat
}

func call(t *testing.T, env *daemontest.Env, cat *kit.Catalogue, method string, params map[string]any, out any) error {
	t.Helper()
	params["scope"] = map[string]any{"repo_id": env.Repo.ID().String(), "kind": "default"}
	raw, err := json.Marshal(params)
	if err != nil {
		t.Fatal(err)
	}
	res, err := cat.Ops()[method](t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

// TestOpsAnswerValidPages calls each list op against the indexed fixture: the page decodes, validates against the
// catalogue's schema, and following next_cursor to the end gives every row once.
func TestOpsAnswerValidPagesAndFilters(t *testing.T) {
	env, cat := newCatalogue(t)
	var sys gen.SystemsListResult
	if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 1}, &sys); err != nil {
		t.Fatal(err)
	}
	if err := sys.Validate(); err != nil {
		t.Fatal(err)
	}
	var dec gen.DecisionsListResult
	if err := call(t, env, cat, gen.MethodDecisionsList, map[string]any{"limit": 1}, &dec); err != nil {
		t.Fatal(err)
	}
	if err := dec.Validate(); err != nil {
		t.Fatal(err)
	}
	var ide gen.IdeasListResult
	if err := call(t, env, cat, gen.MethodIdeasList, map[string]any{"limit": 1}, &ide); err != nil {
		t.Fatal(err)
	}
	if err := ide.Validate(); err != nil {
		t.Fatal(err)
	}
	t.Logf("first pages: %d systems, %d decisions, %d ideas (cursors %q %q %q)", len(sys.Systems), len(dec.Decisions), len(ide.Ideas),
		sys.NextCursor, dec.NextCursor, ide.NextCursor)
	// Status filters: an unknown status is refused, known ones narrow the page.
	for _, m := range []string{gen.MethodDecisionsList, gen.MethodIdeasList} {
		var out map[string]any
		if err := call(t, env, cat, m, map[string]any{"statuses": []string{"nonsense"}}, &out); err == nil {
			t.Errorf("%s accepted an unknown status", m)
		}
	}
	var filtered gen.DecisionsListResult
	if err := call(t, env, cat, gen.MethodDecisionsList, map[string]any{"statuses": []string{"accepted", "rejected"}}, &filtered); err != nil {
		t.Fatal(err)
	}
	for _, d := range filtered.Decisions {
		if d.Status != "accepted" && d.Status != "rejected" {
			t.Errorf("decision %q has status %q", d.Key, d.Status)
		}
	}
	// Paging one at a time visits every system once.
	seen := map[string]bool{}
	cursor := ""
	for range 1000 {
		var page gen.SystemsListResult
		p := map[string]any{"limit": 1}
		if cursor != "" {
			p["cursor"] = cursor
		}
		if err := call(t, env, cat, gen.MethodSystemsList, p, &page); err != nil {
			t.Fatal(err)
		}
		for _, s := range page.Systems {
			if seen[s.Key] {
				t.Fatalf("system %q came twice", s.Key)
			}
			seen[s.Key] = true
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	checkDetailOps(t, env, cat)
}

// TestAgentContextOps: directives.list and stacks.list answer valid pages from the real daemon's index handle (the
// DirectiveReader is on it), page one row at a time without repeats, and an agent filter narrows the directives.
func TestAgentContextOps(t *testing.T) {
	env, cat := newCatalogue(t)
	seen := map[string]bool{}
	cursor := ""
	for range 1000 {
		var page gen.DirectivesListResult
		p := map[string]any{"limit": 1}
		if cursor != "" {
			p["cursor"] = cursor
		}
		if err := call(t, env, cat, gen.MethodDirectivesList, p, &page); err != nil {
			t.Fatal(err)
		}
		if err := page.Validate(); err != nil {
			t.Fatal(err)
		}
		for _, d := range page.Directives {
			id := d.DocUID + "/" + d.Key + "/" + string(rune(d.Line))
			if seen[id] {
				t.Fatalf("directive %q came twice", id)
			}
			seen[id] = true
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	var stacks gen.StacksListResult
	if err := call(t, env, cat, gen.MethodStacksList, map[string]any{}, &stacks); err != nil {
		t.Fatal(err)
	}
	if err := stacks.Validate(); err != nil {
		t.Fatal(err)
	}
	t.Logf("%d directives, %d stacks", len(seen), len(stacks.Stacks))
	if len(seen) == 0 {
		t.Fatal("the fixture has instruction files but directives.list is empty")
	}
	var none gen.DirectivesListResult
	if err := call(t, env, cat, gen.MethodDirectivesList, map[string]any{"agent": "no-such-agent"}, &none); err != nil {
		t.Fatal(err)
	}
	for _, d := range none.Directives {
		if !slices.Contains(d.Agents, "*") {
			t.Errorf("directive %q does not apply to the agent asked for: %v", d.Key, d.Agents)
		}
	}
}

func TestRowMapping(t *testing.T) {
	when := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	s := store.SubsystemRecord{Key: "engine-trim", Title: "Engine Trim", TitleBasis: "path", Kind: "module", Status: "implemented", Coverage: "thin",
		RootPaths: []string{"engine/trim"}, SourceFiles: 3, SourceLines: 120, Derivation: store.Derivation{Rule: "manifest", Reasons: []string{"has go.mod"}}}
	row := lists.SystemRowOf(&s)
	if row.Key != "engine-trim" || row.SourceLines != 120 || row.DerivationRule != "manifest" || len(row.DerivationReasons) != 1 {
		t.Errorf("system row %+v", row)
	}
	d := store.DecisionRecord{Key: "adr:0007", Title: "Use X", Status: store.DecisionAccepted, SourceKind: store.SourceADR, Basis: "observed", DecidedAt: when,
		SourcePath: "decisions/0007.md", SourceLine: 4, Decision: "We use X."}
	d.SourceDocID = "doc-1"
	dr := lists.DecisionRowOf(&d, "Engine Trim")
	if dr.Status != "accepted" || dr.SourceKind != "adr" || dr.Basis != gen.Basis("observed") || !dr.DecidedAt.Equal(when) || dr.DecidedCommit != "" {
		t.Errorf("decision row %+v", dr)
	}
	if dr.SourceDocUID != "doc-1" || dr.SubsystemTitle != "Engine Trim" {
		t.Errorf("decision row lost its document or system title: %+v", dr)
	}
	i := store.IdeaRecord{Key: "idea:1", Title: "Try Y", Status: store.IdeaOpenQuestion, Basis: "inferred", Extractor: "rule:madr-options@1", SourceDocID: "doc-2", RelatedPaths: `["src/trim.go",""]`}
	ir := lists.IdeaRowOf(&i, "docs/y.md")
	if ir.Status != "open_question" || ir.SourcePath != "docs/y.md" || ir.Extractor != "rule:madr-options@1" {
		t.Errorf("idea row %+v", ir)
	}
	if ir.SourceDocUID == "" || len(ir.RelatedPaths) != 1 || ir.RelatedPaths[0] != "src/trim.go" {
		t.Errorf("idea row related paths or document: %+v", ir)
	}
	if lists.IdeaRowOf(&i, "").SourceDocUID != "" {
		t.Error("an idea whose document has no path in the scope offers a document to open")
	}
	dv := store.DirectiveRecord{Key: "k", Line: 7, Text: "Never use npm.", Modality: store.ModalityMustNot, Agents: []string{store.AnyAgent}, IsAbsolute: true}
	if r := lists.DirectiveRowOf(&dv, "AGENTS.md"); r.SourcePath != "AGENTS.md" || r.Line != 7 || r.Modality != "must_not" || !r.IsAbsolute || len(r.Agents) != 1 {
		t.Errorf("directive row %+v", r)
	}
	sk := store.StackRecord{Agent: "claude", Directory: "", TokensEst: 90, Entries: []store.StackEntry{{Path: "CLAUDE.md", TokensEst: 90}}}
	if r := lists.StackRowOf(&sk); r.Agent != "claude" || r.TokensEst != 90 || len(r.Entries) != 1 || r.Entries[0].Imports == nil {
		t.Errorf("stack row %+v", r)
	}
}

func TestAssumptionsAndOptions(t *testing.T) {
	got := lists.AssumptionsOf(`[{"text":"no subscription support","evidence_ids":["e1"],"state":"changed"},{"text":""},{"text":"x"}]`)
	if len(got) != 2 || got[0].State != "changed" || got[1].State != "unknown" {
		t.Errorf("assumptions %+v", got)
	}
	if len(lists.AssumptionsOf("")) != 0 || len(lists.AssumptionsOf("not json")) != 0 {
		t.Error("empty or unreadable assumptions give something")
	}
	opts := lists.OptionsOf([]store.DecisionOption{{Title: "Polling", Outcome: store.OptionChosen, Reason: "simple"}})
	if len(opts) != 1 || opts[0].Outcome != "chosen" || opts[0].Reason != "simple" {
		t.Errorf("options %+v", opts)
	}
}

// checkDetailOps calls systems.get for every system of the fixture and decisions.get for its decisions: each answer
// validates, belongs to the key asked for, and an unknown key is not_found. (Part of the one test that boots the
// fixture daemon: starting it takes minutes on a loaded machine.)
func checkDetailOps(t *testing.T, env *daemontest.Env, cat *kit.Catalogue) {
	t.Helper()
	var sys gen.SystemsListResult
	if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 200}, &sys); err != nil {
		t.Fatal(err)
	}
	for _, s := range sys.Systems {
		var got gen.SystemsGetResult
		if err := call(t, env, cat, gen.MethodSystemsGet, map[string]any{"key": s.Key}, &got); err != nil {
			t.Fatalf("systems.get %q: %v", s.Key, err)
		}
		if err := got.Validate(); err != nil {
			t.Fatalf("systems.get %q: %v", s.Key, err)
		}
		if got.System.Key != s.Key {
			t.Errorf("systems.get %q answered %q", s.Key, got.System.Key)
		}
		// b2-24: the page's facts. Every system has a capsule (stored, or built from the same inputs), and its
		// document count is the list's.
		if got.Capsule == nil || got.Capsule.Markdown == "" || got.Capsule.TokenEstimate <= 0 {
			t.Errorf("systems.get %q: no capsule", s.Key)
		}
		if got.System.Documents != s.Documents || got.System.SourceOfTruthState != s.SourceOfTruthState {
			t.Errorf("systems.get %q facts %d/%q, list %d/%q", s.Key, got.System.Documents, got.System.SourceOfTruthState, s.Documents, s.SourceOfTruthState)
		}
		t.Logf("system %s: docs %d, source %q (%s), freshness %q, open %d, 7d %d, claims at risk %d, code %d, instructions %d, recent %d",
			s.Key, s.Documents, s.SourceOfTruthPath, s.SourceOfTruthState, s.Freshness, s.OpenFindings, s.Changed7d,
			len(got.ClaimsAtRisk), len(got.Code), len(got.Instructions), len(got.Recent))
	}
	var dec gen.DecisionsListResult
	if err := call(t, env, cat, gen.MethodDecisionsList, map[string]any{"limit": 200}, &dec); err != nil {
		t.Fatal(err)
	}
	for _, d := range dec.Decisions {
		var got gen.DecisionsGetResult
		if err := call(t, env, cat, gen.MethodDecisionsGet, map[string]any{"key": d.Key}, &got); err != nil {
			t.Fatalf("decisions.get %q: %v", d.Key, err)
		}
		if err := got.Validate(); err != nil {
			t.Fatalf("decisions.get %q: %v", d.Key, err)
		}
		if got.Decision.Key != d.Key {
			t.Errorf("decisions.get %q answered %q", d.Key, got.Decision.Key)
		}
	}
	t.Logf("detail ops checked for %d systems and %d decisions", len(sys.Systems), len(dec.Decisions))
	var out map[string]any
	for _, m := range []string{gen.MethodSystemsGet, gen.MethodDecisionsGet} {
		err := call(t, env, cat, m, map[string]any{"key": "no-such-key"}, &out)
		if err == nil || !strings.Contains(err.Error(), "not_found") {
			t.Errorf("%s with an unknown key: %v, want not_found", m, err)
		}
	}
}

// Open findings are never cut at a fixed row count: 6000 are read and counted as 6000, not 5000.
func TestSystemFactsCountPast5000(t *testing.T) {
	got, err := lists.CappedInts(lists.FactsFindings, 6000)
	if err != nil {
		t.Fatal(err)
	}
	if got != 6000 {
		t.Fatalf("read %d findings, want 6000", got)
	}
	if got, _ := lists.CappedInts(5000, 6000); got != 5000 {
		t.Fatalf("a positive cap must still cut: %d", got)
	}
}
