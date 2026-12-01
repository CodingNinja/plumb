package derive_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/attention"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/reattach"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/derive/derivetest"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/storetest"
)

func attentionEngineOf(t *testing.T) derive.Engine { return namedEngine(t, "attention") }

func TestAttentionSpecValidates(t *testing.T) {
	var specs []engine.Spec
	for _, e := range derive.Catalogue() {
		specs = append(specs, e.Spec())
	}
	// The writers of what attention reads whose engines land in other M4 tasks (suppression m4-29, topics m4-27).
	for col, name := range map[engine.Column]string{
		"suppression_matches.fingerprint":    "suppress_stub",
		"snapshot_documents.authority_label": "labels_stub",
	} {
		if !slices.ContainsFunc(specs, func(s engine.Spec) bool { return slices.Contains(s.Writes, col) }) {
			specs = append(specs, writerOf(name, engine.L2, col))
		}
	}
	order, err := engine.Validate(specs, engine.InputColumns())
	if err != nil {
		t.Fatalf("Validate: %v", err)
	}
	pos := map[string]int{}
	for i := range order {
		pos[order[i].Name] = i
	}
	for _, before := range []string{"findings", "authority"} {
		if pos[before] > pos["attention"] {
			t.Errorf("%s runs after attention", before)
		}
	}
}

func attentionItems(t *testing.T, h *derivetest.Harness, ties ...reattach.Tie) map[string]store.AttentionItem {
	t.Helper()
	spec := attentionEngineOf(t).Spec()
	env := h.EnvFor(&spec)
	env.L2.ReattachTies = ties
	storetest.NoErr(t, attentionEngineOf(t).Run(t.Context(), env), "Run attention")
	items, _, err := h.Findings.AttentionItems(t.Context(), h.Key, store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "AttentionItems")
	out := map[string]store.AttentionItem{}
	for _, it := range items {
		out[it.ItemKey] = it
	}
	return out
}

func setLedger(t *testing.T, h *derivetest.Harness, r *ledgerview.Rows) {
	t.Helper()
	l, err := ledgerview.New(h.Ledger.RepoID(), r)
	storetest.NoErr(t, err, "ledgerview.New")
	h.Ledger = l
}

func attentionKeys(m map[string]store.AttentionItem) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func TestAttentionFindingsTriageAndSuppression(t *testing.T) {
	asOf := storetest.Epoch.Add(30 * 24 * time.Hour)
	h := derivetest.New(t, derivetest.Options{AsOf: asOf})
	docs := h.Seed(
		derivetest.DocSpec{Path: "CLAUDE.md", Intent: "agent_instructions"},
		derivetest.DocSpec{Path: "docs/guide.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "docs/plan.md", Intent: "plan"},
	)
	claude, guide, plan := docs[0].UID.String(), docs[1].UID.String(), docs[2].UID.String()
	// Authority: 80 for the guide.
	storetest.NoErr(t, h.Scores.Update(t.Context(), func(tx store.ScoreTx) error {
		if err := tx.BeginL2(h.Key, asOf, h.Ledger.Hash()); err != nil {
			return err
		}
		return tx.SetAuthority(h.Key, slices.Values([]store.AuthorityScore{{Doc: docs[1].UID, Authority: 80}}))
	}), "authority")
	for _, c := range []engine.Candidate{
		brokenLinkCand(claude, "CLAUDE.md", "docs/a.md", engine.Medium),
		brokenLinkCand(guide, "docs/guide.md", "docs/a.md", engine.Medium),
		brokenLinkCand(plan, "docs/plan.md", "docs/a.md", engine.Medium),
	} {
		storetest.NoErr(t, h.Sink.Emit(c), "emit")
	}
	runFindings(t, h)
	fp := map[string]string{}
	for _, r := range allFindings(t, h) {
		fp[r.Subject.ID] = r.Fingerprint
	}
	// The plan's finding is suppressed.
	storetest.NoErr(t, h.Findings.Update(t.Context(), func(tx store.FindingTx) error {
		return tx.ReplaceSuppressionMatches(h.Key, slices.Values([]store.SuppressionMatch{{Fingerprint: fp[plan], SuppressionID: "s1"}}))
	}), "suppression")
	// All three documents were seen, so only the findings are items.
	var marks []ledgerview.InboxMark
	for _, d := range docs {
		marks = append(marks, ledgerview.InboxMark{ActorID: "me", DocID: d.UID.String(), SeenContentOID: d.Content.String(), At: 1})
	}
	rows := func(states ...ledgerview.FindingState) *ledgerview.Rows {
		return &ledgerview.Rows{InboxMarks: marks, FindingStates: states}
	}
	st := func(fingerprint, state string, kind ledgerview.ActorKind, at int64) ledgerview.FindingState {
		return ledgerview.FindingState{
			Fingerprint: fingerprint, ActorKind: kind, ActorID: string(kind) + "-1", State: state, At: at, Attested: kind == ledgerview.Agent,
		}
	}

	setLedger(t, h, rows())
	got := attentionItems(t, h)
	want := []string{"finding:" + fp[claude], "finding:" + fp[guide]}
	slices.Sort(want)
	if keys := attentionKeys(got); !slices.Equal(keys, want) {
		t.Fatalf("keys = %v, want %v (the suppressed finding must not be listed)", keys, want)
	}
	ci, gi := got["finding:"+fp[claude]], got["finding:"+fp[guide]]
	if ci.Severity != engine.High || ci.Kind != attention.KindFinding || !ci.CreatedAt.Equal(asOf) || ci.IsCritical {
		t.Errorf("claude item = %+v", ci)
	}
	// Both findings were first seen at commit 1 (1 s after the epoch): 30 days old at as_of.
	rec := attention.Recency(storetest.Epoch.Add(time.Second).UnixMilli(), asOf.UnixMilli())
	if w := attention.Priority(attention.WeightHigh, 50, "agent_instructions", 1, rec); ci.Priority != w {
		t.Errorf("claude priority = %v, want %v", ci.Priority, w)
	}
	if w := attention.Priority(attention.WeightMedium, 80, "guide_setup", 1, rec); gi.Priority != w {
		t.Errorf("guide priority = %v, want %v", gi.Priority, w)
	}
	var p struct {
		FixPrompt string `json:"fix_prompt"`
		Path      string `json:"path"`
	}
	storetest.NoErr(t, json.Unmarshal([]byte(gi.Payload), &p), "payload")
	if p.FixPrompt != "Fix docs/a.md." || p.Path != "docs/guide.md" {
		t.Errorf("payload = %+v", p)
	}

	// A companion dismissal hides the guide finding; an agent row changes nothing.
	setLedger(t, h, rows(st(fp[guide], "dismissed", ledgerview.Companion, 10), st(fp[claude], "dismissed", ledgerview.Agent, 10)))
	got = attentionItems(t, h)
	if _, ok := got["finding:"+fp[guide]]; ok {
		t.Error("a companion dismissal did not hide the finding")
	}
	if _, ok := got["finding:"+fp[claude]]; !ok {
		t.Error("an agent dismissal hid a finding")
	}
	// A human row newer than the companion row reopens it.
	setLedger(t, h, rows(st(fp[guide], "dismissed", ledgerview.Companion, 10), st(fp[guide], "confirmed", ledgerview.Human, 20)))
	if _, ok := attentionItems(t, h)["finding:"+fp[guide]]; !ok {
		t.Error("a newer human row did not reopen the finding")
	}
}

func TestAttentionNewAndChangedDocsAndTies(t *testing.T) {
	asOf := storetest.Epoch.Add(10 * 24 * time.Hour)
	h := derivetest.New(t, derivetest.Options{AsOf: asOf})
	for _, n := range []int{2, 3} {
		c := storetest.IdxCommit(t, n, 0)
		h.SeedCommit(&c)
	}
	body := strings.Repeat("line\n", 20)
	docs := h.Seed(
		derivetest.DocSpec{Path: "docs/new.md", Intent: "guide_setup"},
		derivetest.DocSpec{Path: "docs/big.md", Intent: "guide_setup", Body: body, Commit: 3},
		derivetest.DocSpec{Path: "docs/small.md", Intent: "guide_setup", Body: body + "x\n", Commit: 3},
		derivetest.DocSpec{Path: "docs/gone.md", Intent: "guide_setup", Commit: 3},
		derivetest.DocSpec{Path: "docs/a.md", Intent: "guide_setup", Commit: 3},
		derivetest.DocSpec{Path: "docs/b.md", Intent: "guide_setup", Commit: 3},
	)
	byPath := map[string]derivetest.SeededDoc{}
	for _, d := range docs {
		byPath[d.Path.String()] = d
	}
	// The seen content of big and small: an older revision (commit 2) with another content, and the newer
	// revision (commit 3, the seeded one) carrying the line counts.
	older := func(path string, adapter string) core.ContentOID {
		cur, err := h.Contents.Content(t.Context(), byPath[path].Content)
		storetest.NoErr(t, err, "Content")
		old := cur
		old.OID = attentionOID(t, "old:"+path+adapter)
		old.NormalizedSHA256 = old.OID.String() + old.OID.String()[:24]
		old.AdapterID = adapter
		storetest.NoErr(t, h.Contents.Update(t.Context(), func(tx store.ContentTx) error { return tx.PutContent(&old) }), "PutContent old")
		i := func(v int) *int { return &v }
		uid := byPath[path].UID
		storetest.NoErr(t, h.Documents.Update(t.Context(), func(tx store.DocumentTx) error {
			return tx.PutRevisions(slices.Values([]store.RevisionRecord{
				{Doc: uid, Commit: storetest.IdxOID(t, 2), Path: byPath[path].Path, Change: store.RevisionModified, Content: old.OID},
				{
					Doc: uid, Commit: storetest.IdxOID(t, 3), Path: byPath[path].Path, Change: store.RevisionModified,
					Content: byPath[path].Content, PrevContent: old.OID, LinesAdded: i(map[string]int{"docs/big.md": 4, "docs/small.md": 1}[path]),
					LinesDeleted: i(0), SectionsAdded: i(0), SectionsRemoved: i(0), ClaimsChanged: i(0),
				},
			}))
		}), "PutRevisions")
		return old.OID
	}
	bigSeen := older("docs/big.md", "markdown")
	smallSeen := older("docs/small.md", "markdown")
	gone := attentionOID(t, "gone")
	mark := func(d derivetest.SeededDoc, seen core.ContentOID) ledgerview.InboxMark {
		return ledgerview.InboxMark{ActorID: "me", DocID: d.UID.String(), SeenContentOID: seen.String(), At: 1}
	}
	setLedger(t, h, &ledgerview.Rows{InboxMarks: []ledgerview.InboxMark{
		mark(byPath["docs/big.md"], bigSeen), mark(byPath["docs/small.md"], smallSeen),
		mark(byPath["docs/gone.md"], gone), // not in the history: unmeasurable, significant
		mark(byPath["docs/a.md"], byPath["docs/a.md"].Content), mark(byPath["docs/b.md"], byPath["docs/b.md"].Content),
	}})
	tie := reattach.Tie{
		Alias: "b_old", Method: reattach.Method("exact"),
		Candidates: []string{byPath["docs/a.md"].UID.String(), byPath["docs/b.md"].UID.String()},
	}
	got := attentionItems(t, h, tie)

	key := func(prefix, path string) string {
		return prefix + ":" + byPath[path].UID.String() + "@" + byPath[path].Content.String()
	}
	want := []string{
		key("newdoc", "docs/new.md"), key("change", "docs/big.md"), key("change", "docs/gone.md"), "reattach:b_old",
	}
	slices.Sort(want)
	if keys := attentionKeys(got); !slices.Equal(keys, want) {
		t.Fatalf("keys = %v\nwant   %v", keys, want)
	}
	if it := got["reattach:b_old"]; it.Kind != attention.KindReattach || it.Payload == "" {
		t.Errorf("tie item = %+v", it)
	}
	var p struct {
		Reasons    []string `json:"reasons"`
		LinesAdded int      `json:"lines_added"`
		TotalLines int      `json:"total_lines"`
	}
	storetest.NoErr(t, json.Unmarshal([]byte(got[key("change", "docs/big.md")].Payload), &p), "payload")
	if !slices.Equal(p.Reasons, []string{"lines"}) || p.LinesAdded != 4 || p.TotalLines != 21 {
		t.Errorf("big payload = %+v", p)
	}

	// An intent change counts: the seen content was an agent instruction file, the current one is not.
	agentSeen := older("docs/a.md", "agent-instructions")
	setLedger(t, h, &ledgerview.Rows{InboxMarks: []ledgerview.InboxMark{mark(byPath["docs/a.md"], agentSeen)}})
	got = attentionItems(t, h)
	it, ok := got[key("change", "docs/a.md")]
	if !ok {
		t.Fatalf("an intent change is not listed: %v", attentionKeys(got))
	}
	storetest.NoErr(t, json.Unmarshal([]byte(it.Payload), &p), "payload")
	if !slices.Equal(p.Reasons, []string{"intent"}) {
		t.Errorf("reasons = %v", p.Reasons)
	}
}

func attentionOID(t *testing.T, name string) core.ContentOID {
	t.Helper()
	sum := sha256.Sum256([]byte(name))
	oid, err := core.ParseContentOID(hex.EncodeToString(sum[:])[:40])
	storetest.NoErr(t, err, "ContentOID")
	return oid
}
