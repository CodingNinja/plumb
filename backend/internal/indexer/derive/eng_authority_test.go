package derive_test

import (
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/authority"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/families"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func TestAuthoritySpecValidates(t *testing.T) {
	spec := namedEngine(t, "authority").Spec()
	if spec.Layer != engine.L2 || !slices.Equal(spec.Writes, []engine.Column{"doc_scores.authority"}) {
		t.Fatalf("spec = %+v", spec)
	}
	specs := []engine.Spec{
		spec, refsEngine(t).Spec(), namedEngine(t, "families").Spec(), namedEngine(t, "subsystems").Spec(),
		writerOf("intent", engine.L1, "snapshot_documents.intent", "snapshot_documents.stance", "snapshot_documents.lifecycle_base"),
		writerOf("validity", engine.L2, "doc_scores.validity"),
		writerOf("freshness_scores", engine.L2, "doc_scores.freshness", "doc_scores.freshness_band"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
}

// authorityFixture seeds one document per term (see wantAuthority) and runs the authority engine over it.
func authorityFixture(t *testing.T) map[string]store.DocScoreRecord {
	t.Helper()
	uid := func(path string) string { // the documents the ledger names are all added by commit 1
		return core.CommittedDocUID(storetest.IdxOID(t, 1).String(), repoPath(t, path)).String()
	}
	at := storetest.Epoch.UnixMilli() // before every commit of the fixture (commit n is Epoch + n seconds)
	rows := &ledgerview.Rows{DocOverrides: []ledgerview.DocOverride{
		{DocID: uid("docs/pin.md"), AuthorityPin: "source_of_truth", ActorKind: ledgerview.Human, ActorID: "me", At: at},
		{DocID: uid("docs/zero.md"), AuthorityPin: "not_authoritative", ActorKind: ledgerview.Human, ActorID: "me", At: at},
		{DocID: uid("docs/sup.md"), SupersededByDocID: uid("docs/arch.md"), ActorKind: ledgerview.Human, ActorID: "me", At: at},
		{DocID: uid("docs/status.md"), AuthorityPin: "source_of_truth", ActorKind: ledgerview.Human, ActorID: "me", At: at},
	}}
	h := derivetest.New(t, derivetest.Options{AsOf: storetest.Epoch.AddDate(0, 1, 0), Ledger: rows})
	agent := storetest.IdxCommit(t, 3, 0) // commit 3 carries an agent trailer (IdxCommit)
	h.SeedCommit(&agent)
	doc := func(path, intent string, commit int) derivetest.DocSpec {
		return derivetest.DocSpec{Path: path, Intent: intent, Stance: "current", LifecycleBase: "active", Commit: commit}
	}
	plan := doc("docs/plan.md", "plan", 1)
	archived := doc("docs/archive/old.md", "architecture", 1)
	seeded := h.Seed(
		doc("README.md", "readme", 1), doc("docs/arch.md", "architecture", 1), plan, archived,
		doc("docs/v1.md", "architecture", 1), doc("docs/v2.md", "architecture", 1),
		doc("docs/pin.md", "plan", 1), doc("docs/zero.md", "architecture", 1), doc("docs/sup.md", "architecture", 1),
		doc("docs/agent.md", "architecture", 3), doc("docs/status.md", "architecture", 1), doc("docs/phone.md", "architecture", 1),
		doc("docs/guide.md", "guide_setup", 1),
	)
	by := map[string]derivetest.SeededDoc{}
	for _, d := range seeded {
		by[d.Path.String()] = d
	}
	amend(t, h, by["docs/status.md"], func(c *store.ContentRecord) { c.Frontmatter = `{"status":"Draft"}` })
	amend(t, h, by["docs/arch.md"], func(c *store.ContentRecord) { c.Frontmatter = `{"status":"accepted"}` })
	id := func(p string) string { return by[p].UID.String() }
	// README links arch, plan, archived, v1, v2, status, zero, sup; guide links arch.
	storeLinks(t, h,
		putLinks(t, by["README.md"], engine.NodeDoc, id("docs/arch.md"), id("docs/plan.md"), id("docs/archive/old.md"),
			id("docs/v1.md"), id("docs/v2.md"), id("docs/status.md"), id("docs/zero.md"), id("docs/sup.md")),
		putLinks(t, by["docs/guide.md"], engine.NodeDoc, id("docs/arch.md"), id("README.md")),
	)
	detail, err := json.Marshal(families.Detail{
		ClusterKind: families.KindVersionFamily, Stem: "v", Dir: "docs", Winner: id("docs/v1.md"), WinnerPath: "docs/v1.md",
		Role: families.RoleSuperseded,
	}, json.Deterministic(true))
	storetest.NoErr(t, err, "detail")
	storetest.NoErr(t, h.Graph.Update(t.Context(), func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(h.Key, families.RuleVersion.String(), engine.L1, slices.Values([]store.EdgeRecord{{
			Rule: families.RuleVersion.String(), Layer: engine.L1, Edge: engine.Edge{
				Src: engine.Node{Kind: engine.NodeDoc, ID: id("docs/v2.md")}, Type: engine.EdgeDuplicates,
				Dst:  engine.Node{Kind: engine.NodeDoc, ID: id("docs/v1.md")},
				Tier: engine.Structural, Confidence: 0.8,
				Evidence: &engine.Evidence{Kind: engine.EvidenceLiteralMatch, Path: "docs/v2.md", ContentOID: by["docs/v2.md"].Content.String(), Excerpt: "same stem", Detail: detail},
			},
		}}))
	}), "family edge")
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(h.Key, h.AsOf, h.Ledger.Hash()); err != nil {
			return err
		}
		fresh := 100
		if err := tx.SetFreshness(h.Key, slices.Values([]store.FreshnessScore{
			{Doc: by["docs/agent.md"].UID, BaselineKind: store.BaselineLastChange, Freshness: &fresh, Band: store.BandFresh, Explanation: `{}`},
		})); err != nil {
			return err
		}
		return tx.SetValidity(h.Key, slices.Values([]store.ValidityScore{
			{Doc: by["docs/agent.md"].UID, Validity: store.ValidityDrifted, Explanation: `{}`},
			{Doc: by["docs/v1.md"].UID, Validity: store.ValidityVerifiedCurrent, Explanation: `{}`},
		}))
	}), "scores")
	runNamed(t, h, "authority")
	recs, _, err := h.Scores.DocScores(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "DocScores")
	out := map[string]store.DocScoreRecord{}
	for i := range recs {
		for p, d := range by {
			if d.UID == recs[i].Doc {
				out[p] = recs[i]
			}
		}
	}
	return out
}

func TestAuthorityScores(t *testing.T) {
	got := authorityFixture(t)
	// Each line: the terms that make the score (every document is changed by a human at commit 1 unless noted).
	want := map[string]int{
		"README.md":           60,  // 50 + inbound 1 (guide) 5 + human 5
		"docs/arch.md":        100, // 50 + status 30 + root 15 + inbound 2 7.92 + human 5 = 107.92, clamped
		"docs/plan.md":        49,  // 50 + root 15 + inbound 5 + human 5 = 75, intent plan gates to 49
		"docs/archive/old.md": 55,  // 50 + root 15 + inbound 5 - archive 20 + human 5
		"docs/v1.md":          85,  // 50 + root 15 + inbound 5 + verified 10 + human 5
		"docs/v2.md":          65,  // 50 + root 15 + inbound 5 - family loser 10 + human 5
		"docs/pin.md":         100, // ledger pin source_of_truth (intent plan, no other term)
		"docs/zero.md":        0,   // ledger pin not_authoritative
		"docs/sup.md":         10,  // ledger supersession cap
		"docs/agent.md":       45,  // 50 - drifted 10 + freshness 100 (+5); an agent's last change earns nothing
		"docs/status.md":      45,  // 50 - draft 30 + root 15 + inbound 5 + human 5; the pin is overridden (P2)
		"docs/phone.md":       55,  // 50 + human 5
		"docs/guide.md":       55,  // 50 + human 5
	}
	for p, a := range want {
		if got[p].Authority != a {
			t.Errorf("%s: authority = %d, want %d (%s)", p, got[p].Authority, a, got[p].Explanation)
		}
	}
}

func TestAuthorityExplanations(t *testing.T) {
	got := authorityFixture(t)
	type expl struct {
		Authority authority.Result `json:"authority"`
	}
	terms := func(p string) map[string]authority.Term {
		var e expl
		storetest.NoErr(t, json.Unmarshal([]byte(got[p].Explanation), &e), "explanation of "+p)
		m := map[string]authority.Term{}
		for _, tm := range e.Authority.Terms {
			m[tm.Name] = tm
		}
		if e.Authority.A != got[p].Authority {
			t.Errorf("%s: explanation score %d, column %d", p, e.Authority.A, got[p].Authority)
		}
		return m
	}
	arch := terms("docs/arch.md")
	for _, n := range []string{authority.TermBase, authority.TermStatus, authority.TermRootLinked, authority.TermInbound, authority.TermHumanChange, authority.TermClamp} {
		if _, ok := arch[n]; !ok {
			t.Errorf("arch is missing term %s: %v", n, arch)
		}
	}
	if _, ok := terms("docs/v2.md")[authority.TermFamilyLoser]; !ok {
		t.Error("v2 is missing the version-family loser term")
	}
	if _, ok := terms("docs/plan.md")[authority.TermGate]; !ok {
		t.Error("plan is missing the gate term")
	}
	if _, ok := terms("docs/sup.md")[authority.TermSupersededCap]; !ok {
		t.Error("sup is missing the ledger supersession cap")
	}
	agent := terms("docs/agent.md")
	if _, ok := agent[authority.TermHumanChange]; ok {
		t.Error("an agent's last change earned the human term")
	}
	if _, ok := agent[authority.TermFreshness]; !ok || agent[authority.TermValidity].Points != -10 {
		t.Errorf("agent terms = %v", agent)
	}
	// P2: the repository declared a status after the human's pin.
	st := terms("docs/status.md")
	if !strings.Contains(st[authority.TermPin].Detail, authority.OverriddenByRepo) {
		t.Errorf("status pin = %+v", st[authority.TermPin])
	}
}

func TestAuthorityNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	h.Seed(derivetest.DocSpec{Path: "README.md"})
	if err := namedEngine(t, "authority").Run(t.Context(), h.Env(engine.L1)); err == nil {
		t.Fatal("authority ran without the L2 context")
	}
}
