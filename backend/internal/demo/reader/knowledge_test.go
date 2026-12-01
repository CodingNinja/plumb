package reader

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/protocol/gen"
)

// TestKnowledgeListsAreServed: the plain knowledge list ops are bound in demo mode and answer a valid empty page.
func TestKnowledgeListsAreServed(t *testing.T) {
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	scope := map[string]any{"repo_id": h.World().Repos[0].ID, "kind": "default"}
	for _, m := range []string{gen.MethodSystemsList, gen.MethodDecisionsList, gen.MethodIdeasList, gen.MethodDirectivesList, gen.MethodStacksList} {
		op, ok := ops[m]
		if !ok {
			t.Fatalf("%s is not bound", m)
		}
		res, err := op(ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope}, v) })
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		v, ok := res.(validator)
		if !ok {
			t.Fatalf("%s: result %T has no Validate", m, res)
		}
		if err := v.Validate(); err != nil {
			t.Errorf("%s: %v", m, err)
		}
	}
}

// TestKnowledgeDetailsAreNotFound: the two detail ops are bound in demo mode and answer not_found (the demo world has
// no systems or decisions), so a screen shows its "gone" note, not a failed screen.
func TestKnowledgeDetailsAreNotFound(t *testing.T) {
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	scope := map[string]any{"repo_id": h.World().Repos[0].ID, "kind": "default"}
	for _, m := range []string{gen.MethodSystemsGet, gen.MethodDecisionsGet} {
		op, ok := ops[m]
		if !ok {
			t.Fatalf("%s is not bound", m)
		}
		_, err := op(ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope, "key": "x"}, v) })
		if err == nil || !strings.Contains(err.Error(), "not_found") {
			t.Errorf("%s: %v, want not_found", m, err)
		}
	}
}

func decodeMap(m map[string]any, into any) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	return json.Unmarshal(raw, into)
}

// TestDemoSystems (b2-24): the telltale repository's systems list and pages validate, Engine Trim has every section
// of the System page and Trim calibration is the sparse one.
func TestDemoSystems(t *testing.T) {
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	scope := map[string]any{"repo_id": h.World().Repos[0].ID, "kind": "default"}
	res, err := ops[gen.MethodSystemsList](ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope}, v) })
	if err != nil {
		t.Fatal(err)
	}
	list := res.(*gen.SystemsListResult)
	if err := list.Validate(); err != nil || len(list.Systems) < 5 {
		t.Fatalf("systems.list: %v, %d rows", err, len(list.Systems))
	}
	for _, s := range list.Systems {
		res, err := ops[gen.MethodSystemsGet](ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope, "key": s.Key}, v) })
		if err != nil {
			t.Fatalf("systems.get %s: %v", s.Key, err)
		}
		page := res.(*gen.SystemsGetResult)
		if err := page.Validate(); err != nil {
			t.Fatalf("systems.get %s: %v", s.Key, err)
		}
		switch s.Key {
		case "engine-trim":
			if page.SourceOfTruth == nil || len(page.Competing) == 0 || len(page.ClaimsAtRisk) == 0 || len(page.Code) == 0 || len(page.Instructions) == 0 ||
				len(page.Recent) == 0 || len(page.Activity) != 14 || len(page.NonFacts) == 0 || page.Capsule == nil || page.Summary == nil || len(page.Documents) < 5 {
				t.Errorf("engine-trim misses a section: %+v", page)
			}
		case "trim-calibration":
			if page.SourceOfTruth != nil || len(page.Documents) != 1 || len(page.Code) != 0 {
				t.Errorf("trim-calibration is not sparse: %+v", page)
			}
		}
	}
}

// TestDumpDemoSystems writes the demo systems' list and pages as JSON into $PLUMB_DUMP_SYSTEMS (skipped without it):
// the Mac renders of the Systems screens (design/Renders/systems) decode them, so the pictures show the demo's data.
func TestDumpDemoSystems(t *testing.T) {
	dir := os.Getenv("PLUMB_DUMP_SYSTEMS")
	if dir == "" {
		t.Skip("PLUMB_DUMP_SYSTEMS is not set")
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
	res, err := ops[gen.MethodSystemsList](ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope}, v) })
	if err != nil {
		t.Fatal(err)
	}
	write("systems.json", res)
	for _, key := range []string{"engine-trim", "trim-calibration"} {
		page, err := ops[gen.MethodSystemsGet](ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope, "key": key}, v) })
		if err != nil {
			t.Fatal(err)
		}
		write(key+".json", page)
	}
}

// TestAgentContextDemoData: the repository that has the three agent files answers rules in every modality group and a
// stack per agent with a broken import; a repository without them answers empty pages.
func TestAgentContextDemoData(t *testing.T) {
	a := New()
	h := hosttest.Host(t, &host.Config{}, a)
	ops := h.Ops()
	call := func(m, repo string, out any) {
		t.Helper()
		scope := map[string]any{"repo_id": repo, "kind": "default"}
		res, err := ops[m](ctx, &gen.Principal{}, func(v any) error { return decodeMap(map[string]any{"scope": scope}, v) })
		if err != nil {
			t.Fatalf("%s: %v", m, err)
		}
		raw, _ := json.Marshal(res)
		if err := json.Unmarshal(raw, out); err != nil {
			t.Fatal(err)
		}
	}
	var tell string
	for _, r := range h.World().Repos {
		if r.Name == "telltale" {
			tell = r.ID
		}
	}
	var dirs gen.DirectivesListResult
	call(gen.MethodDirectivesList, tell, &dirs)
	modal := map[string]bool{}
	absolute := false
	for _, d := range dirs.Directives {
		modal[d.Modality] = true
		absolute = absolute || d.IsAbsolute
		if d.SourcePath == "" || d.DocUID == "" {
			t.Errorf("directive %s has no source", d.Key)
		}
	}
	for _, m := range []string{"must", "must_not", "prefer", "avoid"} {
		if !modal[m] {
			t.Errorf("no %s rule in the demo", m)
		}
	}
	if !absolute {
		t.Error("no absolute rule in the demo")
	}
	var stacks gen.StacksListResult
	call(gen.MethodStacksList, tell, &stacks)
	broken := false
	for _, s := range stacks.Stacks {
		for _, e := range s.Entries {
			broken = broken || len(e.BrokenImports) > 0
		}
	}
	if len(stacks.Stacks) != 3 || !broken {
		t.Errorf("stacks = %d (want 3), broken import = %v", len(stacks.Stacks), broken)
	}
}
