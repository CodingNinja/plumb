package integration

import (
	"bytes"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/gate"
	"plumb.app/backend/internal/engines/prior"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
	"plumb.app/backend/internal/testsupport/m4env"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

// m5Small indexes small/telltale cold with every registered engine and both M5 ledger seeds: claimValues (the
// verification behind claim_lost_evidence) and premiseRefusal (the refutation behind refuted_restated). One index
// per test function (pass the test function's t).
func m5Small(t *testing.T) *m4env.Env {
	t.Helper()
	return m4env.Open(t, "small", "telltale", m4env.Options{LedgerSeed: "claimValues", Seed: func(t *testing.T, m *m3env.Env) {
		t.Helper()
		_, err := ledgerseed.Load(t.Context(), m.Files.Ledger(), expect.SeedPath(t, "premiseRefusal"),
			ledgerseed.Target{RepoID: m.ID, Org: m.Registered.OrgID})
		storetest.NoErr(t, err, "ledgerseed.Load premiseRefusal")
	}})
}

// m5Service is the on-demand query service of an m4env repository at the fixture as_of.
func m5Service(t *testing.T, env *m4env.Env) *query.Service {
	t.Helper()
	s, err := query.New(query.Deps{RepoID: env.ID, Default: env.Default(t), Files: env.Files, Source: env.Source, Clock: clock.Fixed(env.AsOf())})
	storetest.NoErr(t, err, "query.New")
	return s
}

func m5DB(t *testing.T, env *m4env.Env) *files.IndexFile {
	t.Helper()
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	return x
}

// m5Pages reads every page of a paged store list.
func m5Pages[T any](t *testing.T, what string, read func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var out []T
	var p store.Page
	for {
		recs, next, err := read(p)
		storetest.NoErr(t, err, what)
		out = append(out, recs...)
		if next == "" {
			return out
		}
		p.Cursor = next
	}
}

// m5Decisions are the expected_decisions rows (spec 15.4), typed here: M3b's expect package does not type them.
type m5Decision struct {
	Scenario string `json:"scenario"`
	Repo     string `json:"repo"`
	Key      string `json:"key"`
	Status   string `json:"status"`
	Options  []struct {
		Title   string `json:"title"`
		Outcome string `json:"outcome"`
	} `json:"options"`
	Details struct {
		Path         string `json:"path"`
		SupersededBy string `json:"superseded_by"`
		Supersedes   string `json:"supersedes"`
		Reason       string `json:"reason"`
		Basis        string `json:"basis"`
	} `json:"details"`
}

type m5Idea struct {
	Key     string `json:"key"`
	Path    string `json:"path"`
	Details struct {
		Status           string `json:"status"`
		Title            string `json:"title"`
		RevisitCondition string `json:"revisit_condition"`
		Basis            string `json:"basis"`
		Line             int    `json:"line"`
	} `json:"details"`
}

type m5Refusal struct {
	Scenario string         `json:"scenario"`
	File     string         `json:"file"`
	Basis    string         `json:"basis"`
	Details  jsontext.Value `json:"details"`
}

type m5Expect struct {
	Decisions []m5Decision `json:"expected_decisions"`
	Ideas     []m5Idea     `json:"expected_ideas"`
	Refusals  []m5Refusal  `json:"expected_refusals"`
	Docs      []struct {
		Scenario string         `json:"scenario"`
		Key      string         `json:"key"`
		Path     string         `json:"path"`
		Details  jsontext.Value `json:"details"`
	} `json:"expected_docs"`
	Findings []struct {
		Path    string         `json:"path"`
		Details jsontext.Value `json:"details"`
	} `json:"expected_findings"`
}

func m5Load(t *testing.T, profile string) *m5Expect {
	t.Helper()
	raw, err := os.ReadFile(testsupport.Fixture(t, profile, "expectations.json"))
	storetest.NoErr(t, err, "read expectations.json")
	var e m5Expect
	storetest.NoErr(t, json.Unmarshal(raw, &e), "parse expectations.json")
	return &e
}

// words is the lower-case word set of a title without articles, so "SQLite counter table" matches the ADR's
// "A counter table in SQLite".
func words(s string) []string {
	var out []string
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return r == ' ' || r == ',' || r == '.' }) {
		if w != "a" && w != "an" && w != "the" && w != "in" && w != "of" {
			out = append(out, w)
		}
	}
	return out
}

func titleCovers(got, want string) bool {
	g := words(got)
	for _, w := range words(want) {
		if !slices.Contains(g, w) {
			return false
		}
	}
	return true
}

// outcome maps the expectations' option outcome to the store's ("accepted" is "chosen").
func outcome(s string) store.OptionOutcome {
	if s == "accepted" {
		return store.OptionChosen
	}
	return store.OptionOutcome(s)
}

// TestM5Decisions: adr:0001 superseded by adr:0004, adr:0007 rejected with reason and options, adr:0012 accepted,
// investigation:live-updates inferred (spec 15.4 adrChain, investigationWithIdeas).
func TestM5Decisions(t *testing.T) {
	env := m5Small(t)
	x := m5DB(t, env)
	key := env.Default(t)
	ds, err := recindex.NewDecisions(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewDecisions")
	exp := m5Load(t, "small")
	if len(exp.Decisions) == 0 {
		t.Fatal("no expected_decisions in the small profile")
	}
	for _, want := range exp.Decisions {
		t.Run(want.Key, func(t *testing.T) {
			got, err := ds.Decision(t.Context(), key, want.Key)

			if err != nil {
				t.Fatalf("decision %s: %v", want.Key, err)
			}
			if string(got.Status) != want.Status {
				t.Errorf("status %s, want %s", got.Status, want.Status)
			}
			if want.Details.Path != "" && got.SourcePath != want.Details.Path {
				t.Errorf("source %s, want %s", got.SourcePath, want.Details.Path)
			}
			if want.Details.SupersededBy != "" && got.SupersededBy != want.Details.SupersededBy {
				t.Errorf("superseded_by %q, want %q", got.SupersededBy, want.Details.SupersededBy)
			}
			if want.Details.Basis != "" && string(got.Basis) != want.Details.Basis {
				t.Errorf("basis %s, want %s", got.Basis, want.Details.Basis)
			}
			opts, err := ds.Options(t.Context(), key, want.Key)
			storetest.NoErr(t, err, "Options")
			for _, wo := range want.Options {
				i := slices.IndexFunc(opts, func(o store.DecisionOption) bool { return titleCovers(o.Title, wo.Title) })
				if i < 0 {
					t.Errorf("option %q missing from %+v", wo.Title, opts)
					continue
				}
				if opts[i].Outcome != outcome(wo.Outcome) {
					t.Errorf("option %q outcome %s, want %s", wo.Title, opts[i].Outcome, wo.Outcome)
				}
			}
			if want.Details.Reason != "" && !slices.ContainsFunc(opts, func(o store.DecisionOption) bool {
				return strings.Contains(o.Reason, want.Details.Reason)
			}) && !strings.Contains(got.Rationale+got.Decision, want.Details.Reason) {
				t.Errorf("reason %q is in neither the rationale nor an option: %+v", want.Details.Reason, opts)
			}
		})
		if want.Details.Supersedes != "" {
			old, err := ds.Decision(t.Context(), key, want.Details.Supersedes)
			if err != nil || old.SupersededBy != want.Key {
				t.Errorf("%s supersedes %s: superseded_by %q (%v)", want.Key, want.Details.Supersedes, old.SupersededBy, err)
			}
		}
	}
}

// TestM5Ideas: idea:subscriptions deferred with its revisit condition, idea:hybrid rejected.
func TestM5Ideas(t *testing.T) {
	env := m5Small(t)
	x := m5DB(t, env)
	key := env.Default(t)
	ds, err := recindex.NewDecisions(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewDecisions")
	ideas := m5Pages(t, "Ideas", func(p store.Page) ([]store.IdeaRecord, store.Cursor, error) {
		return ds.Ideas(t.Context(), key, store.IdeaFilter{}, p)
	})
	exp := m5Load(t, "small")
	if len(exp.Ideas) == 0 {
		t.Fatal("no expected_ideas in the small profile")
	}
	for _, want := range exp.Ideas {
		i := slices.IndexFunc(ideas, func(r store.IdeaRecord) bool { return r.Key == want.Key })
		if i < 0 {
			i = slices.IndexFunc(ideas, func(r store.IdeaRecord) bool { return titleCovers(r.Title, want.Details.Title) })
		}
		if i < 0 {
			var have []string
			for _, r := range ideas {
				have = append(have, r.Key+" "+r.Title)
			}
			t.Errorf("%s (%q) not found among %v", want.Key, want.Details.Title, have)
			continue
		}
		got := ideas[i]
		if string(got.Status) != want.Details.Status {
			t.Errorf("%s status %s, want %s", want.Key, got.Status, want.Details.Status)
		}
		if want.Details.RevisitCondition != "" && !strings.Contains(got.RevisitWhen, want.Details.RevisitCondition) {
			t.Errorf("%s revisit %q, want %q", want.Key, got.RevisitWhen, want.Details.RevisitCondition)
		}
		if want.Details.Basis != "" && string(got.Basis) != want.Details.Basis {
			t.Errorf("%s basis %s, want %s", want.Key, got.Basis, want.Details.Basis)
		}
	}
}

// TestM5EpistemicVocabulary: READ, INFERRED and OWNER-STATED adopted with the expected counts; the stray READ is
// ignored; the unadopted UNKNOWN is not adopted.
func TestM5EpistemicVocabulary(t *testing.T) {
	env := m5Small(t)
	x := m5DB(t, env)
	cs, err := recindex.NewClaims(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewClaims")
	vocab := m5Pages(t, "Vocab", func(p store.Page) ([]store.VocabRecord, store.Cursor, error) {
		return cs.Vocab(t.Context(), env.ID, p)
	})
	var want struct {
		Adopted   []string       `json:"adopted"`
		Counts    map[string]int `json:"counts"`
		DocsWith  map[string]int `json:"docs_with_label"`
		Unadopted map[string]int `json:"unadopted"`
	}
	exp := m5Load(t, "small")
	found := false
	for _, d := range exp.Docs {
		if d.Scenario == "epistemicVocabulary" && d.Key == "epistemic_vocab" {
			storetest.NoErr(t, json.Unmarshal(d.Details, &want), "epistemic_vocab details")
			found = true
		}
	}
	if !found {
		t.Fatal("no epistemic_vocab row in expected_docs")
	}
	var adopted []string
	by := map[string]store.VocabRecord{}
	for _, v := range vocab {
		by[v.Label] = v
		if v.Adopted {
			adopted = append(adopted, v.Label)
		}
	}
	slices.Sort(adopted)
	if !slices.Equal(adopted, want.Adopted) {
		t.Errorf("adopted %v, want %v", adopted, want.Adopted)
	}
	for l, n := range want.Counts {
		if by[l].Occurrences != n {
			t.Errorf("%s occurrences %d, want %d (the stray READ must not count)", l, by[l].Occurrences, n)
		}
	}
	for l, n := range want.DocsWith {
		if by[l].DocCount != n {
			t.Errorf("%s doc count %d, want %d", l, by[l].DocCount, n)
		}
	}
	for l := range want.Unadopted {
		if by[l].Adopted {
			t.Errorf("%s is adopted, want unadopted", l)
		}
	}
}

// TestM5RefusalBasis: every refusals-profile text gets the basis label its expected_refusals row names.
func TestM5RefusalBasis(t *testing.T) {
	env := m4env.Open(t, "refusals", "refusals-project", m4env.Options{})
	svc := m5Service(t, env)
	exp := m5Load(t, "refusals")
	if len(exp.Refusals) != 16 {
		t.Fatalf("expected_refusals = %d, want 16", len(exp.Refusals))
	}
	for _, want := range exp.Refusals {
		t.Run(filepath.Base(want.File), func(t *testing.T) {
			raw, err := os.ReadFile(testsupport.Fixture(t, "refusals", want.File))
			storetest.NoErr(t, err, "read "+want.File)
			got, err := svc.Analyse(t.Context(), string(raw))
			storetest.NoErr(t, err, "Analyse")
			if got.Basis != want.Basis {
				t.Errorf("basis %s, want %s (secondary %v)", got.Basis, want.Basis, got.Secondary)
			}
			again, err := svc.Analyse(t.Context(), string(raw))
			storetest.NoErr(t, err, "Analyse again")
			if again.Basis != got.Basis || !slices.Equal(again.Secondary, got.Secondary) {
				t.Errorf("not deterministic: %s %v then %s %v", got.Basis, got.Secondary, again.Basis, again.Secondary)
			}
		})
	}
}

// TestM5PremiseRefusal is spec 10.19's premiseRefusal chain over the small fixture: basis premise; premise
// our binnacle / is / S12X; where stated (hedged in FIRMWARE_INVENTORY.md and FOCUS.md, asserted in
// CAPTURE_SUMMARY.md); the OWNER-STATED contradiction; weakest link reports/CAPTURE_SUMMARY.md:8; the refutation the
// premiseRefusal seed records is found.
func TestM5PremiseRefusal(t *testing.T) {
	env := m5Small(t)
	svc := m5Service(t, env)
	exp := m5Load(t, "small")
	i := slices.IndexFunc(exp.Refusals, func(r m5Refusal) bool { return r.Scenario == "premiseRefusal" })
	if i < 0 {
		t.Fatal("no premiseRefusal row in expected_refusals")
	}
	want := exp.Refusals[i]
	var d struct {
		Premise struct {
			Subject    string `json:"subject"`
			Predicate  string `json:"predicate"`
			Object     string `json:"object"`
			PatternKey string `json:"pattern_key"`
			SubjectKey string `json:"subject_key"`
		} `json:"premise"`
		StatedIn []struct {
			Path      string `json:"path"`
			Assertion string `json:"assertion"`
			Line      int    `json:"line"`
		} `json:"stated_in"`
		Stronger []struct {
			Path  string `json:"path"`
			Line  int    `json:"line"`
			Label string `json:"label"`
		} `json:"stronger_contradicting_evidence"`
		Weakest struct {
			Path string `json:"path"`
			Line int    `json:"line"`
		} `json:"weakest_link"`
	}
	storetest.NoErr(t, json.Unmarshal(want.Details, &d), "premiseRefusal details")
	raw, err := os.ReadFile(testsupport.Fixture(t, "small", want.File))
	storetest.NoErr(t, err, "read "+want.File)
	got, err := svc.Analyse(t.Context(), string(raw))
	storetest.NoErr(t, err, "Analyse")
	if got.Basis != want.Basis {
		t.Fatalf("basis %s, want %s", got.Basis, want.Basis)
	}
	if got.Premise == nil {
		t.Fatal("no premise extracted")
	}
	p := got.Premise
	if p.Subject != d.Premise.Subject || p.Predicate != d.Premise.Predicate || p.Object != d.Premise.Object {
		t.Errorf("premise %q / %q / %q, want %q / %q / %q", p.Subject, p.Predicate, p.Object, d.Premise.Subject, d.Premise.Predicate, d.Premise.Object)
	}
	if p.SubjectKey != d.Premise.SubjectKey {
		t.Errorf("subject key %s, want %s", p.SubjectKey, d.Premise.SubjectKey)
	}
	if len(got.Refutations) == 0 {
		t.Error("the premiseRefusal seed's refutation is not found")
	}
	// fp-27c: the premise sentences are claims (S12X is a part-code identifier), the fixture keeps S12X verbatim in
	// the pattern_key (§10.19), the owner-stated note shares the subject word "binnacle", and the summary is the
	// weakest link.
	if p.PatternKey != d.Premise.PatternKey {
		t.Errorf("pattern_key %s, want the fixture's %s", p.PatternKey, d.Premise.PatternKey)
	}
	for _, w := range d.StatedIn {
		if !slices.ContainsFunc(got.WhereStated, func(s query.StatedClaim) bool {
			return s.Path == w.Path && s.Line == w.Line && s.Assertion == w.Assertion
		}) {
			t.Errorf("not listed as stated: %s:%d %s (stated: %+v)", w.Path, w.Line, w.Assertion, got.WhereStated)
		}
	}
	for _, w := range d.Stronger {
		if !slices.ContainsFunc(got.Contradicting, func(s query.StatedClaim) bool { return s.Path == w.Path && s.Line == w.Line }) {
			t.Errorf("owner-stated contradiction %s:%d missing (contradicting: %+v)", w.Path, w.Line, got.Contradicting)
		}
	}
	if got.WeakestLink == nil || got.WeakestLink.Path != d.Weakest.Path || got.WeakestLink.Line != d.Weakest.Line {
		t.Errorf("weakest link %+v, want %s:%d", got.WeakestLink, d.Weakest.Path, d.Weakest.Line)
	}
}

// TestM5PriorRejection: 'use Redis for rate limiting' returns adr:0007 top-1 with its reasoning and sources; a
// novel proposal returns nothing at or above the threshold.
func TestM5PriorRejection(t *testing.T) {
	env := m5Small(t)
	svc := m5Service(t, env)
	got, err := svc.CheckPriorDecisions(t.Context(), "use Redis for rate limiting", nil)
	storetest.NoErr(t, err, "CheckPriorDecisions")
	if len(got) == 0 || got[0].Key != "adr:0007" {
		t.Fatalf("top match %+v, want adr:0007", got)
	}
	top := got[0]
	if top.Score < prior.Threshold {
		t.Errorf("score %.2f below %.2f", top.Score, prior.Threshold)
	}
	if !strings.Contains(top.Reasoning+optionReasons(top.Alternatives), "single-box deploy") {
		t.Errorf("reasoning %q / alternatives %+v lack the original reason", top.Reasoning, top.Alternatives)
	}
	if len(top.Sources) == 0 || top.Sources[0].Path != "docs/decisions/0007-use-redis-for-rate-limiting.md" || top.Sources[0].Line < 1 {
		t.Errorf("sources %+v", top.Sources)
	}
	if top.MatchBasis != prior.MatchBasis {
		t.Errorf("match basis %q", top.MatchBasis)
	}
	again, err := svc.CheckPriorDecisions(t.Context(), "use Redis for rate limiting", nil)
	storetest.NoErr(t, err, "CheckPriorDecisions again")
	if len(again) != len(got) || again[0].Key != top.Key || again[0].Score != top.Score {
		t.Errorf("not deterministic: %+v then %+v", got, again)
	}
	novel, err := svc.CheckPriorDecisions(t.Context(), "add a dark mode toggle to the helm display settings screen", nil)
	storetest.NoErr(t, err, "CheckPriorDecisions novel")
	for _, m := range novel {
		if m.Score >= prior.Threshold && m.Tripwire == "" {
			t.Errorf("novel proposal matched %s at %.2f", m.Key, m.Score)
		}
	}
}

func optionReasons(as []query.PriorAlternative) string {
	var b strings.Builder
	for _, a := range as {
		b.WriteString(a.Reason + " ")
	}
	return b.String()
}

// TestM5PerfPriorCheck measures check_prior_decisions('use Redis for rate limiting') over 50 runs after a warm-up and
// reports the p95 through perfwarn (300 ms budget): a PERF-WARN, never a failure.
func TestM5PerfPriorCheck(t *testing.T) {
	env := m5Small(t)
	svc := m5Service(t, env)
	if _, err := svc.CheckPriorDecisions(t.Context(), "use Redis for rate limiting", nil); err != nil {
		t.Fatal(err)
	}
	ds := make([]time.Duration, 0, 50)
	for range 50 {
		start := time.Now()
		if _, err := svc.CheckPriorDecisions(t.Context(), "use Redis for rate limiting", nil); err != nil {
			t.Fatal(err)
		}
		ds = append(ds, time.Since(start))
	}
	slices.Sort(ds)
	perfwarn.Check(t, "check_prior_decisions p95", ds[len(ds)*95/100-1], 300*time.Millisecond)
}

// gateRange is the from/to of a qualityGate row (finding details or negative note).
func gateRange(t *testing.T, s string) (from, to string) {
	t.Helper()
	i := strings.Index(s, "..")
	if i < 40 || len(s) < i+42 {
		t.Fatalf("no range in %q", s)
	}
	return s[i-40 : i], s[i+2 : i+42]
}

func runGate(t *testing.T, svc *query.Service, from, to string) query.GateResult {
	t.Helper()
	base, err := core.ParseObjectID(from)
	storetest.NoErr(t, err, "ParseObjectID "+from)
	tip, err := core.ParseObjectID(to)
	storetest.NoErr(t, err, "ParseObjectID "+to)
	res, err := svc.Gate(t.Context(), &query.GateRequest{RangeBase: base, RangeTip: tip, UseRange: true})
	storetest.NoErr(t, err, "Gate")
	return res
}

// TestM5QualityGate: the qualityGate range warns naming TRIM_CONTROL.md; the Docs-Not-Needed range passes as
// acknowledged; the counts match expected_counts.
func TestM5QualityGate(t *testing.T) {
	env := m5Small(t)
	svc := m5Service(t, env)
	exp := expect.Load(t, "small")
	counts := map[string]int{}
	for _, c := range exp.ExpectedCounts {
		if c.Scenario == "qualityGate" {
			counts[c.Metric] = c.Value
		}
	}
	var warnFrom, warnTo, passFrom, passTo string
	for i := range exp.ExpectedFindings {
		if f := &exp.ExpectedFindings[i]; f.Scenario == "qualityGate" {
			warnFrom, warnTo = gateRange(t, string(f.Details))
		}
	}
	for _, n := range exp.Negative {
		if n.Scenario == "qualityGate" {
			passFrom, passTo = gateRange(t, n.Note)
		}
	}
	t.Run("warn", func(t *testing.T) {
		res := runGate(t, svc, warnFrom, warnTo)
		if res.Outcome != gate.Warn {
			t.Fatalf("outcome %s, want warn (%+v)", res.Outcome, res.Result)
		}
		if !slices.ContainsFunc(res.Missing, func(d gate.ImpactedDoc) bool { return d.Path == "TRIM_CONTROL.md" }) {
			t.Fatalf("the warn should name TRIM_CONTROL.md among Missing, got %+v", res.Missing)
		}
		if n, ok := counts["gate_warn_source_files"]; ok && res.SourceCount != n {
			t.Errorf("source files %d, want %d", res.SourceCount, n)
		}
		if res.Candidate == nil || res.Candidate.Rule.String() != "agent.source_without_docs@1" || res.Candidate.Subject.Path != "TRIM_CONTROL.md" {
			t.Errorf("candidate %+v", res.Candidate)
		}
	})
	t.Run("acknowledged", func(t *testing.T) {
		res := runGate(t, svc, passFrom, passTo)
		if res.Outcome != gate.Pass || !res.Acknowledged {
			t.Fatalf("outcome %s acknowledged %v, want an acknowledged pass", res.Outcome, res.Acknowledged)
		}
		if n, ok := counts["gate_pass_source_files"]; ok && res.SourceCount != n {
			t.Errorf("source files %d, want %d", res.SourceCount, n)
		}
		if res.Candidate != nil {
			t.Errorf("a pass has no candidate: %+v", res.Candidate)
		}
	})
}

// TestM5CapsuleEngineTrim: the EngineTrim capsule at 1,500 tokens stays within budget (zero overflow), keeps every
// must-include fact (recall >= 0.90) and carries the Known non-facts section when a refutation is in scope. The
// must-include facts come from the fixture: the expectation rows whose details name the subsystem's root path.
func TestM5CapsuleEngineTrim(t *testing.T) {
	env := m5Small(t)
	svc := m5Service(t, env)
	res, err := svc.Capsule(t.Context(), &query.CapsuleRequest{Paths: []string{"Sources/EngineTrim/TrimGovernor.swift"}, BudgetTokens: 1500})
	storetest.NoErr(t, err, "Capsule")
	c := res.Capsule
	if c.TokenEstimate > 1500 || capsule.Tokens(len(c.Markdown)) > 1500 {
		t.Errorf("capsule over budget: estimate %d, markdown %d tokens", c.TokenEstimate, capsule.Tokens(len(c.Markdown)))
	}
	exp := m5Load(t, "small")
	var must []string
	add := func(path string, details jsontext.Value) {
		if strings.HasSuffix(path, ".md") && bytes.Contains(details, []byte("Sources/EngineTrim")) && !slices.Contains(must, path) {
			must = append(must, path)
		}
	}
	for _, d := range exp.Docs {
		add(d.Path, d.Details)
	}
	for _, f := range exp.Findings {
		add(f.Path, f.Details)
	}
	if len(must) == 0 {
		t.Fatal("no expectation row names Sources/EngineTrim: no must-include list")
	}
	hit := 0
	for _, m := range must {
		if strings.Contains(c.Markdown, m) {
			hit++
		} else {
			t.Logf("must-include fact missing: %s", m)
		}
	}
	if r := float64(hit) / float64(len(must)); r < 0.90 {
		t.Errorf("must-include recall %.2f (%d of %d %v), want >= 0.90\n%s", r, hit, len(must), must, c.Markdown)
	}
	again, err := svc.Capsule(t.Context(), &query.CapsuleRequest{Paths: []string{"Sources/EngineTrim/TrimGovernor.swift"}, BudgetTokens: 1500})
	storetest.NoErr(t, err, "Capsule again")
	if again.Capsule.Hash != c.Hash || again.Capsule.Markdown != c.Markdown {
		t.Error("capsule not deterministic")
	}
}

// TestM5CoChange: TRIM.md's freshness explanation carries the monitoring sentence "8 of 10 ... 3 changes since".
func TestM5CoChange(t *testing.T) {
	env := m5Small(t)
	exp := m5Load(t, "small")
	var want struct {
		Followed int    `json:"followed"`
		Total    int    `json:"changes_to_last_update"`
		Since    int    `json:"since"`
		Planted  string `json:"planted"`
		Scope    string `json:"scope"`
	}
	path := ""
	for _, d := range exp.Docs {
		if d.Scenario == "coChange" {
			storetest.NoErr(t, json.Unmarshal(d.Details, &want), "coChange details")
			path = d.Path
		}
	}
	if path == "" {
		t.Fatal("no coChange row in expected_docs")
	}
	doc := env.Doc(t, path)
	expl := doc.Scores.Explanation
	for _, s := range []string{
		"Updated after " + itoa(want.Followed) + " of " + itoa(want.Total) + " past changes",
		itoa(want.Since) + " changes since",
	} {
		if !strings.Contains(expl, s) {
			t.Errorf("%s freshness explanation lacks %q: %s", path, s, expl)
		}
	}
}

func itoa(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}

// TestM5AttentionBudget is a 7-day simulation on the small fixture: the repository is added at the fixture as_of,
// so days 1-7 are the quiet start (only observed high/critical findings shown, everything else held and counted),
// and the 7 days after it run the normal budget (every critical/high shown, at most 5 other items a day).
func TestM5AttentionBudget(t *testing.T) {
	env := m5Small(t)
	x := m5DB(t, env)
	fs, err := recindex.NewFindings(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewFindings")
	start := env.AsOf()
	for day := range 14 {
		env.SetAsOf(start.Add(time.Duration(day) * 24 * time.Hour))
		if day > 0 {
			storetest.NoErr(t, env.Pipeline.DeriveL2(t.Context()), "DeriveL2")
		}
		items := m5Pages(t, "AttentionItems", func(p store.Page) ([]store.AttentionItem, store.Cursor, error) {
			return fs.AttentionItems(t.Context(), env.Default(t), p)
		})
		if len(items) == 0 {
			t.Fatalf("day %d: no attention items", day+1)
		}
		quiet := day < 7
		held, shownOther := 0, map[string]int{}
		for _, it := range items {
			var p struct {
				List string `json:"list"`
				Day  string `json:"day"`
				Held bool   `json:"held_by_quiet_start"`
			}
			storetest.NoErr(t, json.Unmarshal([]byte(it.Payload), &p), "payload of "+it.ItemKey)
			hi := it.IsCritical || it.Severity == "critical" || it.Severity == "high"
			if p.Held {
				held++
			}
			switch {
			case quiet && p.List == "needs_you" && !hi && it.Kind != "session":
				t.Errorf("day %d (quiet start): %s %s shown", day+1, it.ItemKey, it.Severity)
			case !quiet && hi && p.List != "needs_you":
				t.Errorf("day %d: %s %s is not shown", day+1, it.ItemKey, it.Severity)
			case !quiet && p.Held:
				t.Errorf("day %d: %s held after the quiet start", day+1, it.ItemKey)
			case !quiet && !hi && p.List == "needs_you":
				shownOther[p.Day]++
			}
		}
		if quiet && held == 0 {
			t.Errorf("day %d: the quiet start holds nothing (no held count to report)", day+1)
		}
		for d, n := range shownOther {
			if n > 5 {
				t.Errorf("day %d: %d other items shown for %s, want <= 5", day+1, n, d)
			}
		}
	}
}

// TestM5Briefing: the deterministic briefing is written under the data dir (never the repository), within 300
// tokens, and names paths only.
func TestM5Briefing(t *testing.T) {
	env := m5Small(t)
	dir := filepath.Join(env.Files.Layout().Base, "run", "briefing")
	names, err := filepath.Glob(filepath.Join(dir, "*.txt"))
	storetest.NoErr(t, err, "glob briefing")
	if len(names) == 0 {
		t.Fatalf("no briefing file under %s", dir)
	}
	for _, n := range names {
		raw, err := os.ReadFile(n)
		storetest.NoErr(t, err, "read "+n)
		if tk := briefing.Tokens(string(raw)); tk > 300 {
			t.Errorf("%s: %d tokens, want <= 300", filepath.Base(n), tk)
		}
		if strings.ContainsAny(string(raw), "‮⁦\U000E0041") {
			t.Errorf("%s carries invisible or bidi characters", filepath.Base(n))
		}
	}
	if _, err := os.Stat(filepath.Join(env.Root, "run")); err == nil {
		t.Error("the briefing wrote into the repository")
	}
}
