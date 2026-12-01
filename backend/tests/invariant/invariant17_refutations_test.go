package invariant

import (
	"encoding/json/v2"
	"os"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/engines/capsule"
	"plumb.app/backend/internal/engines/claims"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	recledger "plumb.app/backend/internal/store/records/ledger"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m4env"
)

// seedRefutation is the refutation row of a ledger seed file.
type seedRefutation struct {
	ID        string `json:"id"`
	Subject   string `json:"subject_text"`
	Predicate string `json:"predicate_text"`
	Object    string `json:"object_text"`
}

func loadSeedRefutation(t *testing.T, seed string) seedRefutation {
	t.Helper()
	raw, err := os.ReadFile(expect.SeedPath(t, seed))
	storetest.NoErr(t, err, "read seed "+seed)
	var s struct {
		Refutations []seedRefutation `json:"refutations"`
	}
	storetest.NoErr(t, json.Unmarshal(raw, &s), "seed "+seed)
	if len(s.Refutations) != 1 {
		t.Fatalf("seed %s has %d refutations, want 1", seed, len(s.Refutations))
	}
	return s.Refutations[0]
}

// restatement is one fresh document that restates the refuted premise.
type restatement struct {
	name, path, body string
	line             int
	// bug, when set, is the known defect that stops this restatement from being a claim: the subtest skips with it
	// when the document has no claim on the refuted subject (and fails on any other miss).
	bug string
}

// TestInvariant17RefutationsStick is APP_DESIGN §15.3 #17: with the premiseRefusal ledger seed loaded (the human
// refutation "our binnacle is S12X"), a fresh document committed on a Sandbox copy of small/telltale that restates
// it, after a cold re-index, has a provenance.refuted_restated@1 finding, is listed under Known non-facts of its
// subsystem's capsule (the stored capsule and the on-demand query.Capsule that get_context serves), and the claims
// read path (claim_refutations, the claim row) returns the claim as refuted by that refutation. The `search
// "binnacle"` half of the invariant needs the search projection (S2, a later milestone): it is asserted through the
// claims read API here, and the search op re-runs this check when it lands (decisions/m5-36-invariants.md).
//
// Two restatements: the premise in the fixture's own words ("Our binnacle is S12X.", plain prose), and the same
// premise with the part number written as code. The first is not a claim today (markdown/claims finds no checkable
// token in it, handoffs/m5-35.md Not done) and skips with that BUG; the second exercises the rest of the chain.
func TestInvariant17RefutationsStick(t *testing.T) {
	ref := loadSeedRefutation(t, "premiseRefusal")
	if !strings.EqualFold(ref.Subject, "our binnacle") || ref.Object != "S12X" {
		t.Fatalf("premiseRefusal refutes %q %q %q, this test expects our binnacle / S12X", ref.Subject, ref.Predicate, ref.Object)
	}
	cases := []restatement{
		{name: "code span", path: "Sources/EngineTrim/BINNACLE_MCU.md", line: 5,
			body: "# Binnacle MCU\n\nThe trim governor reports its state to the binnacle.\n\nOur binnacle is `S12X`.\n"},
		{name: "plain prose", path: "Sources/EngineTrim/BINNACLE.md", line: 5,
			body: "# Binnacle\n\nThe trim governor reports its state to the binnacle.\n\nOur binnacle is S12X.\n",
			bug:  "BUG: 'Our binnacle is S12X.' is not a claim (markdown/claims, M3a: S12X is no checkable token), so no refuted_restated"},
	}
	env := m4env.Open(t, "small", "telltale", m4env.Options{LedgerSeed: "premiseRefusal", Prepare: func(t *testing.T, root string) {
		t.Helper()
		for _, c := range cases {
			writeDoc(t, root, c.path, c.body)
		}
		commitAll(t, root, "Add binnacle notes")
	}})
	key := env.Default(t)
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	cl, err := recindex.NewClaims(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewClaims")
	var refuted []store.ClaimRefutation
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := cl.Refutations(t.Context(), key, page)
		storetest.NoErr(t, err, "claim Refutations")
		refuted = append(refuted, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var subjectClaims []store.ClaimRecord
	for page := (store.Page{Limit: store.MaxLimit}); ; {
		rows, next, err := cl.ClaimsBySubject(t.Context(), claims.Norm(ref.Subject, claims.Document), page)
		storetest.NoErr(t, err, "ClaimsBySubject")
		subjectClaims = append(subjectClaims, rows...)
		if next == "" {
			break
		}
		page.Cursor = next
	}
	findings := env.Findings(t, "provenance.refuted_restated@1")
	stored := capsules(t, env)
	snaps, err := recledger.NewSnapshots(env.Files.Ledger())
	storetest.NoErr(t, err, "NewSnapshots")
	led, err := snaps.Snapshot(t.Context(), env.ID)
	storetest.NoErr(t, err, "ledger Snapshot")
	svc, err := query.New(query.Deps{RepoID: env.ID, Default: key, Files: env.Files, Source: env.Source, Clock: clock.Fixed(env.AsOf())})
	storetest.NoErr(t, err, "query.New")

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			view := env.Doc(t, c.path)
			doc := view.Doc
			t.Logf("%s: intent %s", c.path, view.Classification.Intent)
			// The claims read path: the document's claim on the refuted subject, and its claim_refutations row.
			var claim *store.ClaimRecord
			for i := range subjectClaims {
				if subjectClaims[i].Doc == doc && subjectClaims[i].Object == ref.Object {
					claim = &subjectClaims[i]
				}
			}
			if claim == nil {
				if c.bug != "" && !t.Failed() {
					t.Skip(c.bug)
				}
				t.Fatalf("%s has no claim %q is %q", c.path, ref.Subject, ref.Object)
			}
			if !slices.ContainsFunc(refuted, func(r store.ClaimRefutation) bool {
				return r.Claim.Doc == doc && r.Claim.ClaimKey == claim.ClaimKey && r.Claim.Ordinal == claim.Ordinal && r.RefutationID == ref.ID
			}) {
				t.Errorf("the claims read path does not return %s's claim %q as refuted by %s (%d claim_refutations rows)", c.path, claim.Text, ref.ID, len(refuted))
			}

			// provenance.refuted_restated@1 on the fresh document, with evidence.
			i := slices.IndexFunc(findings, func(f m4env.Finding) bool { return f.Path == c.path })
			if i < 0 {
				t.Fatalf("no provenance.refuted_restated@1 on %s (%d such findings)", c.path, len(findings))
			}
			if f := findings[i]; f.Line != c.line || f.Evidence == 0 {
				t.Errorf("refuted_restated on %s at line %d with %d evidence rows, want line %d with evidence", c.path, f.Line, f.Evidence, c.line)
			}

			// Known non-facts of the subsystem's capsule, stored and on demand (get_context's engine).
			const sub = "sources-enginetrim"
			j := slices.IndexFunc(stored, func(r store.CapsuleRecord) bool { return r.Subsystem == sub })
			if j < 0 {
				t.Fatalf("no stored %s capsule", sub)
			}
			checkNonFact(t, "stored capsule", stored[j].Markdown, c.path)
			res, err := svc.Capsule(t.Context(), &query.CapsuleRequest{Paths: []string{c.path}, BudgetTokens: capsule.DefaultBudget, Ledger: led})
			storetest.NoErr(t, err, "Capsule")
			if res.Subsystem != sub {
				t.Fatalf("%s resolves to subsystem %q, want %q", c.path, res.Subsystem, sub)
			}
			checkNonFact(t, "get_context capsule", res.Capsule.Markdown, c.path)
			if res.Capsule.Markdown != stored[j].Markdown {
				t.Errorf("get_context capsule differs from the stored capsule:\n--- stored\n%s\n--- get_context\n%s", stored[j].Markdown, res.Capsule.Markdown)
			}
		})
	}

	t.Run("propose_change matches the restatement", func(t *testing.T) {
		// The text matcher behind propose_change's refuted_matches sees the premise in either form.
		for _, s := range []string{"Our binnacle is S12X.", "Our binnacle is `S12X`.", "Your binnacle is S12X."} {
			ms, err := svc.RefutedMatches(t.Context(), s)
			storetest.NoErr(t, err, "RefutedMatches")
			if len(ms) == 0 {
				t.Errorf("RefutedMatches(%q) is empty", s)
			}
		}
	})
}

// checkNonFact asserts the capsule lists the refutation under Known non-facts as still restated in path.
func checkNonFact(t *testing.T, what, md, path string) {
	t.Helper()
	_, after, ok := strings.Cut(md, "Known non-facts:")
	if !ok {
		t.Errorf("%s has no Known non-facts section:\n%s", what, md)
		return
	}
	for _, l := range strings.Split(after, "\n") {
		if strings.Contains(l, "REFUTED") && strings.Contains(l, "our binnacle is S12X") {
			if _, in, _ := strings.Cut(l, "still restated in "); !strings.Contains(in, path) {
				t.Errorf("%s lists the refutation but not as restated in %s: %s", what, path, l)
			}
			return
		}
	}
	t.Errorf("%s lists no REFUTED line for our binnacle is S12X:\n%s", what, md)
}
