package derive_test

import (
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func findingsEngineFor(t *testing.T) derive.Engine { return namedEngine(t, "findings") }

func TestFindingsSpecValidatesWithEveryProducer(t *testing.T) {
	var specs []engine.Spec
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
	}
	// The authority label is written by the topics engine (m4-27), which may not have landed yet.
	const label = "snapshot_documents.authority_label"
	if !slices.ContainsFunc(specs, func(s engine.Spec) bool { return slices.Contains(s.Writes, label) }) {
		specs = append(specs, writerOf("labels_stub", engine.L2, label))
	}
	if _, err := engine.Validate(specs, engine.InputColumns()); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if _, err := engine.NewRuleSet(derive.FindingRules()); err != nil {
		t.Fatalf("rule catalogue: %v", err)
	}
	reads := engine.NewColumnSet(findingsEngineFor(t).Spec().Reads...)
	for _, r := range derive.FindingRules() {
		if !reads.Has(engine.CandidatesColumn(r.ID)) {
			t.Errorf("findings does not read candidates of %s", r.ID)
		}
	}
}

func brokenLinkCand(doc, path, target string, sev engine.Severity) engine.Candidate {
	return engine.Candidate{
		Rule: integrity.RuleBrokenLink, Subject: engine.Subject{Kind: engine.NodeDoc, ID: doc, Path: path, Line: 4},
		SubjectKey: doc, EvidenceKey: target, Severity: sev, Basis: engine.Observed, Title: "Broken link " + target,
		Evidence:    []engine.Evidence{{Kind: engine.EvidenceLink, Path: path, StartLine: 4, EndLine: 4, Excerpt: target}},
		Explanation: engine.Explanation{Summary: "target missing"}, FixPrompt: "Fix " + target + ".",
	}
}

func runFindings(t *testing.T, h *derivetest.Harness) {
	t.Helper()
	spec := findingsEngineFor(t).Spec()
	storetest.NoErr(t, findingsEngineFor(t).Run(t.Context(), h.EnvFor(&spec)), "Run findings")
}

func allFindings(t *testing.T, h *derivetest.Harness) []store.FindingRecord {
	t.Helper()
	recs, _, err := h.Findings.Findings(t.Context(), h.Key, store.FindingFilter{}, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Findings")
	return recs
}

func resolvedFeed(t *testing.T, h *derivetest.Harness) map[string]string {
	t.Helper()
	x, err := h.Files.Index(t.Context(), h.RepoID)
	storetest.NoErr(t, err, "Files.Index")
	rows, err := x.DB().Readers().QueryContext(t.Context(),
		`SELECT entity_id, COALESCE(content_hash, ''), view_id FROM change_feed WHERE entity_kind = ?`, derive.EntityFindingResolved)
	storetest.NoErr(t, err, "feed")
	defer func() { storetest.NoErr(t, rows.Close(), "close") }()
	out := map[string]string{}
	for rows.Next() {
		var id, hash, view string
		storetest.NoErr(t, rows.Scan(&id, &hash, &view), "scan")
		if view != "primary" {
			t.Errorf("feed view %q, want primary", view)
		}
		out[id] = hash
	}
	storetest.NoErr(t, rows.Err(), "rows")
	return out
}

func TestFindingsWriteBumpEvidenceAndAsOf(t *testing.T) {
	asOf := storetest.Epoch.Add(48 * time.Hour)
	h := derivetest.New(t, derivetest.Options{AsOf: asOf})
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions"},
		derivetest.DocSpec{Path: "docs/guide.md", Intent: "guide_setup"},
	)
	claude, guide := docs[0].UID.String(), docs[1].UID.String()
	for _, c := range []engine.Candidate{
		brokenLinkCand(claude, "CLAUDE.md", "docs/a.md", engine.Medium),
		brokenLinkCand(guide, "docs/guide.md", "docs/a.md", engine.Medium),
	} {
		storetest.NoErr(t, h.Sink.Emit(c), "emit")
	}
	runFindings(t, h)

	recs := allFindings(t, h)
	if len(recs) != 2 {
		t.Fatalf("findings = %d", len(recs))
	}
	bySubject := map[string]store.FindingRecord{}
	for _, r := range recs {
		bySubject[r.Subject.ID] = r
		if !r.DetectedAt.Equal(asOf) || len(r.Evidence) != 1 || r.FirstSeenCommit != storetest.IdxOID(t, 1) {
			t.Errorf("%s: detected %v evidence %d first seen %s", r.Subject.Path, r.DetectedAt, len(r.Evidence), r.FirstSeenCommit)
		}
	}
	if bySubject[claude].Severity != engine.High || bySubject[guide].Severity != engine.Medium {
		t.Errorf("severities: instruction file %s, guide %s", bySubject[claude].Severity, bySubject[guide].Severity)
	}
	n, err := h.Findings.WithoutEvidence(t.Context(), h.Key)
	storetest.NoErr(t, err, "WithoutEvidence")
	if n != 0 {
		t.Errorf("%d findings without evidence", n)
	}
}

func TestFindingsRefuseCandidateWithoutEvidence(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	d := h.Seed(derivetest.DocSpec{Path: "a.md"})
	c := brokenLinkCand(d[0].UID.String(), "a.md", "x.md", engine.Low)
	c.Evidence = nil
	storetest.NoErr(t, h.Sink.Emit(c), "emit")
	spec := findingsEngineFor(t).Spec()
	if err := findingsEngineFor(t).Run(t.Context(), h.EnvFor(&spec)); err == nil {
		t.Fatal("a candidate without evidence became a finding")
	}
	if got := allFindings(t, h); len(got) != 0 {
		t.Errorf("findings written: %d", len(got))
	}
}

func TestFindingsDiffResolvedGoesToTheChangeFeed(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{})
	d := h.Seed(derivetest.DocSpec{Path: "a.md"})
	uid := d[0].UID.String()
	storetest.NoErr(t, h.Sink.Emit(brokenLinkCand(uid, "a.md", "x.md", engine.Low)), "emit")
	storetest.NoErr(t, h.Sink.Emit(brokenLinkCand(uid, "a.md", "y.md", engine.Low)), "emit")
	runFindings(t, h)
	if got := resolvedFeed(t, h); len(got) != 0 {
		t.Fatalf("first run resolved %v", got)
	}
	first := allFindings(t, h)
	if len(first) != 2 {
		t.Fatalf("findings = %d", len(first))
	}

	// Second run: y.md is fixed, z.md is new; x.md stays.
	h.Sink.Reset()
	storetest.NoErr(t, h.Sink.Emit(brokenLinkCand(uid, "a.md", "x.md", engine.Low)), "emit")
	storetest.NoErr(t, h.Sink.Emit(brokenLinkCand(uid, "a.md", "z.md", engine.Low)), "emit")
	runFindings(t, h)

	fpY := engine.Fingerprint(integrity.RuleBrokenLink, uid, "y.md")
	feed := resolvedFeed(t, h)
	if len(feed) != 1 || feed[fpY] != storetest.IdxOID(t, 1).String() {
		t.Fatalf("resolved feed = %v, want only %s resolved by the tip", feed, fpY)
	}
	var fps []string
	for _, r := range allFindings(t, h) {
		fps = append(fps, r.Fingerprint)
	}
	if len(fps) != 2 || slices.Contains(fps, fpY) {
		t.Errorf("findings after the second run = %v", fps)
	}
	// Running again with the same candidates resolves nothing more.
	runFindings(t, h)
	if got := resolvedFeed(t, h); len(got) != 1 {
		t.Errorf("resolved feed grew: %v", got)
	}
}

func TestFindingsAliasesFollowDocAliases(t *testing.T) {
	// The ledger judged the finding under the pre-rewrite doc id "b_branch"; the live doc is canonical. Doc uids
	// are a function of the seeded history, so a first harness tells the second one the uid.
	live := derivetest.New(t, derivetest.Options{}).Seed(derivetest.DocSpec{Path: "a.md"})[0].UID.String()
	ledgerFP := engine.Fingerprint(integrity.RuleBrokenLink, "b_branch", "x.md")
	h := derivetest.New(t, derivetest.Options{Ledger: &ledgerview.Rows{
		FindingStates: []ledgerview.FindingState{{
			Fingerprint: ledgerFP, ActorKind: ledgerview.Human, State: "dismissed", EvidenceHash: "h", At: 1,
		}},
		DocAliases: []ledgerview.DocAlias{{AliasDocID: "b_branch", CanonicalDocID: live, Reason: "squash_merge", Method: "exact", At: 1}},
	}})
	if got := h.Seed(derivetest.DocSpec{Path: "a.md"})[0].UID.String(); got != live {
		t.Fatalf("uid %s differs from %s", got, live)
	}
	storetest.NoErr(t, h.Sink.Emit(brokenLinkCand(live, "a.md", "x.md", engine.Low)), "emit")
	runFindings(t, h)

	aliases, _, err := h.Findings.Aliases(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Aliases")
	want := store.FingerprintAlias{Fingerprint: engine.Fingerprint(integrity.RuleBrokenLink, live, "x.md"), LedgerFingerprint: ledgerFP}
	if len(aliases) != 1 || aliases[0] != want {
		t.Fatalf("aliases = %+v, want %+v", aliases, want)
	}
}
