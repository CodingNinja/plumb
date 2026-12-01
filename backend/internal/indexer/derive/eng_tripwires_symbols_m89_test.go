package derive_test

import (
	"context"
	"slices"
	"testing"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// A keyword watch is checked against the names of code symbols (m89-14, derive path): the engine reads
// code_symbols of the snapshot's source files and the hit points at the file and line of the declaration.
// confirmingJudge is the judge a test gives the engine (fq-05, fx-02): it confirms every keyword hit it is asked
// about, quoting the decision's first sentence, and records the files it was asked about.
type confirmingJudge struct{ asked *[]string }

func (j confirmingJudge) Contradicts(_ context.Context, d tripwires.Decision, h tripwires.Hit, _ string) (tripwires.Contradiction, bool, error) {
	*j.asked = append(*j.asked, h.Path)
	return tripwires.Contradiction{Sentence: d.Sentences[0], Why: "the changed text goes against it"}, true, nil
}

// The keyword watch of a decision from 2020 reads the code symbols of a file that is not committed yet. A hit counts
// only when the judge confirms it (fq-05), and the judge is only asked about text added after the decision, so the
// test gives the engine a decision with a date, a ref (the history is complete) and a judge.
func TestM89TripwiresKeywordWatchReadsCodeSymbols(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Extracted: map[string]adapter.Output{
		"docs/adr/0001.md": {Decisions: []adapter.DecisionRecord{{
			Key: "adr:1", Title: "Keep payments out of the app", Status: adapter.DecisionAccepted,
			SourceKind: adapter.DecisionFromADR, Basis: adapter.Basis("observed"),
			DecidedAt: time.Date(2020, 1, 2, 0, 0, 0, 0, time.UTC),
			Options:   []adapter.DecisionOption{{Ordinal: 1, Title: "Hosted checkout", Outcome: adapter.OptionChosen}},
		}}},
	}, Ledger: &ledgerview.Rows{DecisionTripwires: []ledgerview.DecisionTripwire{
		{ID: "w1", DecisionKey: "adr:1", Kind: "keyword", Pattern: "payments", Enabled: true, ActorID: "me", At: 1},
	}}})
	oid := contentOID(t, 70)
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.PutContent(&store.ContentRecord{
			OID: oid, AdapterID: "go", AdapterVersion: 1, ByteSize: 10, LineCount: 20, ParsedAt: storetest.Epoch, Title: "pay", TitleSource: "filename",
			NormalizedSHA256: "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
			Sections:         []store.SectionRecord{{Ordinal: 0, ParentOrdinal: store.NoParent, EndLine: 20, EndByte: 10}},
			SourceParse:      &store.SourceParseRecord{Language: "go", Extractor: "heuristic@1", SymbolCount: 2, ParsedAt: storetest.Epoch},
			Symbols: []store.SymbolRecord{
				{Name: "ProcessPayments", QualifiedName: "billing.ProcessPayments", Kind: "function", StartLine: 7, EndLine: 12},
				{Name: "Unrelated", QualifiedName: "billing.Unrelated", Kind: "function", StartLine: 14, EndLine: 18},
			},
		})
	}), "PutContent")
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(h.Key, slices.Values([]store.SnapshotFile{
			{Path: repoPath(t, "billing/pay.go"), Content: oid, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
		}))
	}), "snapshot files")
	h.Seed(derivetest.DocSpec{Path: "docs/adr/0001.md", Intent: "decision", Body: "# Keep payments out of the app\n"})
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.UpsertRefs([]repo.Ref{{Name: "refs/heads/main", OID: storetest.IdxOID(t, 1), Kind: repo.RefBranch}})
	}), "refs")
	l1 := engineNamed(t, "decisions")
	storetest.NoErr(t, l1.Run(t.Context(), h.EnvFor(ptr(l1.Spec()))), "decisions run")
	var asked []string
	e := derive.NewTripwiresEngine(confirmingJudge{asked: &asked})
	storetest.NoErr(t, e.Run(t.Context(), h.EnvFor(ptr(e.Spec()))), "tripwires run")

	var got []string
	for _, c := range h.Candidates() {
		if c.Rule != tripwires.RuleTripwireHit || c.SubjectKey != "adr:1" {
			t.Errorf("candidate %+v", c)
		}
		for _, e := range c.Evidence {
			got = append(got, e.Path)
			if e.StartLine != 7 {
				t.Errorf("evidence line %d, want the declaration at 7", e.StartLine)
			}
		}
	}
	if !slices.Equal(got, []string{"billing/pay.go"}) {
		t.Errorf("hits in %v, want the one file with a matching symbol", got)
	}
}
