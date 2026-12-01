package lists

import (
	"context"
	"encoding/json/v2"
	"testing"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

type fakeLedger struct {
	store.LedgerStore
	snap *ledgerview.Snapshot
}

func (f fakeLedger) Snapshot(context.Context, repo.RepoID) (*ledgerview.Snapshot, error) {
	return f.snap, nil
}

type fakeRuntime struct {
	kit.Runtime
	ledger store.LedgerStore
}

func (f fakeRuntime) Ledger() store.LedgerStore { return f.ledger }

type fakeIndex struct {
	store.IndexReader
	store.FindingReader
	recs []store.FindingRecord
}

func (f fakeIndex) Findings(_ context.Context, _ store.SnapshotKey, flt store.FindingFilter, _ store.Page) ([]store.FindingRecord, store.Cursor, error) {
	if flt.SubjectKind != engine.NodeDecision || flt.SubjectID != "adr:0007" {
		return nil, "", nil
	}
	return f.recs, "", nil
}

type fakeRepo struct {
	kit.Repo
	id    repo.RepoID
	index store.IndexReader
}

func (f fakeRepo) ID() repo.RepoID          { return f.id }
func (f fakeRepo) Index() store.IndexReader { return f.index }

func hit(tripwire, path string, line int) store.FindingRecord {
	detail, _ := json.Marshal(map[string]string{"tripwire": tripwire, "source": "doc"})
	return store.FindingRecord{Evidence: []engine.Evidence{{Kind: engine.EvidenceLocation, Path: path, StartLine: line, Excerpt: "subscribe(", Detail: detail}}}
}

// A decision's tripwires are the ledger's rows for it, each with the files its hit findings name; a switched-off one
// and one for another decision are handled, and a tripwire with no finding has no hits.
func TestDecisionTripwires(t *testing.T) {
	rows := &ledgerview.Rows{DecisionTripwires: []ledgerview.DecisionTripwire{
		{ID: "t1", DecisionKey: "adr:0007", Kind: "keyword", Pattern: "subscribe", Enabled: true, ActorID: "u"},
		{ID: "t2", DecisionKey: "adr:0007", Kind: "package", Pattern: "ioredis", Enabled: false, ActorID: "u"},
		{ID: "t3", DecisionKey: "adr:0001", Kind: "keyword", Pattern: "other", Enabled: true, ActorID: "u"},
	}}
	id, err := ids.Parse("0190a1b2-c3d4-7e5f-8a9b-0c1d2e3f4a5b")
	if err != nil {
		t.Fatal(err)
	}
	snap, err := ledgerview.New(id.String(), rows)
	if err != nil {
		t.Fatal(err)
	}
	r := fakeRepo{id: id, index: fakeIndex{recs: []store.FindingRecord{hit("t1", "src/can.cpp", 12), hit("t1", "docs/arch.md", 4), hit("tx", "x.md", 1)}}}
	call := &kit.Call{Runtime: fakeRuntime{ledger: fakeLedger{snap: snap}}}

	got, err := decisionTripwires(context.Background(), call, r, store.SnapshotKey{}, "adr:0007")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("got %d tripwires, want the 2 of adr:0007: %+v", len(got), got)
	}
	if got[0].ID != "t1" || got[0].HitCount != 2 || len(got[0].Hits) != 2 || got[0].Hits[0].Path != "docs/arch.md" || got[0].Hits[1].Line != 12 {
		t.Errorf("t1 = %+v, want 2 hits ordered by path", got[0])
	}
	if got[1].ID != "t2" || got[1].Enabled || got[1].HitCount != 0 || got[1].Hits == nil {
		t.Errorf("t2 = %+v, want switched off, no hits, an empty list", got[1])
	}
	for i := range got {
		if err := got[i].Validate(); err != nil {
			t.Errorf("tripwire %d: %v", i, err)
		}
	}
	none, err := decisionTripwires(context.Background(), call, r, store.SnapshotKey{}, "adr:0099")
	if err != nil || len(none) != 0 || none == nil {
		t.Errorf("a decision without tripwires: %v %v, want an empty list", none, err)
	}
}
