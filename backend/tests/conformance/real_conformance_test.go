package conformance

import (
	"context"
	"maps"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

func (r *realEnv) bound(method string) bool { _, ok := r.ops[method]; return ok }

// pageAll follows next_cursor from the first page (limit per page) and returns every item of key, failing when a
// cursor repeats or pages never end.
func (r *realEnv) pageAll(method string, params map[string]any, key string, limit int) []map[string]any {
	r.t.Helper()
	var all []map[string]any
	seen := map[string]bool{}
	cursor := ""
	for range 10000 {
		p := map[string]any{"limit": limit}
		maps.Copy(p, params)
		if cursor != "" {
			p["cursor"] = cursor
		}
		res := r.ok(method, p)
		items := asList(res[key])
		if len(items) > limit {
			r.t.Fatalf("%s: a page of %d items with limit %d", method, len(items), limit)
		}
		all = append(all, items...)
		if cursor = asStr(res, "next_cursor"); cursor == "" {
			return all
		}
		if seen[cursor] {
			r.t.Fatalf("%s: cursor %q came back", method, cursor)
		}
		seen[cursor] = true
	}
	r.t.Fatalf("%s: paging does not end", method)
	return nil
}

// TestRealConformanceShell replays the shape of the demo shell scripts (repos and scopes, Today, findings, the
// reconcile and watching writes, idempotent replay, an unknown repository) against the real service.
func TestRealConformanceShell(t *testing.T) { shellScript(t, openReal(t, false)) }

// TestPlainConformanceShell is the shell script over a plain folder.
func TestPlainConformanceShell(t *testing.T) { shellScript(t, openRealPlain(t)) }

func shellScript(t *testing.T, r *realEnv) {
	t.Helper()
	guardTree(t, r.env.Root)
	p := r.fixtureParams()

	// repos_and_scopes
	repos := asList(r.ok(gen.MethodReposList, map[string]any{})["repos"])
	ids := map[string]bool{}
	for _, row := range repos {
		if id := asStr(row, "repo_id"); ids[id] {
			t.Errorf("repos.list lists %s twice", id)
		} else {
			ids[id] = true
		}
	}
	if !ids[p.repo] {
		t.Errorf("repos.list lacks %s", p.repo)
	}
	if r.bound(gen.MethodScopesList) {
		scopes := asList(r.ok(gen.MethodScopesList, map[string]any{"repo_id": p.repo})["scopes"])
		if len(scopes) == 0 {
			t.Error("scopes.list is empty")
		}
		r.ok(gen.MethodScopesList, map[string]any{"repo_id": p.repo, "query": "zzz-no-such-scope"})
	}
	if r.bound(gen.MethodReposSummary) {
		r.ok(gen.MethodReposSummary, map[string]any{"scope": r.scope})
	}

	// today_get_and_list
	if r.bound(gen.MethodTodayGet) {
		r.ok(gen.MethodTodayGet, map[string]any{"repo_id": p.repo})
	}
	if r.bound(gen.MethodTodayList) {
		for _, sec := range []string{"needs_you", "later"} {
			seen := map[string]bool{}
			for _, it := range r.pageAll(gen.MethodTodayList, map[string]any{"repo_id": p.repo, "section": sec}, "items", 2) {
				if id := asStr(it, "item_id"); seen[id] {
					t.Errorf("today.list %s: item %s on two pages", sec, id)
				} else {
					seen[id] = true
				}
			}
		}
	}
	if r.bound(gen.MethodFindingsList) {
		seen := map[string]bool{}
		all := r.pageAll(gen.MethodFindingsList, map[string]any{"scope": r.scope}, "findings", 2)
		for _, f := range all {
			if id := asStr(f, "finding_id"); seen[id] {
				t.Errorf("findings.list: %s on two pages", id)
			} else {
				seen[id] = true
			}
		}
		if r.bound(gen.MethodFindingsGet) {
			if len(all) > 0 {
				r.ok(gen.MethodFindingsGet, map[string]any{"finding_id": asStr(all[0], "finding_id")})
			}
			r.wantCode(gen.MethodFindingsGet, map[string]any{"finding_id": "f_000000000000"}, gen.PlumbCodeNotFound, gen.PlumbCodeInvalidParams)
		}
	}

	// repo_missing: an unknown repository is not_found (or repo_missing), never a crash or an unknown code.
	for _, m := range []string{gen.MethodTodayGet, gen.MethodScopesList} {
		if r.bound(m) {
			r.wantCode(m, map[string]any{"repo_id": "r_unknown"}, gen.PlumbCodeNotFound, gen.PlumbCodeRepoMissing)
		}
	}
	if r.bound(gen.MethodReposSetWatching) {
		r.wantCode(gen.MethodReposSetWatching, map[string]any{"repo_id": "r_unknown", "paused": true, "_meta": p.meta()},
			gen.PlumbCodeNotFound, gen.PlumbCodeRepoMissing)
	}

	// reconcile and watching, then idempotent replay: the same key answers the same result.
	if r.bound(gen.MethodReposSetWatching) {
		for _, paused := range []bool{true, false} {
			params := map[string]any{"repo_id": p.repo, "paused": paused, "_meta": p.meta()}
			if r.live {
				r.ok(gen.MethodReposSetWatching, params)
			} else { // no watch backend: pausing has nothing to pause
				r.wantCode(gen.MethodReposSetWatching, params, gen.PlumbCodeUnavailable)
			}
		}
	}
	if r.bound(gen.MethodReposReconcile) {
		meta := p.meta()
		a := r.ok(gen.MethodReposReconcile, map[string]any{"repo_id": p.repo, "_meta": meta})
		b := r.ok(gen.MethodReposReconcile, map[string]any{"repo_id": p.repo, "_meta": meta})
		if asStr(a, "job_id") != asStr(b, "job_id") {
			t.Errorf("reconcile replay: job %q then %q", asStr(a, "job_id"), asStr(b, "job_id"))
		}
	}

	// triage writes (judgments): annotate then undo, when the judgment ops are bound.
	if r.bound(gen.MethodDocumentsAnnotate) && r.bound(gen.MethodJudgmentsUndo) {
		meta := p.meta()
		params := map[string]any{"doc_uid": p.doc, "action": "keep_classification", "intent": "readme", "_meta": meta}
		a := r.ok(gen.MethodDocumentsAnnotate, params)
		if asStr(a, "judgment_id") == "" {
			t.Fatalf("documents.annotate: no judgment_id in %v", a)
		}
		if b := r.ok(gen.MethodDocumentsAnnotate, params); asStr(b, "judgment_id") != asStr(a, "judgment_id") {
			t.Errorf("annotate replay answered a new judgment")
		}
		r.ok(gen.MethodJudgmentsUndo, map[string]any{"judgment_id": asStr(a, "judgment_id"), "_meta": p.meta()})
	}
}

// TestRealConformanceReader replays the shape of the demo reader recordings (documents.get, render, source pages,
// the document tabs, timeline, errors) against the real service.
func TestRealConformanceReader(t *testing.T) { readerScript(t, openReal(t, false)) }

// TestPlainConformanceReader is the reader script over a plain folder.
func TestPlainConformanceReader(t *testing.T) { readerScript(t, openRealPlain(t)) }

func readerScript(t *testing.T, r *realEnv) {
	t.Helper()
	guardTree(t, r.env.Root)
	p := r.fixtureParams()
	doc := map[string]any{"scope": r.scope, "doc_uid": p.doc}

	// documents_get: by uid and by path agree; an unknown uid is not_found; both or neither is invalid_params.
	byUID := r.ok(gen.MethodDocumentsGet, doc)
	byPath := r.ok(gen.MethodDocumentsGet, map[string]any{"scope": r.scope, "path": p.path})
	if asStr(byUID, "doc_uid") != p.doc || asStr(byPath, "doc_uid") != p.doc {
		t.Errorf("documents.get: uid %q and path %q name %q", asStr(byUID, "doc_uid"), asStr(byPath, "doc_uid"), p.doc)
	}
	r.wantCode(gen.MethodDocumentsGet, map[string]any{"scope": r.scope, "doc_uid": "d_000000000000"}, gen.PlumbCodeNotFound, gen.PlumbCodeInvalidParams)
	r.wantCode(gen.MethodDocumentsGet, map[string]any{"scope": r.scope}, gen.PlumbCodeInvalidParams)

	// documents.list: path order, every document once across pages, equal to the one-page list.
	all := r.pageAll(gen.MethodDocumentsList, map[string]any{"scope": r.scope}, "items", 3)
	if len(all) != len(p.docs) {
		t.Errorf("paged documents.list has %d rows, the large page %d", len(all), len(p.docs))
	}
	paths := make([]string, len(all))
	uids := map[string]bool{}
	for i, d := range all {
		paths[i] = asStr(d, "path")
		if uids[asStr(d, "doc_uid")] {
			t.Errorf("documents.list: %s twice", paths[i])
		}
		uids[asStr(d, "doc_uid")] = true
	}
	if !sort.StringsAreSorted(paths) {
		t.Errorf("documents.list is not in path order: %v", paths)
	}

	// render_pages: pages of 2 blocks cover total_blocks exactly; the first page carries frontmatter slot and anchors.
	blocks, total, cursor := 0, int64(-1), ""
	for range 10000 {
		params := map[string]any{"scope": r.scope, "doc_uid": p.doc, "limit": 2}
		if cursor != "" {
			params["cursor"] = cursor
		}
		res := r.ok(gen.MethodDocumentsRender, params)
		blocks += len(asList(res["blocks"]))
		if n, _ := res["total_blocks"].(float64); total >= 0 && int64(n) != total {
			t.Errorf("total_blocks changed from %d to %v between pages", total, n)
		} else {
			total = int64(n)
		}
		if cursor = asStr(res, "next_cursor"); cursor == "" {
			break
		}
	}
	if int64(blocks) != total {
		t.Errorf("render pages carry %d blocks, total_blocks says %d", blocks, total)
	}
	r.wantCode(gen.MethodDocumentsRender, map[string]any{"scope": r.scope, "doc_uid": p.doc, "cursor": "abc"}, gen.PlumbCodeInvalidParams)
	r.wantCode(gen.MethodDocumentsRender, map[string]any{"scope": r.scope, "doc_uid": p.doc, "content_oid": "0000000000000000000000000000000000000000"}, gen.PlumbCodeStaleSnapshot)

	// source_pages: lines are numbered consecutively across pages.
	last := int64(0)
	cursor = ""
	for range 10000 {
		params := map[string]any{"scope": r.scope, "doc_uid": p.doc, "limit": 3}
		if cursor != "" {
			params["cursor"] = cursor
		}
		res := r.ok(gen.MethodDocumentsSource, params)
		for _, l := range asList(res["lines"]) {
			n, _ := l["n"].(float64)
			if n == 0 {
				n, _ = l["line"].(float64)
			}
			if int64(n) != last+1 && n != 0 {
				t.Errorf("documents.source: line %v after %d", n, last)
			}
			last = int64(n)
		}
		if cursor = asStr(res, "next_cursor"); cursor == "" {
			break
		}
	}

	// The document's tabs, when bound: each answers a valid result (an unavailable tab is a catalogue error).
	for _, m := range []string{gen.MethodDocumentsOverlays, gen.MethodDocumentsHistory, gen.MethodDocumentsVerification, gen.MethodDocumentsImplementation} {
		if r.bound(m) {
			r.ok(m, doc)
		}
	}
	if r.bound(gen.MethodDocumentsConnections) {
		seen := map[string]bool{}
		edges := r.pageAll(gen.MethodDocumentsConnections, map[string]any{"scope": r.scope, "doc_uid": p.doc, "direction": "both"}, "edges", 1)
		for _, e := range edges {
			k := asStr(e, "edge_id") + "|" + asStr(e, "doc_uid") + "|" + asStr(e, "path") + "|" + asStr(e, "text")
			if seen[k] && asStr(e, "edge_id") != "" {
				t.Errorf("documents.connections: edge %s on two pages", k)
			}
			seen[k] = true
		}
	}
	if r.bound(gen.MethodDocumentsSectionDiff) {
		for _, base := range []string{"verified", "previous_commit"} {
			if _, code := r.call(gen.MethodDocumentsSectionDiff, map[string]any{"scope": r.scope, "doc_uid": p.doc, "base": base}); code != "" &&
				code != gen.PlumbCodeInvalidParams {
				t.Errorf("documents.sectionDiff base %s: %s", base, code)
			}
		}
	}
	if r.bound(gen.MethodTimelineList) {
		seen := map[string]bool{}
		for _, e := range r.pageAll(gen.MethodTimelineList, map[string]any{"scope": r.scope}, "entries", 2) {
			k := asStr(e, "commit") + "|" + asStr(e, "kind") + "|" + asStr(e, "at")
			if k != "||" && seen[k] {
				t.Errorf("timeline.list: entry %s on two pages", k)
			}
			seen[k] = true
		}
	}
	if r.bound(gen.MethodCodePeek) {
		if _, code := r.call(gen.MethodCodePeek, map[string]any{"scope": r.scope, "path": p.path}); code != "" {
			t.Errorf("code.peek %s: %s", p.path, code)
		}
		r.wantCode(gen.MethodCodePeek, map[string]any{"scope": r.scope, "path": "no/such/file.go"}, gen.PlumbCodeNotFound, gen.PlumbCodeInvalidParams)
	}
	if r.bound(gen.MethodClaimsGet) {
		r.wantCode(gen.MethodClaimsGet, map[string]any{"claim_id": "c_000000000000"}, gen.PlumbCodeNotFound, gen.PlumbCodeInvalidParams)
	}
}

// realAreas are the areas the demo coverage table covers and this suite runs against the real service.
var realAreas = []gen.Area{gen.AreaShell, gen.AreaReader}

// realTopicParams is the subscribe params of each shell and reader topic on the fixture.
func realTopicParams(p *realParams) map[gen.Topic]gen.TopicParams {
	scope := gen.Scope{RepoID: p.repo, Kind: gen.ScopeKindDefault}
	return map[gen.Topic]gen.TopicParams{
		gen.TopicRepos:           &gen.ReposTopicParams{},
		gen.TopicReposSummary:    &gen.ReposSummaryTopicParams{Scope: scope},
		gen.TopicIndexProgress:   &gen.IndexProgressTopicParams{},
		gen.TopicToday:           &gen.TodayTopicParams{RepoID: p.repo},
		gen.TopicAgentsActivity:  &gen.AgentsActivityTopicParams{},
		gen.TopicNotifications:   &gen.NotificationsTopicParams{},
		gen.TopicDocumentsDetail: &gen.DocumentDetailTopicParams{Scope: scope, DocUID: p.doc},
		gen.TopicDocumentsList:   &gen.DocumentsListTopicParams{Scope: scope},
		gen.TopicRepoChanges:     &gen.TimelineTopicParams{Scope: scope},
		gen.TopicSettingsChanged: &gen.SettingsTopicParams{},
		gen.TopicFindingsSettled: &gen.FindingsSettledTopicParams{RepoID: p.repo},
	}
}

// TestRealServesEveryBoundOp is the demo coverage table run against the real service: welcome ops[] equals the bound
// set; every shell and reader op that is bound answers a valid result (or, where the fixture has no id to give it, a
// catalogue error); every op that is not bound is absent from ops[] and answers method-not-found; every topic that is
// bound subscribes with a valid snapshot, every other one is refused with a catalogue error.
func TestRealServesEveryBoundOp(t *testing.T) { serveEveryBoundOp(t, openReal(t, false)) }

// TestPlainServesEveryBoundOp is the same table over a plain folder (no git): every op answers a valid result too.
func TestPlainServesEveryBoundOp(t *testing.T) { serveEveryBoundOp(t, openRealPlain(t)) }

func serveEveryBoundOp(t *testing.T, r *realEnv) {
	t.Helper()
	guardTree(t, r.env.Root)
	p := r.fixtureParams()
	s := r.serve()

	welcome := map[string]bool{}
	var ops []string
	for _, o := range asAnyStrings(s.Welcome["ops"]) {
		welcome[o] = true
		if !strings.HasPrefix(o, "session.") && !strings.HasPrefix(o, "system.") && !strings.HasPrefix(o, "account.") && o != "subscribe" && o != "unsubscribe" {
			ops = append(ops, o)
		}
	}
	var bound []string
	for m := range r.ops {
		bound = append(bound, m)
	}
	slices.Sort(ops)
	slices.Sort(bound)
	if !slices.Equal(ops, bound) {
		t.Errorf("welcome ops %v, bound ops %v", ops, bound)
	}

	// Judgment and Today prelude: the ids the writes below need, when the ops that make them are bound.
	judgment, item, finding := "", "", ""
	if r.bound(gen.MethodDocumentsAnnotate) {
		judgment = asStr(r.ok(gen.MethodDocumentsAnnotate, map[string]any{"doc_uid": p.doc, "action": "keep_classification", "intent": "readme", "_meta": p.meta()}), "judgment_id")
	}
	if r.bound(gen.MethodTodayList) {
		if items := asList(r.ok(gen.MethodTodayList, map[string]any{"repo_id": p.repo, "section": "needs_you", "limit": 50})["items"]); len(items) > 0 {
			item = asStr(items[0], "item_id")
		}
	}
	if r.bound(gen.MethodFindingsList) {
		if fs := asList(r.ok(gen.MethodFindingsList, map[string]any{"scope": r.scope, "limit": 50})["findings"]); len(fs) > 0 {
			finding = asStr(fs[0], "finding_id")
		}
	}
	orNone := func(id, none string) string {
		if id == "" {
			return none
		}
		return id
	}
	doc := map[string]any{"scope": r.scope, "doc_uid": p.doc}
	with := func(k string, v any) map[string]any {
		m := map[string]any{"scope": r.scope, "doc_uid": p.doc}
		m[k] = v
		return m
	}
	// table is the params of every shell and reader op. needsID marks an op whose params name an object the fixture
	// may not have (a finding, a Today item, a claim, a verification proposal): a catalogue error is a valid answer.
	type entry struct {
		params  map[string]any
		needsID bool
	}
	table := map[string]entry{
		gen.MethodReposList:               {params: map[string]any{}},
		gen.MethodReposSummary:            {params: map[string]any{"scope": r.scope}},
		gen.MethodReposReconcile:          {params: map[string]any{"repo_id": p.repo, "_meta": p.meta()}},
		gen.MethodReposUpgradeIndex:       {params: map[string]any{"repo_id": p.repo, "_meta": p.meta()}, needsID: true}, // a current repository has nothing to rebuild: conflict
		gen.MethodReposSetWatching:        {params: map[string]any{"repo_id": p.repo, "paused": false, "_meta": p.meta()}},
		gen.MethodScopesList:              {params: map[string]any{"repo_id": p.repo}},
		gen.MethodTodayGet:                {params: map[string]any{"repo_id": p.repo}},
		gen.MethodTodayList:               {params: map[string]any{"repo_id": p.repo, "section": "needs_you", "limit": 50}},
		gen.MethodTodayAck:                {params: map[string]any{"item_ids": []string{orNone(item, "i_none")}, "mode": "snooze", "_meta": p.meta()}, needsID: item == ""},
		gen.MethodFindingsList:            {params: map[string]any{"scope": r.scope, "limit": 50}},
		gen.MethodFindingsGet:             {params: map[string]any{"finding_id": orNone(finding, "f_000000000000")}, needsID: finding == ""},
		gen.MethodFindingsSetState:        {params: map[string]any{"finding_ids": []string{orNone(finding, "f_000000000000")}, "state": "dismissed", "extent": "item", "_meta": p.meta()}, needsID: finding == ""},
		gen.MethodJudgmentsUndo:           {params: map[string]any{"judgment_id": orNone(judgment, "jdg_none"), "_meta": p.meta()}, needsID: judgment == ""},
		gen.MethodDocumentsAnnotate:       {params: map[string]any{"doc_uid": p.doc, "action": "keep_classification", "intent": "readme", "_meta": p.meta()}},
		gen.MethodDocumentsGet:            {params: doc},
		gen.MethodDocumentsList:           {params: map[string]any{"scope": r.scope}},
		gen.MethodTimelineList:            {params: map[string]any{"scope": r.scope}},
		gen.MethodDocumentsRender:         {params: with("limit", 400)},
		gen.MethodDocumentsSource:         {params: with("limit", 2000)},
		gen.MethodDocumentsOverlays:       {params: doc},
		gen.MethodDocumentsSectionDiff:    {params: with("base", "previous_commit")},
		gen.MethodDocumentsConnections:    {params: with("direction", "both")},
		gen.MethodDocumentsHistory:        {params: doc},
		gen.MethodDocumentsVerification:   {params: doc},
		gen.MethodDocumentsVerify:         {params: map[string]any{"doc_uid": p.doc, "commit": "0000000000000000000000000000000000000000", "dependency_ids": []string{}, "note": "real", "_meta": p.meta()}, needsID: true},
		gen.MethodDocumentsImplementation: {params: doc},
		gen.MethodClaimsGet:               {params: map[string]any{"claim_id": "c_000000000000"}, needsID: true},
		gen.MethodCodePeek:                {params: map[string]any{"scope": r.scope, "path": p.path}},
		gen.MethodLinksSuggest:            {params: map[string]any{"scope": r.scope, "doc_uid": p.doc, "target": "README"}},
		gen.MethodFilesPage:               {params: map[string]any{"scope": r.scope, "path": p.path}},
		gen.MethodFoldersList:             {params: map[string]any{"scope": r.scope, "path": ""}},
		gen.MethodIndexActivity:           {params: map[string]any{"repo_id": p.repo}},
		gen.MethodAgentsSessions:          {params: map[string]any{"repo_id": p.repo, "limit": 5}},
		gen.MethodSettingsSchema:          {params: map[string]any{}},
		gen.MethodSettingsGet:             {params: map[string]any{"scope": "service"}},
		gen.MethodSettingsUpdate:          {params: map[string]any{"scope": "service", "changes": []map[string]any{}, "_meta": p.meta()}, needsID: true},
		gen.MethodScopesIndex:             {params: map[string]any{"scope": r.scope, "_meta": p.meta()}, needsID: true},
		gen.MethodRulesCatalog:            {params: map[string]any{}},
		// repos.add and repos.update are asked about a folder and a repository that do not exist: adding or renaming
		// the fixture's would change the run.
		gen.MethodReposAdd:    {params: map[string]any{"path": "/nonexistent/plumb-conformance", "_meta": p.meta()}, needsID: true},
		gen.MethodReposUpdate: {params: map[string]any{"repo_id": "repo_none", "name": "Renamed", "_meta": p.meta()}, needsID: true},
		// The AI queue: a worker that is not ready, and jobs that do not exist.
		gen.MethodAiWorkerRegister: {params: map[string]any{"provider": "conformance", "model": "m", "generation": "g", "on_device": true,
			"conditions": map[string]any{"ready": false, "on_power": false, "idle_seconds": 0}, "_meta": p.meta()}},
		gen.MethodAiWorkerConditions: {params: map[string]any{"worker_id": "w_none", "conditions": map[string]any{"ready": false, "on_power": false, "idle_seconds": 0}, "_meta": p.meta()}, needsID: true},
		gen.MethodAiJobClaim:         {params: map[string]any{"worker_id": "w_none", "job_id": "j_none", "_meta": p.meta()}, needsID: true},
		gen.MethodAiJobProgress:      {params: map[string]any{"worker_id": "w_none", "job_id": "j_none", "_meta": p.meta()}, needsID: true},
		gen.MethodAiJobComplete:      {params: map[string]any{"worker_id": "w_none", "job_id": "j_none", "status": "skipped", "_meta": p.meta()}, needsID: true},
		gen.MethodAiActivity:         {params: map[string]any{"repo_id": p.repo}},
		gen.MethodAiResultsGet:       {params: map[string]any{"repo_id": p.repo, "subject": map[string]any{"kind": "doc", "id": p.doc}}},
		gen.MethodAiRequest:          {params: map[string]any{"repo_id": p.repo, "task": "doc.summarize", "subject": map[string]any{"kind": "doc", "id": p.doc}}, needsID: true},
		// repos.remove is only asked about a repository that does not exist: removing the fixture's would end the run.
		gen.MethodReposRemove: {params: map[string]any{"repo_id": "repo_none", "_meta": p.meta()}, needsID: true},
		gen.MethodRefutationsRecord: {params: map[string]any{
			"repo_id": p.repo, "subject": "s", "predicate": "p", "object": "o", "reason": "real",
			"claim_id": "c_000000000000", "_meta": p.meta(),
		}, needsID: true},
		// Settings › Annotations (an-00). Export is asked with a preview hash that cannot match (conflict) and revoke
		// about an id that does not exist, so the fixture's repository is never written to; the ledger file goes to a
		// temporary folder, and import reads one that does not exist (dry run).
		gen.MethodAnnotationsStatus:        {params: map[string]any{"repo_id": p.repo}},
		gen.MethodAnnotationsExportPreview: {params: map[string]any{"repo_id": p.repo}},
		gen.MethodAnnotationsExport:        {params: map[string]any{"repo_id": p.repo, "proposed_sha256": strings.Repeat("0", 64), "_meta": p.meta()}, needsID: true},
		gen.MethodAnnotationsList:          {params: map[string]any{"repo_id": p.repo}},
		gen.MethodAnnotationsRevoke:        {params: map[string]any{"repo_id": p.repo, "kind": "rule", "id": "sr_none", "_meta": p.meta()}, needsID: true},
		gen.MethodLedgerExport:             {params: map[string]any{"path": filepath.Join(t.TempDir(), "ledger.jsonl"), "_meta": p.meta()}},
		gen.MethodLedgerImport:             {params: map[string]any{"path": filepath.Join(t.TempDir(), "none.jsonl"), "dry_run": true, "_meta": p.meta()}, needsID: true},
	}
	specs := gen.Ops()
	for i := range specs {
		op := &specs[i]
		if !slices.Contains(realAreas, op.Area) || op.Notification {
			continue
		}
		t.Run(op.Method, func(t *testing.T) {
			// An earlier op (today.ack, a judgment, reconcile) queues an index job; the op under test reads after it.
			wctx, cancel := context.WithTimeout(t.Context(), realDeadline)
			defer cancel()
			if _, err := r.env.Repo.Wait(wctx); err != nil {
				t.Fatalf("the index did not settle within %s: %v", realDeadline, err)
			}
			e, ok := table[op.Method]
			if !ok {
				t.Fatalf("%s (area %s) has no params in the coverage table", op.Method, op.Area)
			}
			if !r.bound(op.Method) {
				if welcome[op.Method] {
					t.Errorf("%s is not bound but welcome ops[] lists it", op.Method)
				}
				f := s.request(op.Method, e.params)
				if f.Error == nil || int64(asNum(f.Error["code"])) != int64(gen.ErrorCodeMethodNotFound) {
					t.Errorf("unbound %s answered %+v, want method-not-found", op.Method, f)
				}
				return
			}
			if !welcome[op.Method] {
				t.Errorf("%s is bound but welcome ops[] lacks it", op.Method)
			}
			if _, code := r.call(op.Method, e.params); code != "" && !e.needsID {
				t.Errorf("%s answered %s", op.Method, code)
			}
		})
	}

	topics := realTopicParams(p)
	// ai.jobs is a worker's own topic: it needs a registered worker (and ends it when the subscription ends).
	registerWorker := func() string {
		if !r.bound(gen.MethodAiWorkerRegister) {
			return "w_none"
		}
		reg, code := r.call(gen.MethodAiWorkerRegister, map[string]any{"provider": "conformance", "model": "m", "generation": "g", "on_device": true,
			"conditions": map[string]any{"ready": false, "on_power": false, "idle_seconds": 0}, "_meta": p.meta()})
		if code != "" {
			t.Errorf("ai.worker.register for the ai.jobs topic answered %s", code)
		}
		return asStr(reg, "worker_id")
	}
	topics[gen.TopicAiJobs] = &gen.AIJobsTopicParams{WorkerID: registerWorker()}
	for _, spec := range gen.Topics() {
		if !slices.Contains(realAreas, spec.Area) {
			continue
		}
		t.Run("topic "+string(spec.Name), func(t *testing.T) {
			params, ok := topics[spec.Name]
			if !ok {
				t.Fatalf("topic %s has no params in the coverage table", spec.Name)
			}
			src, isBound := r.cat.Topics()[spec.Name]
			if !isBound {
				f := s.request(gen.MethodSubscribe, map[string]any{"topic": string(spec.Name), "params": params})
				if f.Error == nil {
					t.Fatalf("unbound topic %s subscribed: %+v", spec.Name, f)
				}
				return
			}
			stream, err := src.Subscribe(t.Context(), &session.TopicRequest{Principal: realPrincipal, Topic: spec.Name, Params: params})
			if err != nil {
				t.Fatalf("subscribe: %v", err)
			}
			if v, ok := stream.Snapshot.(validator); !ok {
				t.Fatalf("snapshot %T has no Validate", stream.Snapshot)
			} else if err := v.Validate(); err != nil {
				t.Fatalf("snapshot invalid: %v", err)
			}
			if stream.Release != nil { // the direct subscription ends here (a worker's topic ends the worker with it)
				stream.Release()
			}
			if spec.Name == gen.TopicAiJobs { // so the session subscribes as a second worker
				params = &gen.AIJobsTopicParams{WorkerID: registerWorker()}
			}
			f := s.subscribe(string(spec.Name), params, "")
			if f.Result["snapshot"] == nil || asStr(f.Result, "sub") == "" {
				t.Fatalf("subscribe %s: no snapshot or sub in %v", spec.Name, f.Result)
			}
			if f := s.request(gen.MethodUnsubscribe, map[string]any{"sub": asStr(f.Result, "sub")}); f.Error != nil {
				t.Errorf("unsubscribe: %v", f.Error)
			}
		})
	}
}

func asAnyStrings(v any) []string {
	var out []string
	l, _ := v.([]any)
	for _, e := range l {
		if s, ok := e.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func asNum(v any) float64 { n, _ := v.(float64); return n }
