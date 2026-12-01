package findings

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// receiptRT is a runtime with just what Today's receipt source reads: one repository that is not indexed yet, a
// ledger with the person's marks, a clock and the sessions the agents service would answer with.
type receiptRT struct {
	kit.Runtime
	id       ids.ID
	now      time.Time
	marks    []ledgerview.AttentionMark
	sessions []gen.AgentSessionReceipt
}

func (f *receiptRT) Clock() clock.Clock { return clock.Fixed(f.now) }
func (f *receiptRT) Repo(context.Context, string) (kit.Repo, error) {
	return &receiptRepo{id: f.id}, nil
}
func (f *receiptRT) Ledger() store.LedgerStore { return receiptLedger{f: f} }
func (f *receiptRT) AgentSessions(context.Context, *gen.AgentsSessionsParams) (*gen.AgentsSessionsResult, error) {
	return &gen.AgentsSessionsResult{Sessions: f.sessions}, nil
}

type receiptLedger struct {
	store.LedgerStore
	f *receiptRT
}

func (l receiptLedger) Snapshot(_ context.Context, id ids.ID) (*ledgerview.Snapshot, error) {
	return ledgerview.New(id.String(), &ledgerview.Rows{AttentionMarks: l.f.marks})
}

type receiptRepo struct {
	kit.Repo
	id ids.ID
}

func (r *receiptRepo) ID() ids.ID { return r.id }
func (r *receiptRepo) Record() store.Repository {
	return store.Repository{ID: r.id, DisplayName: "Plumb"}
}
func (r *receiptRepo) Index() store.IndexReader { return emptyIndex{} }

// emptyIndex has no snapshots: the repository is not indexed yet.
type emptyIndex struct{ store.IndexReader }

func (emptyIndex) Snapshots(context.Context, store.Page) ([]store.Snapshot, store.Cursor, error) {
	return nil, "", nil
}

func newReceiptRT(t *testing.T, sessions ...gen.AgentSessionReceipt) *receiptRT {
	t.Helper()
	id, err := ids.Parse("0192f0c0-1111-7000-8000-000000000001")
	if err != nil {
		t.Fatal(err)
	}
	rt := &receiptRT{id: id, now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC), sessions: sessions}
	for i := range rt.sessions {
		rt.sessions[i].RepoID = id.String()
	}
	return rt
}

func endedSession(id string, ended time.Time, live bool, updated ...string) gen.AgentSessionReceipt {
	rc := gen.AgentSessionReceipt{
		SessionID: id, Agent: "claude-code", StartedAt: ended.Add(-time.Hour), Live: live, DocsUpdated: updated,
		DocsRead: []string{"README.md"},
	}
	if !live {
		rc.EndedAt = ended
	}
	return rc
}

func entriesOf(t *testing.T, rt *receiptRT) []entry {
	t.Helper()
	out, err := receiptEntries(t.Context(), rt, rt.id)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestTodayReceiptsFinishedSessionIsOneCardAndLiveHasNone(t *testing.T) {
	rt := newReceiptRT(t)
	ended := rt.now.Add(-time.Hour)
	done := endedSession("s-done", ended, false, "docs/A.md", "docs/B.md")
	done.DocsCreated = []string{"NOTES_SUMMARY.md"}
	done.Artifacts = []string{"NOTES_SUMMARY.md"}
	done.ImpactChecked = true
	done.DocsToUpdate = []string{"IMPLEMENTATION_PLAN.md"}
	done.Gate = &gen.DocGate{Status: gen.DocGateStatusWarn, Message: "One document may be out of date.", Docs: []gen.DocGateDoc{{Path: "IMPLEMENTATION_PLAN.md", Reason: "x"}}}
	done.CouldNotVerify = []string{"Agent said it updated TRIM.md; TRIM.md unchanged"}
	rt.sessions = []gen.AgentSessionReceipt{done, endedSession("s-live", rt.now, true, "docs/C.md"), endedSession("s-none", ended, false)}
	for i := range rt.sessions {
		rt.sessions[i].RepoID = rt.id.String()
	}

	got := entriesOf(t, rt)
	if len(got) != 1 {
		t.Fatalf("cards = %d, want 1 (a live session and one with no document changes have none)", len(got))
	}
	e := got[0]
	it := e.item
	if want := "Claude Code finished: 3 documents changed, 1 left out of date"; it.Title != want {
		t.Errorf("title = %q, want %q", it.Title, want)
	}
	if it.Kind != gen.TodayItemKindSessionReceipt || e.chip != gen.TodayChipSessions || e.section != gen.TodaySectionNeedsYou {
		t.Errorf("kind %q chip %q section %q", it.Kind, e.chip, e.section)
	}
	if err := it.Validate(); err != nil {
		t.Errorf("the card breaks the catalogue: %v", err)
	}
	r := it.Receipt
	if r == nil || r.SessionID != "s-done" || r.Agent != "Claude Code" || r.DocsAdded != 1 || r.DocsChanged != 2 || len(r.Entries) != 3 {
		t.Fatalf("receipt = %+v", r)
	}
	if r.Gate == nil || r.Gate.Result != gen.GateResultWarn || len(r.CouldNotVerify) != 1 {
		t.Errorf("gate or could-not-verify not carried: %+v", r)
	}
	if !slices.ContainsFunc(r.Entries, func(e gen.ReceiptEntry) bool {
		return e.Doc.Path == "NOTES_SUMMARY.md" && e.Change == gen.ReceiptChangeNew && e.SessionArtifact
	}) {
		t.Errorf("the working note is not a new session artifact: %+v", r.Entries)
	}
	if strings.Contains(it.Title, "claude-code") {
		t.Errorf("title shows the raw agent name: %q", it.Title)
	}
	if _, key, err := splitID("item_ids", it.ItemID); err != nil || key != receiptKeyPrefix+"s-done" {
		t.Errorf("item id %q does not split to the session key: %q %v", it.ItemID, key, err)
	}
}

func TestTodayReceiptsDoNotClaimOutOfDateWhenNotChecked(t *testing.T) {
	rt := newReceiptRT(t)
	rc := endedSession("s1", rt.now.Add(-time.Hour), false, "docs/A.md")
	rc.Gate = &gen.DocGate{Status: gen.DocGateStatusNotChecked, Message: "Plumb has not finished reading this folder yet.", Docs: []gen.DocGateDoc{}}
	rt.sessions = []gen.AgentSessionReceipt{rc}
	got := entriesOf(t, rt)
	if len(got) != 1 || got[0].item.Title != "Claude Code finished: 1 document changed" {
		t.Fatalf("got %+v", got)
	}
	r := got[0].item.Receipt
	if r.Gate != nil || len(r.CouldNotVerify) != 1 {
		t.Errorf("an unchecked gate must show as could-not-verify, not as a gate: %+v", r)
	}
}

func TestTodayReceiptsOldAndReviewedDoNotReappear(t *testing.T) {
	rt := newReceiptRT(t)
	rt.sessions = []gen.AgentSessionReceipt{
		endedSession("s-fresh", rt.now.Add(-2*time.Hour), false, "docs/A.md"),
		endedSession("s-old", rt.now.Add(-15*24*time.Hour), false, "docs/B.md"),
		endedSession("s-13d", rt.now.Add(-13*24*time.Hour), false, "docs/C.md"),
		endedSession("s-snoozed", rt.now.Add(-3*time.Hour), false, "docs/D.md"),
	}
	for i := range rt.sessions {
		rt.sessions[i].RepoID = rt.id.String()
	}
	sections := func() map[string]gen.TodaySection {
		out := map[string]gen.TodaySection{}
		for _, e := range entriesOf(t, rt) {
			out[e.item.Receipt.SessionID] = e.section
		}
		return out
	}
	got := sections()
	if len(got) != 3 || got["s-old"] != "" || got["s-fresh"] != gen.TodaySectionNeedsYou {
		t.Fatalf("before marks: %v, want fresh, 13-day-old and snoozed only", got)
	}
	// Reviewing the fresh one (today.ack session_reviewed) removes it; a snooze that is still running files it under later.
	rt.marks = []ledgerview.AttentionMark{
		{ActorID: "me", ItemKey: receiptKeyPrefix + "s-fresh", Mark: string(store.MarkSessionReviewed), ActorKind: ledgerview.Human, At: rt.now.UnixMilli() - 10},
		{ActorID: "me", ItemKey: receiptKeyPrefix + "s-snoozed", Mark: string(store.MarkSnoozed), Until: rt.now.UnixMilli() + 3_600_000, ActorKind: ledgerview.Human, At: rt.now.UnixMilli() - 10},
	}
	got = sections()
	if _, back := got["s-fresh"]; back || len(got) != 2 || got["s-13d"] != gen.TodaySectionNeedsYou || got["s-snoozed"] != gen.TodaySectionLater {
		t.Errorf("after marks: %v, want the 13-day-old under needs you and the snoozed under later", got)
	}
}

func TestTodayReceiptsNoSessionsNoCards(t *testing.T) {
	if got := entriesOf(t, newReceiptRT(t)); len(got) != 0 {
		t.Errorf("cards = %v", got)
	}
}
