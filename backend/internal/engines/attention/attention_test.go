package attention

import (
	"encoding/json/v2"
	"math"
	"testing"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
)

const (
	day    = int64(86_400_000)
	asOf   = 1_800_000_000_000
	fpOpen = "fp-open"
)

func ledger(t *testing.T, r *ledgerview.Rows) *ledgerview.Snapshot {
	t.Helper()
	s, err := ledgerview.New("repo", r)
	if err != nil {
		t.Fatalf("ledgerview.New: %v", err)
	}
	return s
}

func finding(fp string, sev engine.Severity) Finding {
	return Finding{
		Fingerprint: fp, Rule: "integrity.broken_link@1", Severity: sev, Title: "Broken link", DefaultState: "confirmed",
		EvidenceHash: "h1", SubjectPath: "docs/a.md", SubjectLine: 3, DocID: "d1",
		Explanation: `{"summary":"s","signals":[],"suggestion":"fix it","fix_prompt_template":"In docs/a.md:3, fix."}`,
	}
}

func state(fp, st string, kind ledgerview.ActorKind, at int64) ledgerview.FindingState {
	return ledgerview.FindingState{
		Fingerprint: fp, ActorKind: kind, ActorID: string(kind) + "-1", State: st, At: at, Attested: kind == ledgerview.Agent,
	}
}

func build(t *testing.T, in *Input) map[string]Item {
	t.Helper()
	items, err := Build(in)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	out := map[string]Item{}
	for _, it := range items {
		out[it.Key] = it
	}
	return out
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestFindingItemAndPriorityArithmetic(t *testing.T) {
	f := finding(fpOpen, engine.High)
	f.CommitMs = asOf - 14*day // one half-life: recency 0.5
	in := &Input{
		AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{f},
		Docs: []Doc{{UID: "d1", Path: "docs/a.md", ContentOID: "c1", Intent: "specification", Authority: 80}},
	}
	// Seen marks keep the doc itself out of the queue.
	in.Ledger = ledger(t, &ledgerview.Rows{InboxMarks: []ledgerview.InboxMark{{ActorID: "me", DocID: "d1", SeenContentOID: "c1", At: 1}}})
	got := build(t, in)
	it, ok := got["finding:"+fpOpen]
	if !ok || len(got) != 1 {
		t.Fatalf("items = %v", got)
	}
	want := 4.0 * (0.8 + 0.5) * 1.2 * 1.0 * 0.5
	if !near(it.Priority, want) {
		t.Errorf("priority = %v, want %v", it.Priority, want)
	}
	if it.Kind != KindFinding || it.Severity != engine.High || it.IsCritical || it.CreatedAt != asOf {
		t.Errorf("item = %+v", it)
	}
	var p findingPayload
	if err := json.Unmarshal([]byte(it.Payload), &p); err != nil {
		t.Fatal(err)
	}
	if p.FixPrompt != "In docs/a.md:3, fix." || p.Suggestion != "fix it" || p.Path != "docs/a.md" || p.State != "confirmed" {
		t.Errorf("payload = %+v", p)
	}
}

func TestPriorityFactors(t *testing.T) {
	if got := Priority(WeightCritical, 100, "agent_instructions", 1, 1); !near(got, 8*1.5*1.3) {
		t.Errorf("critical instruction = %v", got)
	}
	if got := Priority(WeightLow, 0, "session_notes", 2, 0.25); !near(got, 1*0.5*0.2*2*0.25) {
		t.Errorf("low notes = %v", got)
	}
	for in, want := range map[string]float64{
		"agent_instructions": 1.3, "api_reference": 1.2, "specification": 1.2, "architecture": 1.1, "guide_setup": 1.0,
		"plan": 0.6, "changelog": 0.2, "session_notes": 0.2, "readme": 1.0, "": 1.0,
	} {
		if got := IntentSensitivity(in); got != want {
			t.Errorf("IntentSensitivity(%q) = %v, want %v", in, got, want)
		}
	}
	if Recency(0, asOf) != 1 || Recency(asOf+day, asOf) != 1 || !near(Recency(asOf-28*day, asOf), 0.25) {
		t.Error("recency curve")
	}
	if Recency(asOf-1000*day, asOf) != RecencyFloor {
		t.Error("recency floor")
	}
	if !near(SeverityWeight(engine.Critical), WeightCritical) || SeverityWeight("x") != WeightInfo {
		t.Error("severity weight")
	}
}

func TestCriticalAndDecay(t *testing.T) {
	in := &Input{
		AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{finding(fpOpen, engine.Critical)},
		Docs:  []Doc{{UID: "d1", Path: "docs/a.md", ContentOID: "c1", Authority: 50}},
		Decay: map[string]float64{"d1": 2},
	}
	in.Ledger = ledger(t, &ledgerview.Rows{InboxMarks: []ledgerview.InboxMark{{ActorID: "me", DocID: "d1", SeenContentOID: "c1", At: 1}}})
	it := build(t, in)["finding:"+fpOpen]
	if !it.IsCritical || !near(it.Priority, 8*1.0*1.0*2*1) {
		t.Errorf("item = %+v", it)
	}
}

func TestEffectiveTriageState(t *testing.T) {
	cases := []struct {
		name   string
		states []ledgerview.FindingState
		open   bool
	}{
		{"no row, confirmed default", nil, true},
		{"human confirmed", []ledgerview.FindingState{state("fp", "confirmed", ledgerview.Human, 10)}, true},
		{"companion dismissed hides", []ledgerview.FindingState{state("fp", "dismissed", ledgerview.Companion, 10)}, false},
		{"human newer than companion reopens", []ledgerview.FindingState{
			state("fp", "dismissed", ledgerview.Companion, 10), state("fp", "suspected", ledgerview.Human, 20),
		}, true},
		{"human older than companion stays hidden", []ledgerview.FindingState{
			state("fp", "suspected", ledgerview.Human, 5), state("fp", "dismissed", ledgerview.Companion, 10),
		}, false},
		{"tie goes to the human row", []ledgerview.FindingState{
			state("fp", "dismissed", ledgerview.Companion, 10), state("fp", "confirmed", ledgerview.Human, 10),
		}, true},
		{"agent row changes nothing (dismissed)", []ledgerview.FindingState{state("fp", "dismissed", ledgerview.Agent, 99)}, true},
		{"agent row cannot reopen", []ledgerview.FindingState{
			state("fp", "dismissed", ledgerview.Human, 10), state("fp", "confirmed", ledgerview.Agent, 99),
		}, false},
		{"intentional exception hides", []ledgerview.FindingState{state("fp", "intentional_exception", ledgerview.Human, 10)}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			in := &Input{
				AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{FindingStates: tc.states}),
				Findings: []Finding{finding("fp", engine.Medium)},
			}
			if _, ok := build(t, in)["finding:fp"]; ok != tc.open {
				t.Errorf("open = %v, want %v", ok, tc.open)
			}
		})
	}
}

func TestStateFollowsAliasAndReopenOnChange(t *testing.T) {
	f := finding("live", engine.Medium)
	f.LedgerFingerprint = "old"
	st := state("old", "dismissed", ledgerview.Human, 10)
	in := &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{FindingStates: []ledgerview.FindingState{st}}), Findings: []Finding{f}}
	if _, ok := build(t, in)["finding:live"]; ok {
		t.Error("state under the ledger fingerprint should hide the live finding")
	}
	st.ReopenOnChange, st.EvidenceHash = true, "h0"
	in.Ledger = ledger(t, &ledgerview.Rows{FindingStates: []ledgerview.FindingState{st}})
	if _, ok := build(t, in)["finding:live"]; !ok {
		t.Error("changed evidence should reopen a reopen-on-change dismissal")
	}
	st.EvidenceHash = "h1"
	in.Ledger = ledger(t, &ledgerview.Rows{FindingStates: []ledgerview.FindingState{st}})
	if _, ok := build(t, in)["finding:live"]; ok {
		t.Error("unchanged evidence keeps the dismissal")
	}
}

func TestSuppressedAndSuspectedDefault(t *testing.T) {
	sup := finding("sup", engine.High)
	sup.Suppressed = true
	sus := finding("sus", engine.Low)
	sus.DefaultState = "suspected"
	in := &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{sup, sus}}
	got := build(t, in)
	if _, ok := got["finding:sup"]; ok {
		t.Error("suppressed finding listed")
	}
	if _, ok := got["finding:sus"]; !ok {
		t.Error("suspected finding missing")
	}
}

func TestNewDocAndChangedDocs(t *testing.T) {
	marks := []ledgerview.InboxMark{
		{ActorID: "me", DocID: "same", SeenContentOID: "c-same", At: 5},
		{ActorID: "me", DocID: "big", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "small", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "sect", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "claim", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "intent", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "unknown", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "life", SeenContentOID: "old", At: 5},
		{ActorID: "me", DocID: "boundary", SeenContentOID: "old", At: 5},
		// An older mark of another actor never wins; a mark of an alias counts for the canonical doc.
		{ActorID: "you", DocID: "alias", SeenContentOID: "c-alias", At: 9},
		{ActorID: "me", DocID: "alias2", SeenContentOID: "stale", At: 1},
		{ActorID: "you", DocID: "alias2", SeenContentOID: "c-alias2", At: 2},
	}
	aliases := []ledgerview.DocAlias{{AliasDocID: "alias", CanonicalDocID: "canon"}}
	mk := func(uid string, c *Change) Doc {
		return Doc{UID: uid, Path: uid + ".md", ContentOID: "c-" + uid, Intent: "guide_setup", Authority: 50, Change: c}
	}
	in := &Input{
		AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{InboxMarks: marks, DocAliases: aliases}),
		Docs: []Doc{
			mk("fresh", nil), mk("same", nil),
			mk("big", &Change{LinesAdded: 15, TotalLines: 100}),
			mk("boundary", &Change{LinesDeleted: 14, TotalLines: 100}),
			mk("small", &Change{LinesAdded: 3, LinesDeleted: 2, TotalLines: 100}),
			mk("sect", &Change{SectionsAdded: 1, TotalLines: 100}),
			mk("claim", &Change{ClaimsChanged: 1, TotalLines: 100}),
			mk("intent", &Change{IntentChanged: true}),
			mk("life", &Change{LifecycleChanged: true}),
			mk("unknown", &Change{Unknown: true}),
			mk("canon", nil), mk("alias2", nil),
		},
	}
	got := build(t, in)
	want := map[string]string{
		"newdoc:fresh@c-fresh": KindNewDoc, "change:big@c-big": KindChange, "change:sect@c-sect": KindChange,
		"change:claim@c-claim": KindChange, "change:intent@c-intent": KindChange, "change:life@c-life": KindChange,
		"change:unknown@c-unknown": KindChange,
		// canon's content c-canon differs from the alias mark's c-alias, with no measures: unknown, significant.
		"change:canon@c-canon": KindChange, "change:alias2@c-alias2": "",
	}
	delete(want, "change:alias2@c-alias2")
	for k, kind := range want {
		if got[k].Kind != kind {
			t.Errorf("%s: kind %q, want %q", k, got[k].Kind, kind)
		}
	}
	if len(got) != len(want) {
		t.Errorf("items = %d, want %d: %v", len(got), len(want), keys(got))
	}
	for _, none := range []string{"change:small@c-small", "change:boundary@c-boundary", "change:same@c-same"} {
		if _, ok := got[none]; ok {
			t.Errorf("%s should not be listed", none)
		}
	}
	// Weights: a new doc is WeightNewDoc, a change WeightChange, both at authority 50, guide intent, fresh.
	if !near(got["newdoc:fresh@c-fresh"].Priority, WeightNewDoc) || !near(got["change:big@c-big"].Priority, WeightChange) {
		t.Errorf("priorities = %v, %v", got["newdoc:fresh@c-fresh"].Priority, got["change:big@c-big"].Priority)
	}
	var p docPayload
	if err := json.Unmarshal([]byte(got["change:big@c-big"].Payload), &p); err != nil {
		t.Fatal(err)
	}
	if p.SeenContentOID != "old" || len(p.Reasons) != 1 || p.Reasons[0] != "lines" || p.LinesAdded != 15 {
		t.Errorf("payload = %+v", p)
	}
}

// TestSeenDocStopsBeingNewUntilItChanges is what reading a document does: the mark names the content read, so the
// document leaves Today, and a later edit (a different content) brings it back as a change.
func TestSeenDocStopsBeingNewUntilItChanges(t *testing.T) {
	doc := func(content string, c *Change) Doc {
		return Doc{UID: "readme", Path: "README.md", ContentOID: content, Intent: "guide_setup", Authority: 50, Change: c}
	}
	run := func(marks []ledgerview.InboxMark, d Doc) map[string]Item {
		return build(t, &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{InboxMarks: marks}), Docs: []Doc{d}})
	}
	if got := run(nil, doc("c1", nil)); got["newdoc:readme@c1"].Kind != KindNewDoc {
		t.Fatalf("unread document: %v, want it listed as new", keys(got))
	}
	seen := []ledgerview.InboxMark{{ActorID: "me", DocID: "readme", SeenContentOID: "c1", At: 5}}
	if got := run(seen, doc("c1", nil)); len(got) != 0 {
		t.Fatalf("read document: %v, want nothing", keys(got))
	}
	if got := run(seen, doc("c2", &Change{LinesAdded: 15, TotalLines: 100})); got["change:readme@c2"].Kind != KindChange {
		t.Fatalf("read, then edited: %v, want it listed as changed", keys(got))
	}
}

func keys(m map[string]Item) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

func TestReattachTie(t *testing.T) {
	l := ledger(t, &ledgerview.Rows{
		Verifications: []ledgerview.Verification{{ID: "v1", DocID: "b_old", ActorKind: ledgerview.Human, ActorID: "me", Basis: "judged", Method: "human_review"}, {ID: "v2", DocID: "b_old", ActorKind: ledgerview.Human, ActorID: "me", Basis: "judged", Method: "human_review"}, {ID: "v3", DocID: "other", ActorKind: ledgerview.Human, ActorID: "me", Basis: "judged", Method: "human_review"}},
		DocOverrides:  []ledgerview.DocOverride{{DocID: "b_old", ActorKind: ledgerview.Human, ActorID: "me"}},
	})
	in := &Input{
		AsOf: asOf, Ledger: l,
		Docs: []Doc{
			{UID: "d1", Path: "ARCHITECTURE.md", ContentOID: "c1"}, {UID: "d2", Path: "ARCHITECTURE-v2.md", ContentOID: "c2"},
		},
		Ties: []Tie{{Alias: "b_old", Method: "exact", Candidates: []string{"d1", "d2"}}},
	}
	in.Ledger = ledger(t, &ledgerview.Rows{
		Verifications: l.Rows().Verifications, DocOverrides: l.Rows().DocOverrides,
		InboxMarks: []ledgerview.InboxMark{
			{ActorID: "me", DocID: "d1", SeenContentOID: "c1", At: 1}, {ActorID: "me", DocID: "d2", SeenContentOID: "c2", At: 1},
		},
	})
	got := build(t, in)
	it, ok := got["reattach:b_old"]
	if !ok || len(got) != 1 {
		t.Fatalf("items = %v", keys(got))
	}
	var p tiePayload
	if err := json.Unmarshal([]byte(it.Payload), &p); err != nil {
		t.Fatal(err)
	}
	if p.Judgments != 3 || p.Title != "Re-attach 3 judgments to ARCHITECTURE.md or ARCHITECTURE-v2.md?" || len(p.Candidates) != 2 {
		t.Errorf("payload = %+v", p)
	}
	if it.Kind != KindReattach || !near(it.Priority, WeightTie) {
		t.Errorf("item = %+v", it)
	}
}

func TestOrderAndNoLedger(t *testing.T) {
	hi, lo := finding("a", engine.Critical), finding("b", engine.Info)
	in := &Input{AsOf: asOf, Ledger: ledger(t, &ledgerview.Rows{}), Findings: []Finding{lo, hi}}
	items, err := Build(in)
	if err != nil || len(items) != 2 || items[0].Key != "finding:a" {
		t.Fatalf("items = %+v, %v", items, err)
	}
	if _, err := Build(&Input{AsOf: asOf}); err == nil {
		t.Error("no ledger accepted")
	}
	bad := finding("bad", engine.Low)
	bad.Explanation = "{"
	if _, err := Build(&Input{AsOf: asOf, Ledger: in.Ledger, Findings: []Finding{bad}}); err == nil {
		t.Error("bad explanation accepted")
	}
}

// A document committed before the repository was added to Plumb was already there: it is not new (gf-06). A document
// changed after, one with no known commit time, one whose repository has no added-time, and one a reader has marked
// all behave as before.
func TestDocumentAlreadyThereWhenRepositoryWasAddedIsNotNew(t *testing.T) {
	added := int64(asOf) - 2*day
	mk := func(uid string, commitMs int64) Doc {
		return Doc{UID: uid, Path: uid + ".md", ContentOID: "c-" + uid, Intent: "guide_setup", Authority: 50, CommitMs: commitMs}
	}
	docs := []Doc{
		mk("old", added-day), mk("after", added+day), mk("unknown", 0), mk("same-ms", added),
		mk("marked", added-day),
	}
	marks := []ledgerview.InboxMark{{ActorID: "me", DocID: "marked", SeenContentOID: "older", At: 5}}
	in := &Input{AsOf: asOf, AddedAt: added, Docs: docs, Ledger: ledger(t, &ledgerview.Rows{InboxMarks: marks})}
	got := build(t, in)
	if _, ok := got["newdoc:old@c-old"]; ok {
		t.Error("a document committed before the repository was added is new")
	}
	for _, k := range []string{"newdoc:after@c-after", "newdoc:unknown@c-unknown", "newdoc:same-ms@c-same-ms"} {
		if _, ok := got[k]; !ok {
			t.Errorf("%s is missing: a document changed after (or with no known time, or at) the added-time is new", k)
		}
	}
	if _, ok := got["change:marked@c-marked"]; !ok {
		t.Error("a marked document whose content moved on lost its change item")
	}
	in.AddedAt = 0
	if _, ok := build(t, in)["newdoc:old@c-old"]; !ok {
		t.Error("with no added-time every unmarked document is new, as before")
	}
}
