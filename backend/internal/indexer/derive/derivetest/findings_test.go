package derivetest_test

import (
	"errors"
	"slices"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func finding(fp string, sev engine.Severity, rule string) store.FindingRecord {
	return store.FindingRecord{
		Fingerprint: fp, Rule: engine.MustRuleID(rule), DefaultState: "confirmed", Category: engine.CategoryIntegrity, Severity: sev,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: "a", Path: "docs/a.md"}, Title: fp, Explanation: "{}", EvidenceHash: "h-" + fp,
		Basis: engine.Observed, DetectedAt: storetest.Epoch,
		Evidence: []engine.Evidence{{Kind: engine.EvidenceLink, Path: "docs/a.md"}},
	}
}

func putFindings(t *testing.T, h *derivetest.Harness, fs ...store.FindingRecord) error {
	t.Helper()
	return h.Findings.Update(t.Context(), func(tx store.FindingTx) error { return tx.ReplaceFindings(h.Key, slices.Values(fs)) })
}

func TestFindingsReplaceMakesTheSetExact(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	storetest.NoErr(t, putFindings(t, h, finding("a", engine.Low, "links@1"), finding("b", engine.Low, "links@1")), "put")
	storetest.NoErr(t, putFindings(t, h, finding("b", engine.Low, "links@1"), finding("c", engine.Low, "links@1")), "replace")
	got, _, err := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{})
	storetest.NoErr(t, err, "Findings")
	if len(got) != 2 || got[0].Fingerprint != "b" || got[1].Fingerprint != "c" {
		t.Errorf("findings = %+v, want b and c", got)
	}
	if _, err := h.Findings.Finding(t.Context(), h.Key, "a"); !isNotFound(err) {
		t.Errorf("Finding of a replaced fingerprint = %v, want ErrNotFound", err)
	}
	f, err := h.Findings.Finding(t.Context(), h.Key, "c")
	storetest.NoErr(t, err, "Finding")
	if len(f.Evidence) != 1 || f.Evidence[0].Kind != engine.EvidenceLink {
		t.Errorf("Finding evidence = %+v", f.Evidence)
	}
}

func TestFindingsWithoutEvidenceFailAndWriteNothing(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	storetest.NoErr(t, putFindings(t, h, finding("keep", engine.Low, "links@1")), "put")
	bare := finding("bare", engine.High, "links@1")
	bare.Evidence = nil
	err := putFindings(t, h, finding("new", engine.Low, "links@1"), bare)
	if !errors.Is(err, store.ErrNoEvidence) {
		t.Fatalf("finding without evidence = %v, want ErrNoEvidence", err)
	}
	got, _, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{})
	if len(got) != 1 || got[0].Fingerprint != "keep" {
		t.Errorf("findings after the failed call = %+v, want only keep", got)
	}
	if n, err := h.Findings.WithoutEvidence(t.Context(), h.Key); err != nil || n != 0 {
		t.Errorf("WithoutEvidence = %d, %v; want 0", n, err)
	}
}

func TestFindingsRejectInvalidInput(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	many := finding("many", engine.Low, "links@1")
	many.Evidence = make([]engine.Evidence, store.MaxFindingEvidence+1)
	for i := range many.Evidence {
		many.Evidence[i] = engine.Evidence{Kind: engine.EvidenceLink}
	}
	sev, cat, basis, state, kind := finding("s", "loud", "links@1"), finding("c", engine.Low, "links@1"), finding("b", engine.Low, "links@1"), finding("d", engine.Low, "links@1"), finding("k", engine.Low, "links@1")
	cat.Category = "odd"
	basis.Basis = "vibes"
	state.DefaultState = "maybe"
	kind.Evidence = []engine.Evidence{{Kind: "gossip"}}
	for name, fs := range map[string][]store.FindingRecord{
		"too much evidence": {many}, "severity": {sev}, "category": {cat}, "basis": {basis}, "state": {state}, "evidence kind": {kind},
		"duplicate fingerprint": {finding("x", engine.Low, "links@1"), finding("x", engine.High, "links@1")},
	} {
		if err := putFindings(t, h, fs...); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
	nope := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/none"}
	err := h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceFindings(nope, slices.Values([]store.FindingRecord{finding("x", engine.Low, "links@1")}))
	})
	if !isNotFound(err) {
		t.Errorf("unknown snapshot = %v, want ErrNotFound", err)
	}
}

func TestFindingsOrderFilterAndPrevious(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	other := finding("d", engine.Medium, "dups@1")
	other.Subject = engine.Subject{Kind: engine.NodeFile, ID: "f", Path: "src/f.go"}
	other.Basis = engine.Inferred
	storetest.NoErr(t, putFindings(t, h, finding("z", engine.Low, "links@1"), finding("b", engine.Critical, "links@1"), other, finding("a", engine.Low, "links@1")), "put")
	var fps []string
	got, _, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{})
	for _, f := range got {
		fps = append(fps, f.Fingerprint)
	}
	if want := []string{"b", "d", "a", "z"}; !slices.Equal(fps, want) {
		t.Errorf("order = %v, want critical first, then by fingerprint within a severity: %v", fps, want)
	}
	for name, c := range map[string]struct {
		f    store.FindingFilter
		want int
	}{
		"rule":     {store.FindingFilter{Rules: []string{"dups@1"}}, 1},
		"severity": {store.FindingFilter{Severities: []engine.Severity{engine.Low, engine.Critical}}, 3},
		"basis":    {store.FindingFilter{Bases: []engine.Basis{engine.Inferred}}, 1},
		"subject":  {store.FindingFilter{SubjectKind: engine.NodeFile, SubjectID: "f"}, 1},
		"and":      {store.FindingFilter{Rules: []string{"links@1"}, Severities: []engine.Severity{engine.Medium}}, 0},
	} {
		if g, _, _ := h.Findings.Findings(t.Context(), h.Key, c.f, store.Page{}); len(g) != c.want {
			t.Errorf("%s filter = %d findings, want %d", name, len(g), c.want)
		}
	}
	prev, _, _ := h.Findings.Previous(t.Context(), h.Key, store.Page{})
	if len(prev) != 4 || prev[0].Fingerprint != "a" || prev[1].Fingerprint != "b" || prev[2].SubjectPath != "src/f.go" || prev[2].EvidenceHash != "h-d" {
		t.Errorf("Previous = %+v, want by fingerprint with rule, severity, subject path and evidence hash", prev)
	}
	first, next, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{Limit: 3})
	rest, end, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{Cursor: next, Limit: 3})
	if len(first) != 3 || len(rest) != 1 || end != "" {
		t.Errorf("paging = %d + %d, cursor %q", len(first), len(rest), end)
	}
}

func TestFindingsOtherTables(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return errors.Join(
			tx.ReplaceSuppressionMatches(h.Key, slices.Values([]store.SuppressionMatch{{Fingerprint: "b", SuppressionID: "s2"}, {Fingerprint: "a", SuppressionID: "s9"}, {Fingerprint: "b", SuppressionID: "s1"}})),
			tx.ReplaceFingerprintAliases(h.Key, slices.Values([]store.FingerprintAlias{{Fingerprint: "y", LedgerFingerprint: "o2"}, {Fingerprint: "x", LedgerFingerprint: "o1"}})),
			tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{
				{ItemKey: "b", Kind: "finding", Priority: 1}, {ItemKey: "z", Kind: "finding", Priority: 5}, {ItemKey: "a", Kind: "flag", Priority: 1, Severity: engine.High},
			})))
	}), "write")
	m, _, _ := h.Findings.SuppressionMatches(t.Context(), h.Key, store.Page{})
	if len(m) != 3 || m[0].SuppressionID != "s9" || m[1].SuppressionID != "s1" || m[2].SuppressionID != "s2" {
		t.Errorf("matches = %+v, want by fingerprint then suppression id", m)
	}
	a, _, _ := h.Findings.Aliases(t.Context(), h.Key, store.Page{})
	if len(a) != 2 || a[0].Fingerprint != "x" {
		t.Errorf("aliases = %+v, want by fingerprint", a)
	}
	items, _, _ := h.Findings.AttentionItems(t.Context(), h.Key, store.Page{})
	var keys []string
	for _, i := range items {
		keys = append(keys, i.ItemKey)
	}
	if want := []string{"z", "a", "b"}; !slices.Equal(keys, want) {
		t.Errorf("attention = %v, want highest priority first, then item key: %v", keys, want)
	}
	// Each Replace makes its table exactly the input and leaves the others.
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{}))
	}), "clear attention")
	if items, _, _ = h.Findings.AttentionItems(t.Context(), h.Key, store.Page{}); len(items) != 0 {
		t.Error("attention items not replaced")
	}
	if m, _, _ = h.Findings.SuppressionMatches(t.Context(), h.Key, store.Page{}); len(m) != 3 {
		t.Error("another table changed")
	}
	for name, fn := range map[string]func(store.FindingTx) error{
		"duplicate match": func(tx store.FindingTx) error {
			return tx.ReplaceSuppressionMatches(h.Key, slices.Values([]store.SuppressionMatch{{Fingerprint: "a", SuppressionID: "s"}, {Fingerprint: "a", SuppressionID: "s"}}))
		},
		"duplicate alias": func(tx store.FindingTx) error {
			return tx.ReplaceFingerprintAliases(h.Key, slices.Values([]store.FingerprintAlias{{Fingerprint: "a", LedgerFingerprint: "x"}, {Fingerprint: "a", LedgerFingerprint: "y"}}))
		},
		"duplicate item": func(tx store.FindingTx) error {
			return tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{{ItemKey: "a", Kind: "k"}, {ItemKey: "a", Kind: "k"}}))
		},
		"item severity": func(tx store.FindingTx) error {
			return tx.ReplaceAttentionItems(h.Key, slices.Values([]store.AttentionItem{{ItemKey: "a", Kind: "k", Severity: "loud"}}))
		},
	} {
		if err := h.Findings.Update(t.Context(), fn); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

func TestReadsAreDeterministic(t *testing.T) {
	var runs [2][]string
	for i := range runs {
		h := derivetest.New(t, derivetest.Options{})
		storetest.NoErr(t, putFindings(t, h, finding("q", engine.Low, "links@1"), finding("p", engine.Low, "links@1"), finding("r", engine.High, "links@1")), "put")
		got, _, _ := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{})
		for _, f := range got {
			runs[i] = append(runs[i], f.Fingerprint)
		}
	}
	if !slices.Equal(runs[0], runs[1]) || !slices.Equal(runs[0], []string{"r", "p", "q"}) {
		t.Errorf("runs = %v", runs)
	}
}
