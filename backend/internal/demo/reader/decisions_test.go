package reader

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
)

// TestDemoDecisionsAndIdeas (b2-29): the telltale repository's decisions and ideas validate, cover every status, and
// the decision pages carry options, tripwires and the chain of what replaced what; another repository has none.
func TestDemoDecisionsAndIdeas(t *testing.T) {
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	scope := map[string]any{"repo_id": h.World().Repos[0].ID, "kind": "default"}
	call := func(m string, extra map[string]any) any {
		t.Helper()
		params := map[string]any{"scope": scope}
		for k, v := range extra {
			params[k] = v
		}
		res, err := ops[m](ctx, &gen.Principal{}, func(v any) error { return decodeMap(params, v) })
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		return res
	}
	list := call(gen.MethodDecisionsList, map[string]any{"limit": 200}).(*gen.DecisionsListResult)
	if err := list.Validate(); err != nil || len(list.Decisions) < 10 {
		t.Fatalf("decisions.list: %v, %d rows", err, len(list.Decisions))
	}
	statuses := map[string]bool{}
	for _, d := range list.Decisions {
		statuses[d.Status] = true
		page := call(gen.MethodDecisionsGet, map[string]any{"key": d.Key}).(*gen.DecisionsGetResult)
		if err := page.Validate(); err != nil {
			t.Fatalf("decisions.get %s: %v", d.Key, err)
		}
		switch d.Key {
		case "poll-at-10-hz":
			if len(page.Options) != 3 || len(page.Assumptions) == 0 || len(page.Tripwires) != 2 || page.Tripwires[0].HitCount != 2 || page.Tripwires[1].HitCount != 0 {
				t.Errorf("poll-at-10-hz misses a section: %+v", page)
			}
		case "store-trip-logs-in-sqlite":
			if len(page.Supersedes) != 1 || page.Supersedes[0].Key != "store-trip-logs-as-flat-files" {
				t.Errorf("store-trip-logs-in-sqlite replaces %+v", page.Supersedes)
			}
		case "store-trip-logs-as-flat-files":
			if len(page.ReplacedBy) != 1 || page.ReplacedBy[0].Key != "store-trip-logs-in-sqlite" {
				t.Errorf("store-trip-logs-as-flat-files is replaced by %+v", page.ReplacedBy)
			}
		}
	}
	for _, s := range []string{"proposed", "accepted", "rejected", "deferred", "superseded", "reverted", "unknown"} {
		if !statuses[s] {
			t.Errorf("no demo decision is %s", s)
		}
	}
	rejected := call(gen.MethodDecisionsList, map[string]any{"statuses": []string{"rejected"}}).(*gen.DecisionsListResult)
	for _, d := range rejected.Decisions {
		if d.Status != "rejected" {
			t.Errorf("status filter let %s through", d.Status)
		}
	}
	ideas := call(gen.MethodIdeasList, map[string]any{"limit": 200}).(*gen.IdeasListResult)
	if err := ideas.Validate(); err != nil || len(ideas.Ideas) < 10 {
		t.Fatalf("ideas.list: %v, %d rows", err, len(ideas.Ideas))
	}
	kinds := map[string]bool{}
	for _, i := range ideas.Ideas {
		kinds[i.Status] = true
	}
	for _, s := range []string{"proposed", "exploring", "deferred", "rejected", "abandoned", "open_question", "implemented"} {
		if !kinds[s] {
			t.Errorf("no demo idea is %s", s)
		}
	}
	// The systems' pages list the same decisions and ideas.
	page := call(gen.MethodSystemsGet, map[string]any{"key": "engine-trim"}).(*gen.SystemsGetResult)
	if len(page.Decisions) < 4 || len(page.Ideas) < 4 {
		t.Errorf("engine-trim page lists %d decisions and %d ideas", len(page.Decisions), len(page.Ideas))
	}
}

// TestDumpDemoDecisions writes the demo decisions' list and pages and the ideas' list as JSON into
// $PLUMB_DUMP_DECISIONS (skipped without it): the Mac renders of the Decisions and Ideas screens
// (design/Renders/decisions, design/Renders/ideas) decode them, so the pictures show the demo's data.
func TestDumpDemoDecisions(t *testing.T) {
	dir := os.Getenv("PLUMB_DUMP_DECISIONS")
	if dir == "" {
		t.Skip("PLUMB_DUMP_DECISIONS is not set")
	}
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	scope := map[string]any{"repo_id": h.World().Repos[0].ID, "kind": "default"}
	write := func(name string, v any) {
		b, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	run := func(m string, params map[string]any) any {
		params["scope"] = scope
		res, err := ops[m](ctx, &gen.Principal{}, func(v any) error { return decodeMap(params, v) })
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	list := run(gen.MethodDecisionsList, map[string]any{"limit": 200}).(*gen.DecisionsListResult)
	write("decisions.json", list)
	for _, d := range list.Decisions {
		write("decision-"+d.Key+".json", run(gen.MethodDecisionsGet, map[string]any{"key": d.Key}))
	}
	write("ideas.json", run(gen.MethodIdeasList, map[string]any{"limit": 200}))
}
