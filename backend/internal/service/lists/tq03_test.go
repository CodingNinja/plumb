package lists_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/lists"
)

// TestFirstSentence: the summary on a system card is the first sentence of its source document's opening paragraph,
// on one line, and never longer than 200 characters.
func TestFirstSentence(t *testing.T) {
	cases := []struct{ in, want string }{
		{"", ""},
		{"   \n  ", ""},
		{"Trim keeps the engine within limits. It also logs.", "Trim keeps the engine within limits."},
		{"Wrapped\nacross   lines. Second.", "Wrapped across lines."},
		{"Is it done? Yes.", "Is it done?"},
		{"No full stop at all", "No full stop at all"},
		{"Version 1.2 is out. More.", "Version 1.2 is out."}, // "1.2" has no space after the dot
		{"Ends with a dot.", "Ends with a dot."},
	}
	for _, c := range cases {
		if got := lists.FirstSentence(c.in); got != c.want {
			t.Errorf("FirstSentence(%q) = %q, want %q", c.in, got, c.want)
		}
	}
	long := strings.Repeat("word ", 80) // 400 characters, no full stop
	got := lists.FirstSentence(long)
	if n := utf8.RuneCountInString(got); n > 200 || !strings.HasSuffix(got, "…") {
		t.Errorf("a 400 character sentence gave %d characters ending %q, want at most 200 ending in an ellipsis", n, got[max(0, len(got)-3):])
	}
}

// TestSystemsGraphAndSystemFacts boots the fixture daemon once and checks, on the real index:
// systems.graph (sys-map-backend): the states and their words, edges only between listed systems, each connection
// counted once at both ends, evidence naming a document; systems.list: decision_count and the one-line summary;
// decisions.list (pp-05): the replacement's title and the health counts, and that the numbers agree between the
// decision list and the system list.
func TestSystemsGraphAndSystemFacts(t *testing.T) {
	env, cat := newCatalogue(t)

	var sys gen.SystemsListResult
	if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 200}, &sys); err != nil {
		t.Fatal(err)
	}
	var graph gen.SystemsGraphResult
	if err := call(t, env, cat, gen.MethodSystemsGraph, map[string]any{}, &graph); err != nil {
		t.Fatal(err)
	}
	if err := graph.Validate(); err != nil {
		t.Fatal(err)
	}
	if len(graph.Systems) != len(sys.Systems) {
		t.Errorf("the graph has %d systems, the list %d", len(graph.Systems), len(sys.Systems))
	}
	if graph.StateText == "" {
		t.Error("the graph's state has no sentence for the person")
	}
	switch graph.State {
	case "ready":
		if len(graph.Edges) == 0 {
			t.Error("state ready with no connections")
		}
	case "no_connections":
		if len(graph.Edges) != 0 {
			t.Error("state no_connections with connections")
		}
	case "not_computed":
		t.Errorf("the repository is indexed but the graph is %q: %s", graph.State, graph.StateText)
	default:
		t.Errorf("unknown graph state %q", graph.State)
	}
	if graph.State != "not_computed" && graph.ComputedAt == 0 {
		t.Error("a computed graph says nothing about when")
	}
	listed := map[string]bool{}
	out, in := map[string]int64{}, map[string]int64{}
	for _, n := range graph.Systems {
		listed[n.Key] = true
	}
	for _, e := range graph.Edges {
		if !listed[e.From] || !listed[e.To] || e.From == e.To {
			t.Errorf("edge %s -> %s joins systems that are not two listed systems", e.From, e.To)
		}
		if e.Label == "" || e.Count <= 0 || len(e.Evidence) == 0 {
			t.Errorf("edge %s -> %s has no label, count or evidence: %+v", e.From, e.To, e)
		}
		for _, ev := range e.Evidence {
			if ev.DocPath == "" || ev.Text == "" {
				t.Errorf("edge %s -> %s evidence %+v does not say where it was found", e.From, e.To, ev)
			}
		}
		out[e.From]++
		in[e.To]++
	}
	for _, n := range graph.Systems {
		if n.ConnectionsOut != out[n.Key] || n.ConnectionsIn != in[n.Key] {
			t.Errorf("system %s counts %d out / %d in, its edges say %d / %d", n.Key, n.ConnectionsOut, n.ConnectionsIn, out[n.Key], in[n.Key])
		}
	}
	t.Logf("graph: %s, %d systems, %d edges", graph.State, len(graph.Systems), len(graph.Edges))

	// systems.list: the one-line summary.
	withSummary := 0
	for _, s := range sys.Systems {
		if s.Summary == "" {
			if s.SummaryDocUID != "" {
				t.Errorf("system %s names a summary document but has no summary", s.Key)
			}
			continue
		}
		withSummary++
		if s.SummaryDocUID == "" || strings.ContainsAny(s.Summary, "\n\r") || utf8.RuneCountInString(s.Summary) > 200 {
			t.Errorf("system %s summary %q / document %q is not one short line with its document", s.Key, s.Summary, s.SummaryDocUID)
		}
	}
	t.Logf("%d of %d systems have a summary", withSummary, len(sys.Systems))

	// decisions.list: health fields and replacement titles.
	var dec gen.DecisionsListResult
	if err := call(t, env, cat, gen.MethodDecisionsList, map[string]any{"limit": 200}, &dec); err != nil {
		t.Fatal(err)
	}
	perSystem := map[string]int64{}
	byKey := map[string]gen.DecisionRow{}
	for _, d := range dec.Decisions {
		byKey[d.Key] = d
		if d.Subsystem != "" {
			perSystem[d.Subsystem]++
		}
		if d.TripwiresSet < 0 || d.TripwireHits < 0 || d.AssumptionsHeld < 0 || d.AssumptionsChanged < 0 {
			t.Errorf("decision %s has a negative health count: %+v", d.Key, d)
		}
		if d.SupersededBy == "" && d.SupersededByTitle != "" {
			t.Errorf("decision %s names a replacement title (%q) but no replacement", d.Key, d.SupersededByTitle)
		}
		if d.TripwireHits > 0 && d.TripwiresSet == 0 {
			t.Errorf("decision %s has %d tripwire hits but no watch switched on", d.Key, d.TripwireHits)
		}
	}
	for _, s := range sys.Systems {
		if s.DecisionCount != perSystem[s.Key] {
			t.Errorf("system %s says %d decisions, decisions.list attributes %d to it", s.Key, s.DecisionCount, perSystem[s.Key])
		}
	}
	// The fixture: ADR-0001 was replaced by ADR-0004, and says so with the replacement's title even when the
	// replacement is not on the same page.
	if old, ok := byKey["adr:0001"]; ok {
		if old.SupersededBy != "adr:0004" || old.SupersededByTitle != byKey["adr:0004"].Title || old.SupersededByTitle == "" {
			t.Errorf("adr:0001 replacement = %q / %q, want adr:0004 with its title %q", old.SupersededBy, old.SupersededByTitle, byKey["adr:0004"].Title)
		}
		var only gen.DecisionsListResult
		if err := call(t, env, cat, gen.MethodDecisionsList, map[string]any{"statuses": []string{"superseded"}, "limit": 1}, &only); err != nil {
			t.Fatal(err)
		}
		if len(only.Decisions) != 1 || only.Decisions[0].SupersededByTitle != old.SupersededByTitle {
			t.Errorf("replacement title when the replacement is on another page: %+v", only.Decisions)
		}
	} else {
		t.Error("the fixture's adr:0001 is missing from decisions.list")
	}
	// A rejected decision (ADR-0007) never has watches: watches come from the options of accepted decisions.
	if d, ok := byKey["adr:0007"]; ok && d.TripwiresSet != 0 {
		t.Errorf("a rejected decision has %d watches", d.TripwiresSet)
	}
	// The accepted ADR-0012 has a rejected option, so Plumb suggests at least one watch.
	if d, ok := byKey["adr:0012"]; !ok || d.TripwiresSet == 0 {
		t.Errorf("adr:0012 (accepted, with a rejected option) has no suggested watch: %+v", d)
	}
}

// TestSystemsGraphShowsDocumentLinksBetweenSystems (sys-map-backend): a document inside one system that links to a
// document inside another becomes a connection between the two systems, with the link as its evidence; a system's
// README gives its one-line summary once it is the system's source of truth.
func TestSystemsGraphShowsDocumentLinksBetweenSystems(t *testing.T) {
	env, cat := newCatalogue(t)
	var sys gen.SystemsListResult
	if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 200}, &sys); err != nil {
		t.Fatal(err)
	}
	var a, b *gen.SystemRow
	within := func(p, root string) bool { return p == root || strings.HasPrefix(p, root+"/") }
	for i := range sys.Systems {
		for j := range sys.Systems {
			x, y := &sys.Systems[i], &sys.Systems[j]
			if x.Key == y.Key || len(x.RootPaths) == 0 || len(y.RootPaths) == 0 {
				continue
			}
			rx, ry := x.RootPaths[0], y.RootPaths[0]
			if rx == "" || ry == "" || within(rx, ry) || within(ry, rx) {
				continue
			}
			a, b = x, y
		}
	}
	if a == nil {
		t.Skip("the fixture has no two separate systems")
	}
	ra, rb := a.RootPaths[0], b.RootPaths[0]
	rel, err := filepath.Rel(ra, rb)
	if err != nil {
		t.Fatal(err)
	}
	write := func(p, body string) {
		full := filepath.Join(env.Root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	notesA, notesB := ra+"/TQ03-LINKS.md", rb+"/TQ03-TARGET.md"
	write(notesA, "# Links out\n\nSee [the target notes]("+filepath.ToSlash(rel)+"/TQ03-TARGET.md) for the other side.\n")
	write(notesB, "# Target notes\n\nThe other side.\n")
	for _, args := range [][]string{{"add", "-A"}, {"commit", "-m", "Two linked notes in two systems"}} {
		full := append([]string{"-c", "user.name=Test Author", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
		cmd := exec.CommandContext(t.Context(), env.Config.Git.Path, full...) //nolint:gosec // G204: the test's own git binary and fixed arguments
		cmd.Dir, cmd.Env = env.Root, env.Config.GitEnviron()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	if _, err := env.Repo.Reconcile(t.Context()); err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, env.Repo)

	var graph gen.SystemsGraphResult
	if err := call(t, env, cat, gen.MethodSystemsGraph, map[string]any{}, &graph); err != nil {
		t.Fatal(err)
	}
	if err := graph.Validate(); err != nil {
		t.Fatal(err)
	}
	if graph.State != "ready" || graph.StateText == "" {
		t.Fatalf("graph state %q (%s) after a document linked two systems, want ready", graph.State, graph.StateText)
	}
	var found *gen.SystemGraphEdge
	for i := range graph.Edges {
		if graph.Edges[i].From == a.Key && graph.Edges[i].To == b.Key {
			found = &graph.Edges[i]
		}
	}
	if found == nil {
		t.Fatalf("no connection %s -> %s in %+v", a.Key, b.Key, graph.Edges)
	}
	if found.Count < 1 || found.Label == "" || len(found.Evidence) == 0 {
		t.Fatalf("connection = %+v", found)
	}
	ev := found.Evidence[0]
	if ev.DocPath != notesA || ev.Line != 3 || !strings.Contains(ev.TargetPath, "TQ03-TARGET.md") {
		t.Errorf("evidence = %+v, want the link on line 3 of %s to the target notes", ev, notesA)
	}
	out, in := int64(0), int64(0)
	for _, n := range graph.Systems {
		switch n.Key {
		case a.Key:
			out = n.ConnectionsOut
		case b.Key:
			in = n.ConnectionsIn
		}
	}
	if out < 1 || in < 1 {
		t.Errorf("system %s has %d connections out, %s has %d in; want at least one each", a.Key, out, b.Key, in)
	}

	// A summary, wherever a system has a source of truth: its first sentence, with the document to open.
	var after gen.SystemsListResult
	if err := call(t, env, cat, gen.MethodSystemsList, map[string]any{"limit": 200}, &after); err != nil {
		t.Fatal(err)
	}
	for _, s := range after.Systems {
		if s.SourceOfTruthDocUID != "" && s.Summary != "" && s.SummaryDocUID != s.SourceOfTruthDocUID {
			t.Errorf("system %s summary comes from %s, its source of truth is %s", s.Key, s.SummaryDocUID, s.SourceOfTruthDocUID)
		}
	}
}
