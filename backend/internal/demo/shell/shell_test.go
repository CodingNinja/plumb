package shell

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

type validator interface{ Validate() error }

// rig is a demo host with the shell area, called straight through the host's wrapped handlers.
type rig struct {
	t    *testing.T
	h    *host.Host
	area *Area
	w    *world.World
	ops  map[string]gen.Handler[*gen.Principal]
	keys int
}

func newRig(t *testing.T, cfg *host.Config) *rig {
	t.Helper()
	a := &Area{}
	h := hosttest.Host(t, cfg, a)
	return &rig{t: t, h: h, area: a, w: h.World(), ops: h.Ops()}
}

func (r *rig) writeMeta() map[string]any {
	r.keys++
	return map[string]any{"idempotency_key": fmt.Sprintf("k-%d", r.keys)}
}

// call runs method with params (a map) and decodes the result into out; Validate must pass.
func (r *rig) call(method string, params map[string]any, out any) error {
	r.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		r.t.Fatal(err)
	}
	h, ok := r.ops[method]
	if !ok {
		r.t.Fatalf("%s is not bound", method)
	}
	res, err := h(context.Background(), &gen.Principal{SubjectID: "user:local", Kind: gen.PrincipalKindUser}, func(into any) error {
		return json.Unmarshal(raw, into)
	})
	if err != nil {
		return err
	}
	if v, ok := res.(validator); ok {
		if err := v.Validate(); err != nil {
			r.t.Fatalf("%s result invalid: %v", method, err)
		}
	}
	b, err := json.Marshal(res)
	if err != nil {
		r.t.Fatal(err)
	}
	return json.Unmarshal(b, out)
}

func (r *rig) must(method string, params map[string]any, out any) {
	r.t.Helper()
	if err := r.call(method, params, out); err != nil {
		r.t.Fatalf("%s: %v", method, err)
	}
}

func (r *rig) write(method string, params map[string]any, out any) {
	r.t.Helper()
	params["_meta"] = r.writeMeta()
	r.must(method, params, out)
}

func code(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) || rpc.Data == nil {
		return ""
	}
	return rpc.Data.PlumbCode
}

func TestReposListEveryHealth(t *testing.T) {
	r := newRig(t, &host.Config{})
	var list gen.ReposListResult
	r.must(gen.MethodReposList, map[string]any{}, &list)
	seen := map[gen.RepoHealth]bool{}
	states := map[gen.RepoState]bool{}
	for _, row := range list.Repos {
		seen[row.Health] = true
		states[row.State] = true
	}
	for _, h := range []gen.RepoHealth{gen.RepoHealthCalm, gen.RepoHealthNeedsYou, gen.RepoHealthDrifting, gen.RepoHealthLostAccess} {
		if !seen[h] {
			t.Errorf("no repo with health %s: %v", h, seen)
		}
	}
	for _, s := range []gen.RepoState{gen.RepoStateReady, gen.RepoStateIndexing, gen.RepoStateMissing, gen.RepoStateEmpty} {
		if !states[s] {
			t.Errorf("no repo with state %s: %v", s, states)
		}
	}
}

func (r *rig) repoByName(name string) *world.Repo {
	r.t.Helper()
	repo, ok := r.w.RepoByName(name)
	if !ok {
		r.t.Fatalf("no repo %s", name)
	}
	return repo
}

// pages follows next_cursor of a list call until the end.
func pages[T any](t *testing.T, r *rig, method string, params map[string]any, page func(*T) (items int, next string)) (n, count int) {
	t.Helper()
	cursor := ""
	for {
		p := map[string]any{}
		maps.Copy(p, params)
		if cursor != "" {
			p["cursor"] = cursor
		}
		var res T
		r.must(method, p, &res)
		items, next := page(&res)
		n++
		count += items
		if next == "" {
			return n, count
		}
		if n > 100 {
			t.Fatalf("%s: paging does not end", method)
		}
		cursor = next
	}
}

func TestEveryReadForEveryRepo(t *testing.T) {
	r := newRig(t, &host.Config{})
	for i := range r.w.Repos {
		repo := &r.w.Repos[i]
		t.Run(repo.Name, func(t *testing.T) {
			r.t = t
			scope := map[string]any{"repo_id": repo.ID, "kind": "default", "name": repo.DefaultBranch}
			var sum gen.ReposSummary
			r.must(gen.MethodReposSummary, map[string]any{"scope": scope}, &sum)
			var td gen.TodaySummary
			r.must(gen.MethodTodayGet, map[string]any{"repo_id": repo.ID}, &td)
			for _, sec := range []string{"needs_you", "later", "resolved"} {
				pages(t, r, gen.MethodTodayList, map[string]any{"repo_id": repo.ID, "section": sec, "limit": 7},
					func(res *gen.TodayListResult) (int, string) { return len(res.Items), res.NextCursor })
			}
			pages(t, r, gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 50},
				func(res *gen.FindingsListResult) (int, string) { return len(res.Findings), res.NextCursor })
			var sc gen.ScopesListResult
			err := r.call(gen.MethodScopesList, map[string]any{"repo_id": repo.ID}, &sc)
			switch {
			case repo.Access == world.AccessLost:
				if code(err) != gen.PlumbCodeRepoMissing {
					t.Fatalf("scopes.list on a lost repo: %v, want repo_missing", err)
				}
			case err != nil:
				t.Fatal(err)
			}
		})
	}
	r.t = t
	var all gen.TodaySummary
	r.must(gen.MethodTodayGet, map[string]any{}, &all)
	if all.NeedsYouCount == 0 || all.Ai.Available {
		t.Errorf("all repos today: needs %d, ai available %v (the world turns AI off for the all-repositories view)", all.NeedsYouCount, all.Ai.Available)
	}
}

func TestEveryItemKindAppears(t *testing.T) {
	r := newRig(t, &host.Config{})
	kinds := map[gen.TodayItemKind]bool{}
	for _, sec := range []string{"needs_you", "later", "resolved"} {
		pages(t, r, gen.MethodTodayList, map[string]any{"section": sec, "limit": 200},
			func(res *gen.TodayListResult) (int, string) {
				for i := range res.Items {
					kinds[res.Items[i].Kind] = true
					if res.Items[i].Kind == gen.TodayItemKindSessionReceipt && res.Items[i].Receipt == nil {
						t.Errorf("session receipt %s has no receipt", res.Items[i].ItemID)
					}
				}
				return len(res.Items), res.NextCursor
			})
	}
	for _, k := range []gen.TodayItemKind{
		gen.TodayItemKindSessionReceipt, gen.TodayItemKindNewDocument, gen.TodayItemKindSignificantChange, gen.TodayItemKindFinding,
		gen.TodayItemKindConflict, gen.TodayItemKindProposal, gen.TodayItemKindFlaggedFromPhone, gen.TodayItemKindConfirmFromPhone,
		gen.TodayItemKindDejaVu, gen.TodayItemKindInstructionConflict, gen.TodayItemKindRefutationRederived,
	} {
		if !kinds[k] {
			t.Errorf("no Today item of kind %s", k)
		}
	}
}

func TestFindingsPagingVisitsEachOnce(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	scope := map[string]any{"repo_id": tell.ID, "kind": "default"}
	seen := map[string]bool{}
	n, count := pages(t, r, gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 50, "states": []string{"confirmed", "suspected", "historical", "intentional_exception", "dismissed", "verified_correct", "resolved", "suppressed"}},
		func(res *gen.FindingsListResult) (int, string) {
			for i := range res.Findings {
				if seen[res.Findings[i].FindingID] {
					t.Errorf("finding %s on two pages", res.Findings[i].FindingID)
				}
				seen[res.Findings[i].FindingID] = true
			}
			return len(res.Findings), res.NextCursor
		})
	want := 0
	for i := range r.w.Findings {
		if r.w.Findings[i].RepoID == tell.ID {
			want++
		}
	}
	if count != want || n < 5 {
		t.Fatalf("telltale findings: %d on %d pages, want %d on at least 5", count, n, want)
	}
	// Judging between two pages neither skips nor repeats a finding.
	var first gen.FindingsListResult
	r.must(gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 50, "states": []string{"suspected", "confirmed"}}, &first)
	var res gen.JudgmentResult
	r.write(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{first.Findings[0].FindingID}, "state": "dismissed", "extent": "item"}, &res)
	var second gen.FindingsListResult
	r.must(gen.MethodFindingsList, map[string]any{"scope": scope, "limit": 50, "cursor": first.NextCursor, "states": []string{"suspected", "confirmed"}}, &second)
	if len(second.Findings) == 0 || second.Findings[0].FindingID == first.Findings[0].FindingID {
		t.Fatalf("second page after a judgment starts with %v", second.Findings[0].FindingID)
	}
}

func TestFindingsGetEveryFinding(t *testing.T) {
	r := newRig(t, &host.Config{})
	for i := range r.w.Findings {
		f := &r.w.Findings[i]
		var d gen.FindingDetail
		r.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.ID}, &d)
		if d.FixPrompt == "" || len(d.Peeks) == 0 || d.Derivation.Basis == "" || d.EvidenceHash != f.EvidenceHash {
			t.Fatalf("finding %s: detail incomplete: %+v", f.ID, d)
		}
		if f.AI != nil && d.Hypothesis == nil {
			t.Fatalf("finding %s: the AI line is missing", f.ID)
		}
	}
	if err := r.call(gen.MethodFindingsGet, map[string]any{"finding_id": "f_nope"}, &gen.FindingDetail{}); code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("unknown finding: %v", err)
	}
}

// listIDs is the ordered ids of every visible needs-you item of the repo.
func listIDs(t *testing.T, r *rig, repoID string) []string {
	t.Helper()
	var ids []string
	pages(t, r, gen.MethodTodayList, map[string]any{"repo_id": repoID, "section": "needs_you", "limit": 5},
		func(res *gen.TodayListResult) (int, string) {
			for i := range res.Items {
				ids = append(ids, res.Items[i].ItemID)
			}
			return len(res.Items), res.NextCursor
		})
	return ids
}

func TestTriageThenUndoRestoresTheList(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	before := listIDs(t, r, tell.ID)
	var findingItems []gen.TodayItem
	var page gen.TodayListResult
	r.must(gen.MethodTodayList, map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 200}, &page)
	for _, it := range page.Items {
		if it.FindingID != "" {
			findingItems = append(findingItems, it)
		}
	}
	if len(findingItems) < 5 {
		t.Fatalf("only %d finding items", len(findingItems))
	}
	var judgments []string
	for i := range 5 {
		var res gen.JudgmentResult
		r.write(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{findingItems[i].FindingID}, "state": []string{"confirmed", "verified_correct", "historical", "intentional_exception", "dismissed"}[i], "extent": "item"}, &res)
		judgments = append(judgments, res.JudgmentID)
	}
	var td gen.TodaySummary
	r.must(gen.MethodTodayGet, map[string]any{"repo_id": tell.ID}, &td)
	if got, want := int(td.NeedsYouCount), len(before)-5; got != want {
		t.Fatalf("needs you after 5 judgments = %d, want %d", got, want)
	}
	var row gen.ReposListResult
	r.must(gen.MethodReposList, map[string]any{}, &row)
	if int(row.Repos[0].NeedsYouCount) != len(before)-5 {
		t.Fatalf("repo row needs_you_count = %d", row.Repos[0].NeedsYouCount)
	}
	for _, id := range slices.Backward(judgments) {
		var res gen.JudgmentResult
		r.write(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": id}, &res)
	}
	after := listIDs(t, r, tell.ID)
	if fmt.Sprint(before) != fmt.Sprint(after) {
		t.Fatalf("list after undo differs:\nbefore %v\nafter  %v", before, after)
	}
	var fd gen.FindingDetail
	r.must(gen.MethodFindingsGet, map[string]any{"finding_id": findingItems[0].FindingID}, &fd)
	if string(fd.Finding.State) != r.w.Findings[r.a().findings[findingItems[0].FindingID]].State {
		t.Fatalf("finding state after undo = %s", fd.Finding.State)
	}
	// A second undo of the same judgment is a conflict, an unknown one is not_found.
	if err := r.call(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": judgments[0], "_meta": r.writeMeta()}, &gen.JudgmentResult{}); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("second undo: %v", err)
	}
	if err := r.call(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": "jdg_nope", "_meta": r.writeMeta()}, &gen.JudgmentResult{}); code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("unknown undo: %v", err)
	}
}

// a is the area instance of the rig's host.
func (r *rig) a() *Area { return r.area }

func TestSetStateExtentsAndErrors(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	var page gen.TodayListResult
	r.must(gen.MethodTodayList, map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 200}, &page)
	var target *gen.TodayItem
	for i := range page.Items {
		if page.Items[i].FindingID != "" && page.Items[i].Kind == gen.TodayItemKindFinding {
			target = &page.Items[i]
			break
		}
	}
	f := &r.w.Findings[r.area.findings[target.FindingID]]

	// A stale evidence hash is a conflict and changes nothing.
	err := r.call(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{f.ID}, "state": "dismissed", "extent": "item",
		"expected_evidence_hash": map[string]string{f.ID: "stale"}, "_meta": r.writeMeta(),
	}, &gen.JudgmentResult{})
	if code(err) != gen.PlumbCodeConflict {
		t.Fatalf("stale hash: %v", err)
	}
	if err := r.call(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{"f_nope"}, "state": "dismissed", "extent": "item", "_meta": r.writeMeta()}, &gen.JudgmentResult{}); code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("unknown finding: %v", err)
	}
	if got := listIDs(t, r, tell.ID); len(got) != len(page.Items) {
		t.Fatalf("a refused judgment changed the list")
	}

	// docs_like_this suppresses the other open findings of the same rule.
	var res gen.JudgmentResult
	var counts gen.FindingsListResult
	r.must(gen.MethodFindingsList, map[string]any{"scope": map[string]any{"repo_id": tell.ID, "kind": "default"}, "limit": 1}, &counts)
	base := counts.Counts
	r.write(gen.MethodFindingsSetState, map[string]any{
		"finding_ids": []string{f.ID}, "state": "intentional_exception", "reason": "kept on purpose",
		"extent": "docs_like_this", "expected_evidence_hash": map[string]string{f.ID: f.EvidenceHash},
	}, &res)
	suppressed := 0
	for _, ap := range res.Applied {
		if ap.State == gen.FindingStateSuppressed {
			suppressed++
		}
	}
	var open int
	for i := range r.w.Findings {
		o := &r.w.Findings[i]
		if o.RepoID == f.RepoID && o.Rule == f.Rule && o.ID != f.ID && (o.State == world.StateSuspected || o.State == world.StateConfirmed) {
			open++
		}
	}
	if suppressed != open {
		t.Fatalf("suppressed %d findings, want the %d other open findings of %s", suppressed, open, f.Rule)
	}
	var d gen.FindingDetail
	r.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.ID}, &d)
	if d.Finding.State != gen.FindingStateIntentionalException || d.Finding.StateReason != "kept on purpose" || d.Finding.StateActor != gen.StateActorHuman {
		t.Fatalf("judged finding: %+v", d.Finding)
	}
	r.must(gen.MethodFindingsList, map[string]any{"scope": map[string]any{"repo_id": tell.ID, "kind": "default"}, "limit": 1}, &counts)
	if int(counts.Counts.Suppressed) != int(base.Suppressed)+suppressed {
		t.Fatalf("suppressed count %d, want %d", counts.Counts.Suppressed, int(base.Suppressed)+suppressed)
	}
	r.write(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": res.JudgmentID}, &gen.JudgmentResult{})
	r.must(gen.MethodFindingsList, map[string]any{"scope": map[string]any{"repo_id": tell.ID, "kind": "default"}, "limit": 1}, &counts)
	if !reflect.DeepEqual(counts.Counts, base) {
		t.Fatalf("undo left counts %+v, want %+v", counts.Counts, base)
	}

	// S on a confirmed finding returns it to suspected and keeps its item.
	r.write(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{f.ID}, "state": "confirmed", "extent": "item"}, &res)
	r.write(gen.MethodFindingsSetState, map[string]any{"finding_ids": []string{f.ID}, "state": "suspected", "extent": "item"}, &res)
	r.must(gen.MethodFindingsGet, map[string]any{"finding_id": f.ID}, &d)
	if d.Finding.State != gen.FindingStateSuspected {
		t.Fatalf("after S: %s", d.Finding.State)
	}
}

func TestBatchOf200(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	var ids []string
	for i := range r.w.Findings {
		if f := &r.w.Findings[i]; f.RepoID == tell.ID && len(ids) < 200 {
			ids = append(ids, f.ID)
		}
	}
	var res gen.JudgmentResult
	r.write(gen.MethodFindingsSetState, map[string]any{"finding_ids": ids, "state": "dismissed", "extent": "item"}, &res)
	if len(res.Applied) < 200 {
		t.Fatalf("applied %d", len(res.Applied))
	}
	r.write(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": res.JudgmentID}, &gen.JudgmentResult{})
}

func TestWritesAreIdempotentByKey(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	var page gen.TodayListResult
	r.must(gen.MethodTodayList, map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 200}, &page)
	var fid string
	for i := range page.Items {
		if page.Items[i].FindingID != "" {
			fid = page.Items[i].FindingID
			break
		}
	}
	params := func() map[string]any {
		return map[string]any{"finding_ids": []string{fid}, "state": "dismissed", "extent": "item", "_meta": map[string]any{"idempotency_key": "same-key"}}
	}
	var first, second gen.JudgmentResult
	r.must(gen.MethodFindingsSetState, params(), &first)
	r.must(gen.MethodFindingsSetState, params(), &second)
	if first.JudgmentID != second.JudgmentID || fmt.Sprint(first) != fmt.Sprint(second) {
		t.Fatalf("a repeated key gave %v then %v", first, second)
	}
	var td gen.TodaySummary
	r.must(gen.MethodTodayGet, map[string]any{"repo_id": tell.ID}, &td)
	if int(td.NeedsYouCount) != len(page.Items)-1 {
		t.Fatalf("applied twice: needs you %d, want %d", td.NeedsYouCount, len(page.Items)-1)
	}
	// The same key for other params is a conflict.
	p := params()
	p["state"] = "historical"
	if err := r.call(gen.MethodFindingsSetState, p, &gen.JudgmentResult{}); code(err) != gen.PlumbCodeConflict {
		t.Fatalf("reused key: %v", err)
	}
}

func TestAckAndAnnotate(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	var page gen.TodayListResult
	r.must(gen.MethodTodayList, map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 200}, &page)
	by := map[gen.TodayItemKind]gen.TodayItem{}
	for _, it := range page.Items {
		by[it.Kind] = it
	}
	var res gen.JudgmentResult
	// session_reviewed only for receipts.
	if err := r.call(gen.MethodTodayAck, map[string]any{"item_ids": []string{by[gen.TodayItemKindProposal].ItemID}, "mode": "session_reviewed", "_meta": r.writeMeta()}, &res); code(err) != gen.PlumbCodeInvalidParams {
		t.Fatalf("session_reviewed on a proposal: %v", err)
	}
	r.write(gen.MethodTodayAck, map[string]any{"item_ids": []string{by[gen.TodayItemKindSessionReceipt].ItemID}, "mode": "session_reviewed"}, &res)
	r.write(gen.MethodTodayAck, map[string]any{"item_ids": []string{by[gen.TodayItemKindProposal].ItemID}, "mode": "snooze"}, &gen.JudgmentResult{})
	r.write(gen.MethodTodayAck, map[string]any{"item_ids": []string{by[gen.TodayItemKindDejaVu].ItemID}, "mode": "done"}, &gen.JudgmentResult{})
	if got := len(listIDs(t, r, tell.ID)); got != len(page.Items)-3 {
		t.Fatalf("after three acks %d items remain of %d", got, len(page.Items))
	}
	r.write(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": res.JudgmentID}, &gen.JudgmentResult{})
	if got := len(listIDs(t, r, tell.ID)); got != len(page.Items)-2 {
		t.Fatalf("undo of one ack: %d items", got)
	}

	nd := by[gen.TodayItemKindNewDocument]
	for _, params := range []map[string]any{
		{"doc_uid": nd.Subject.DocUID, "action": "keep_classification", "item_id": nd.ItemID},
		{"doc_uid": nd.Subject.DocUID, "action": "mark_authority", "authority": "working_notes"},
		{"doc_uid": nd.Subject.DocUID, "action": "mark_superseded_by", "superseded_by": by[gen.TodayItemKindProposal].Subject.DocUID},
		{"doc_uid": nd.Subject.DocUID, "action": "archive_candidate"},
		{"doc_uid": nd.Subject.DocUID, "action": "mark_lifecycle", "lifecycle": "archived"},
	} {
		r.write(gen.MethodDocumentsAnnotate, params, &gen.JudgmentResult{})
	}
	d, _ := r.w.Doc(nd.Subject.DocUID)
	if err := r.area.docDetail(d).Validate(); err != nil {
		t.Fatalf("annotated document detail: %v", err)
	}
	if err := r.call(gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": "d_nope", "action": "keep_classification", "_meta": r.writeMeta()}, &res); code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("unknown doc: %v", err)
	}
	if err := r.call(gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": d.ID, "action": "mark_authority", "_meta": r.writeMeta()}, &res); err == nil {
		t.Fatal("mark_authority without authority was accepted")
	}
}

func TestWatchingReconcileAndReset(t *testing.T) {
	r := newRig(t, &host.Config{})
	tell := r.repoByName("telltale")
	edge := r.repoByName("edge-proxy")
	health := func(id string) gen.RepoHealth {
		var list gen.ReposListResult
		r.must(gen.MethodReposList, map[string]any{}, &list)
		for _, row := range list.Repos {
			if row.RepoID == id {
				return row.Health
			}
		}
		return ""
	}
	var w gen.WatchingResult
	r.write(gen.MethodReposSetWatching, map[string]any{"repo_id": tell.ID, "paused": true}, &w)
	if health(tell.ID) != gen.RepoHealthPaused || !w.Paused {
		t.Fatalf("health after pause = %s", health(tell.ID))
	}
	r.write(gen.MethodReposSetWatching, map[string]any{"repo_id": tell.ID, "paused": false}, &w)
	if health(tell.ID) != gen.RepoHealthNeedsYou {
		t.Fatalf("health after resume = %s", health(tell.ID))
	}
	r.write(gen.MethodReposSetWatching, map[string]any{"paused": true}, &w)
	if health(tell.ID) != gen.RepoHealthPaused || len(w.RepoIds) != 4 {
		t.Fatalf("pause all: %s %v", health(tell.ID), w.RepoIds)
	}
	r.write(gen.MethodReposSetWatching, map[string]any{"paused": false}, &w)

	var job gen.ReconcileResult
	r.write(gen.MethodReposReconcile, map[string]any{"repo_id": tell.ID}, &job)
	if job.JobID == "" || r.area.st.runs[tell.ID] == nil {
		t.Fatalf("reconcile: job %q, runs %v", job.JobID, r.area.st.runs)
	}
	if err := r.call(gen.MethodReposReconcile, map[string]any{"repo_id": edge.ID, "_meta": r.writeMeta()}, &job); code(err) != gen.PlumbCodeRepoMissing {
		t.Fatalf("reconcile on a lost repo: %v", err)
	}
	if err := r.call(gen.MethodReposReconcile, map[string]any{"repo_id": "r_nope", "_meta": r.writeMeta()}, &job); code(err) != gen.PlumbCodeNotFound {
		t.Fatalf("reconcile on an unknown repo: %v", err)
	}

	before := listIDs(t, r, tell.ID)
	var page gen.TodayListResult
	r.must(gen.MethodTodayList, map[string]any{"repo_id": tell.ID, "section": "needs_you", "limit": 3}, &page)
	r.write(gen.MethodTodayAck, map[string]any{"item_ids": []string{page.Items[0].ItemID}, "mode": "done"}, &gen.JudgmentResult{})
	r.write(gen.MethodReposSetWatching, map[string]any{"repo_id": tell.ID, "paused": true}, &w)
	var rs gen.DemoResetResult
	r.write(gen.MethodDemoReset, map[string]any{}, &rs)
	if !rs.AsOf.Equal(r.w.Manifest.AsOf) {
		t.Fatalf("reset as_of %v", rs.AsOf)
	}
	if got := listIDs(t, r, tell.ID); fmt.Sprint(got) != fmt.Sprint(before) || health(tell.ID) != gen.RepoHealthNeedsYou || r.area.st.runs[tell.ID] != nil {
		t.Fatalf("reset left the state changed: %d items, health %s", len(got), health(tell.ID))
	}
}

func TestHeadlineTemplates(t *testing.T) {
	for _, c := range []struct {
		needs, drifting int
		want            string
		tmpl            gen.HeadlineTemplate
	}{
		{0, 0, "Nothing needs you today.", gen.HeadlineTemplateAllQuiet},
		{1, 0, "1 thing needs your judgment.", gen.HeadlineTemplateMostlyInPlumb},
		{13, 0, "13 things need your judgment.", gen.HeadlineTemplateMostlyInPlumb},
		{4, 1, "1 key document mentions code that was deleted.", gen.HeadlineTemplateDrifting},
		{4, 3, "3 key documents mention code that was deleted.", gen.HeadlineTemplateDrifting},
	} {
		if got := headline(c.needs, c.drifting); got.Text != c.want || got.Template != c.tmpl {
			t.Errorf("headline(%d, %d) = %q (%s), want %q", c.needs, c.drifting, got.Text, got.Template, c.want)
		}
	}
	r := newRig(t, &host.Config{})
	helm := r.repoByName("helm-ios")
	var td gen.TodaySummary
	r.must(gen.MethodTodayGet, map[string]any{"repo_id": helm.ID}, &td)
	if td.Headline.Template != gen.HeadlineTemplateDrifting || len(td.QuietStart) != 1 || td.QuietStart[0].HeldCount != 58 || td.QuietStart[0].Day != 2 {
		t.Fatalf("helm-ios today: %+v quiet %+v", td.Headline, td.QuietStart)
	}
	empty := r.repoByName("empty-notes")
	r.must(gen.MethodTodayGet, map[string]any{"repo_id": empty.ID}, &td)
	if td.Headline.Text != "Nothing needs you today." || td.Overview == nil {
		t.Fatalf("empty repo today: %+v", td)
	}
}

func TestSinceYouWereAway(t *testing.T) {
	cfg := host.Config{}
	cfg.Start = hostWorld(t).Manifest.AsOf.Add(5*24*time.Hour + time.Hour)
	r := newRig(t, &cfg)
	var td gen.TodaySummary
	r.must(gen.MethodTodayGet, map[string]any{}, &td)
	if td.Headline.Template != gen.HeadlineTemplateSinceAway || td.Headline.Text != "Since you were away (5 days)" || td.SinceAway == nil || td.SinceAway.Days != 5 {
		t.Fatalf("since away: %+v / %+v", td.Headline, td.SinceAway)
	}
}

func hostWorld(t *testing.T) *world.World { return hosttest.World(t) }

// timerRig is an area on a host whose timer runs (inside a synctest bubble).
func timerRig(t *testing.T, events time.Duration) (*Area, context.CancelFunc) {
	t.Helper()
	a := &Area{}
	h := hosttest.Host(t, &host.Config{Events: events}, a)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { defer close(done); h.Run(ctx) }()
	return a, func() { cancel(); <-done }
}

func TestTimerScript(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, stop := timerRig(t, 2*time.Second)
		defer stop()
		a.mu.Lock()
		live := a.st.live["a_5527006e6039"]
		if live == nil || !live.Live || live.DocsTouched != 3 {
			t.Fatalf("initial live session %+v", live)
		}
		a.mu.Unlock()
		time.Sleep(7 * time.Second) // three steps: index and session start moving
		synctest.Wait()
		a.mu.Lock()
		if a.st.runs["r_743d614118b3"].done != 40 {
			t.Errorf("helm-ios index at %d/44 after 3 steps, want 40", a.st.runs["r_743d614118b3"].done)
		}
		if live.DocsTouched != 4 {
			t.Errorf("docs touched %d after step 3, want 4", live.DocsTouched)
		}
		a.mu.Unlock()
		time.Sleep(11 * time.Second) // step 9: ended at 8, idle after the index finished
		synctest.Wait()
		a.mu.Lock()
		defer a.mu.Unlock()
		if live.Live || live.EndedAt.IsZero() {
			t.Errorf("the session did not end: %+v", live)
		}
		var receipt, liveItem *itemRec
		for i := range a.st.items {
			it := &a.st.items[i]
			switch {
			case it.ID == "i_c7effa22ac27":
				liveItem = it
			case it.SessionID == "a_5527006e6039" && it.Kind == world.ItemSessionReceipt && it.Section == world.SectionNeedsYou:
				receipt = it
			}
		}
		if receipt == nil || liveItem.Section != world.SectionResolved || liveItem.ResolvedBy != "auto" {
			t.Fatalf("receipt %v, live item %+v", receipt, liveItem)
		}
		if got := a.todayItem(receipt, true); got.Receipt == nil || got.Receipt.EndedAt.IsZero() {
			t.Fatalf("receipt of the ended session: %+v", got.Receipt)
		}
		// Steps 1-4 climbed 32, 36, 40, 44; step 5 sent index.idle; after three resting steps the run starts again (step 8) and climbs at step 9.
		if run := a.st.runs["r_743d614118b3"]; run == nil || run.done != 4 || run.total != 44 {
			t.Errorf("index run at step 9 = %+v, want a new run that climbed once, to 4/44", run)
		}
		if m, _ := a.h.Meta("r_743d614118b3"); m.Generation != 2 {
			t.Errorf("a finished index run should bump the generation: %+v", m)
		}
	})
}

func TestNotificationCapsOverSevenDays(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		a, stop := timerRig(t, 30*time.Second)
		defer stop()
		time.Sleep(7*24*time.Hour + time.Minute)
		synctest.Wait()
		a.mu.Lock()
		defer a.mu.Unlock()
		l := &a.st.ledger
		type key struct{ day, repo string }
		overall := map[string]int{}
		perRepo := map[key]int{}
		digests := map[string]int{}
		last := map[key]time.Time{}
		cats := map[gen.NotificationCategory]bool{}
		asOf := a.w.Manifest.AsOf
		all := slices.Clone(l.posted)
		for i := range l.history {
			n := &l.history[i]
			all = append(all, a.posted(n, n.At))
		}
		slices.SortFunc(all, func(x, y gen.NotificationPosted) int { return x.PostedAt.Compare(y.PostedAt) })
		for _, n := range all {
			d := day(n.PostedAt)
			if n.Category == gen.NotificationCategoryDailySummary {
				digests[d]++
				continue
			}
			cats[n.Category] = true
			overall[d]++
			perRepo[key{d, n.RepoID}]++
			rule := key{n.RepoID, n.Title} // one title per rule in the demo
			if at, ok := last[rule]; ok && n.PostedAt.Sub(at) < time.Hour {
				t.Errorf("%s posted twice within an hour (%v, %v)", n.Title, at, n.PostedAt)
			}
			last[rule] = n.PostedAt
			if n.Interruption != gen.InterruptionPassive && n.Interruption != gen.InterruptionActive {
				t.Errorf("interruption %q", n.Interruption)
			}
			if n.Interruption == gen.InterruptionActive && n.Category != gen.NotificationCategorySourceOfTruthBroken {
				t.Errorf("only category 1 is active: %+v", n)
			}
			if n.RepoID == "r_743d614118b3" && n.PostedAt.Sub(asOf) < 6*dayLen && n.Category != gen.NotificationCategorySourceOfTruthBroken && n.PostedAt.After(asOf) {
				t.Errorf("quiet start repository got %s on %v", n.Category, n.PostedAt)
			}
			if err := n.Validate(); err != nil {
				t.Errorf("notification invalid: %v", err)
			}
		}
		for d, n := range overall {
			if n > capOverallDay {
				t.Errorf("%s: %d real-time notifications, cap %d", d, n, capOverallDay)
			}
		}
		for k, n := range perRepo {
			if n > capPerRepoDay {
				t.Errorf("%v: %d real-time notifications, cap %d", k, n, capPerRepoDay)
			}
		}
		for d, n := range digests {
			if n > 1 {
				t.Errorf("%s: %d digests", d, n)
			}
		}
		for _, c := range []gen.NotificationCategory{
			gen.NotificationCategoryDailySummary, gen.NotificationCategorySourceOfTruthBroken,
			gen.NotificationCategorySessionDocDebt, gen.NotificationCategoryDejaVu,
		} {
			if c == gen.NotificationCategoryDailySummary {
				if len(digests) < 7 {
					t.Errorf("digests on %d days, want one per simulated day", len(digests))
				}
				continue
			}
			if !cats[c] {
				t.Errorf("category %s never posted in 7 days", c)
			}
		}
		if len(overall) < 7 {
			t.Errorf("real-time notifications on %d days", len(overall))
		}
	})
}
