package demo

import (
	"context"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
)

// The demo's Systems "open findings" come from the demo's findings, by the real service's rule: every severity, open
// only, and a check the user turned off is left out. So a system's number is what the Findings list shows for the
// documents it covers, before and after a check is turned off (the PO's "numbers must agree across screens").
func TestDemoSystemsCountTheFindingsList(t *testing.T) {
	ctx := context.Background()
	h := hosttest.Host(t, &host.Config{}, Areas()...)
	ops := h.Ops()
	var repoID string
	for _, r := range h.World().Repos {
		if r.Name == "telltale" {
			repoID = r.ID
		}
	}
	if repoID == "" {
		t.Skip("the demo world has no telltale repository")
	}
	scope := map[string]any{"repo_id": repoID, "kind": "default"}

	systems := func() []gen.SystemRow {
		t.Helper()
		res, err := invoke(ctx, ops, gen.MethodSystemsList, map[string]any{"scope": scope, "limit": 200})
		if err != nil {
			t.Fatal(err)
		}
		return res.(*gen.SystemsListResult).Systems
	}
	// What the Findings list shows as open, as (path, severity, rule) rows.
	type row struct{ path, sev, rule string }
	findings := func() (rows []row) {
		t.Helper()
		for cursor := ""; ; {
			params := map[string]any{"scope": scope, "limit": 200, "states": []string{"confirmed", "suspected"}}
			if cursor != "" {
				params["cursor"] = cursor
			}
			res, err := invoke(ctx, ops, gen.MethodFindingsList, params)
			if err != nil {
				t.Fatal(err)
			}
			page := res.(*gen.FindingsListResult)
			for _, f := range page.Findings {
				if f.Subject != nil {
					rows = append(rows, row{f.Subject.Path, string(f.Severity), f.RuleID})
				}
			}
			if cursor = page.NextCursor; cursor == "" {
				break
			}
		}
		return rows
	}
	// The documents each system covers, from its page.
	members := map[string][]string{}
	for _, s := range systems() {
		res, err := invoke(ctx, ops, gen.MethodSystemsGet, map[string]any{"scope": scope, "key": s.Key})
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range res.(*gen.SystemsGetResult).Documents {
			members[s.Key] = append(members[s.Key], d.Path)
		}
	}
	expect := func(roots map[string][]string, key string, rows []row) (n int64) {
		for _, f := range rows {
			if slices.Contains(members[key], f.path) || slices.ContainsFunc(roots[key], func(r string) bool { return f.path == r || strings.HasPrefix(f.path, r+"/") }) {
				n++
			}
		}
		return n
	}
	roots := map[string][]string{}
	for _, s := range systems() {
		roots[s.Key] = s.RootPaths
	}
	check := func(label string, rows []row) (total int64) {
		t.Helper()
		for _, s := range systems() {
			if got, want := s.OpenFindings, expect(roots, s.Key, rows); got != want {
				t.Errorf("%s: system %s says %d open findings, the Findings list has %d for it", label, s.Key, got, want)
			}
			total += s.OpenFindings
		}
		return total
	}

	before := findings()
	if check("as served", before) == 0 {
		t.Fatal("no demo system has an open finding, so the counts prove nothing")
	}
	var low bool
	for _, f := range before {
		low = low || f.sev == "low" || f.sev == "info"
	}
	t.Logf("%d open findings in the Findings list, with lower than Medium among them: %v", len(before), low)

	// Turn every check off, High and Critical ones too: nothing is left, anywhere.
	var names []string
	for _, f := range before {
		if !slices.Contains(names, f.rule) {
			names = append(names, f.rule)
		}
	}
	if _, err := invoke(ctx, ops, gen.MethodSettingsUpdate, map[string]any{
		"scope": "service", "changes": []map[string]any{{"key": "checks.off", "value": map[string]any{"kind": "string_list", "strings": names}}},
		"_meta": map[string]any{"idempotency_key": "systems-agree"},
	}); err != nil {
		t.Fatal(err)
	}
	if total := check("every check off", findings()); total != 0 {
		t.Errorf("with every check off, Systems still counts %d open findings", total)
	}
}
