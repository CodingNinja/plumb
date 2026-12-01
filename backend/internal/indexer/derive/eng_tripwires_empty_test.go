package derive_test

import (
	"slices"
	"testing"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

// A source file with no stored content (git's empty blob, or a file that was not extracted) has no symbols. It must
// not fail the tripwires engine: one such file used to stop tripwires and every engine after it for the snapshot
// (commit bf4b4f27). The file with symbols next to it is still checked.
func TestTripwiresEmptyBlobHasNoSymbolsAndNoFailure(t *testing.T) {
	h := derivetest.New(t, derivetest.Options{Ledger: &ledgerview.Rows{DecisionTripwires: []ledgerview.DecisionTripwire{
		{ID: "w1", DecisionKey: "adr:1", Kind: "keyword", Pattern: "payments", Enabled: true, ActorID: "me", At: 1},
	}}})
	withSymbols, empty := contentOID(t, 80), contentOID(t, 81)
	storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error {
		return tx.PutContent(&store.ContentRecord{
			OID: withSymbols, AdapterID: "go", AdapterVersion: 1, ByteSize: 10, LineCount: 20, ParsedAt: storetest.Epoch, Title: "pay", TitleSource: "filename",
			NormalizedSHA256: "00112233445566778899aabbccddeeff00112233445566778899aabbccddeeff",
			Sections:         []store.SectionRecord{{Ordinal: 0, ParentOrdinal: store.NoParent, EndLine: 20, EndByte: 10}},
			SourceParse:      &store.SourceParseRecord{Language: "go", Extractor: "heuristic@1", SymbolCount: 1, ParsedAt: storetest.Epoch},
			Symbols:          []store.SymbolRecord{{Name: "ProcessPayments", QualifiedName: "billing.ProcessPayments", Kind: "function", StartLine: 7, EndLine: 12}},
		})
	}), "PutContent")
	// "empty" is deliberately not stored: Contents.Symbols answers ErrNotFound for it, as it does for an empty blob.
	storetest.NoErr(t, h.Index.Update(t.Context(), func(tx store.IndexTx) error {
		return tx.PutSnapshotFiles(h.Key, slices.Values([]store.SnapshotFile{
			{Path: repoPath(t, "billing/empty.go"), Content: empty, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
			{Path: repoPath(t, "billing/pay.go"), Content: withSymbols, Status: store.FileClean, Kind: store.FileSource, Availability: repo.Present},
		}))
	}), "snapshot files")

	runWatchEngine(t, h) // fails the test if the engine returns an error

	var got []string
	for _, c := range h.Candidates() {
		if c.Rule != tripwires.RuleTripwireHit {
			t.Errorf("candidate %+v", c)
		}
		for _, e := range c.Evidence {
			got = append(got, e.Path)
		}
	}
	// A symbol match is a keyword hit, which is a finding only when a judge confirms it (fq-05): none here.
	if len(got) != 0 {
		t.Errorf("hits in %v, want none (a keyword hit needs a judge)", got)
	}
}
