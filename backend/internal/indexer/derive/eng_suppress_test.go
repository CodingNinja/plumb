package derive_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func suppressEngineOf(t *testing.T) derive.Engine {
	t.Helper()
	for _, e := range derive.Catalogue() {
		if e.Spec().Name == "suppress" {
			return e
		}
	}
	t.Fatal("the suppress engine is not registered")
	return nil
}

func TestSuppressSpecValidates(t *testing.T) {
	spec := suppressEngineOf(t).Spec()
	specs := []engine.Spec{
		spec, writerOf("intent", engine.L1, "snapshot_documents.intent"),
		writerOf("findings", engine.L2, "findings.fingerprint", "findings.rule_id", "findings.rule_version",
			"findings.category", "findings.subject_kind", "findings.subject_id", "findings.subject_path"),
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if spec.Layer != engine.L2 || len(spec.Rules) != 0 {
		t.Errorf("spec = %+v", spec)
	}
}

func TestSuppressMatches(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/notes/a.md", Intent: "session_notes"},
		derivetest.DocSpec{Path: "docs/arch/x.md", Intent: "specification"},
		derivetest.DocSpec{Path: "docs/arch/y.md", Intent: "specification"},
	)
	uid := map[string]string{}
	for _, d := range docs {
		uid[d.Path.String()] = d.UID.String()
	}
	rule := engine.MustRuleID("orphan.no_inbound@1")
	var recs []store.FindingRecord
	fp := map[string]string{}
	for _, p := range []string{"docs/notes/a.md", "docs/arch/x.md", "docs/arch/y.md"} {
		fp[p] = "fp:" + p
		recs = append(recs, store.FindingRecord{
			Fingerprint: fp[p], Rule: rule, DefaultState: "confirmed", Category: engine.CategoryOrphan, Severity: engine.Low,
			Subject: engine.Subject{Kind: engine.NodeDoc, ID: uid[p], Path: p, Line: 1}, Title: "orphan " + p,
			Basis: engine.Observed, DetectedAt: h.AsOf,
			Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: p, StartLine: 1, EndLine: 1}},
		})
	}
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceFindings(h.Key, slices.Values(recs))
	}), "findings")

	ms := h.AsOf.UnixMilli()
	rows := &ledgerview.Rows{
		DocAliases: []ledgerview.DocAlias{{AliasDocID: "old_y", CanonicalDocID: uid["docs/arch/y.md"], Reason: "rebase", Method: "exact", At: 1}},
		Suppressions: []ledgerview.Suppression{
			{ID: "s_glob", RuleID: "orphan.no_inbound@1", PathGlob: "docs/notes/**", Reason: "scratch", ActorKind: ledgerview.Human, ActorID: "p", At: 1},
			{ID: "s_expired", Category: "orphan", PathGlob: "docs/arch/**", Reason: "r", ActorKind: ledgerview.Human, ActorID: "p", At: 1, ExpiresAt: ms - 1},
			{ID: "s_alias", Category: "orphan", DocID: "old_y", Reason: "r", ActorKind: ledgerview.Human, ActorID: "p", At: 1},
			{ID: "s_intent", RuleID: "orphan.no_inbound@1", Intent: "specification", PathGlob: "docs/arch/x.*", Reason: "r", ActorKind: ledgerview.Human, ActorID: "p", At: 1},
			{ID: "s_nothing", PathGlob: "**", Reason: "r", ActorKind: ledgerview.Human, ActorID: "p", At: 1},
		},
	}
	spec := suppressEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2.Ledger = derivetest.NewLedger(t, h.RepoID, rows)
	storetest.NoErr(t, suppressEngineOf(t).Run(t.Context(), env), "Run")

	got, _, err := h.Findings.SuppressionMatches(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "SuppressionMatches")
	want := []store.SuppressionMatch{
		{Fingerprint: fp["docs/arch/x.md"], SuppressionID: "s_intent"},
		{Fingerprint: fp["docs/arch/y.md"], SuppressionID: "s_alias"},
		{Fingerprint: fp["docs/notes/a.md"], SuppressionID: "s_glob"},
	}
	if !slices.Equal(got, want) {
		t.Errorf("matches\n got  %v\n want %v", got, want)
	}

	// Past the expiry nothing changes except that the expired one stays out; before it, it applies.
	rows.Suppressions[1].ExpiresAt = ms + 1
	env.L2.Ledger = derivetest.NewLedger(t, h.RepoID, rows)
	storetest.NoErr(t, suppressEngineOf(t).Run(t.Context(), env), "Run 2")
	got, _, err = h.Findings.SuppressionMatches(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "SuppressionMatches 2")
	if len(got) != 5 {
		t.Errorf("with the suppression live: %v (want 5 rows)", got)
	}
}

func TestSuppressNeedsL2(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	spec := suppressEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2 = nil
	if err := suppressEngineOf(t).Run(t.Context(), env); err == nil {
		t.Error("an L1 env must be refused")
	}
}
