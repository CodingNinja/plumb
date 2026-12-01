package tripwires

import "testing"

// Code imports reach the watches the way the tripwires engine passes them (m89-09 a).
func TestM89WatchesCheckCode(t *testing.T) {
	src := &Sources{
		Dependencies: []Dependency{{Ecosystem: "go", Name: "github.com/lib/pq", Path: "db/conn.go", Line: 4}, {Ecosystem: "python", Name: "redis", Path: "app/cache.py", Line: 1}},
		Imports:      []ImportLine{{Path: "billing/invoice.go", Line: 5, Text: `"example.com/app/legacy/auth"  // "legacy/auth/auth.go"`}},
		Paths:        []string{"docs/adr-1.md", "services/grpc/server.go"},
	}
	tws := []Tripwire{
		{ID: "w1", DecisionKey: "d", Kind: KindPackage, Pattern: "pq", Enabled: true, Suggested: true},
		{ID: "w2", DecisionKey: "d", Kind: KindPackage, Pattern: "redis", Enabled: true, Suggested: true},
		{ID: "w3", DecisionKey: "d", Kind: KindImport, Pattern: "legacy/auth", Enabled: true, Suggested: true},
		{ID: "w4", DecisionKey: "d", Kind: KindPathGlob, Pattern: "services/grpc/*", Enabled: true, Suggested: true, ExceptPath: "docs/adr-1.md"},
		{ID: "w5", DecisionKey: "d", Kind: KindPackage, Pattern: "lib", Enabled: false},
	}
	got := map[string]string{}
	for _, h := range Check(tws, src) {
		got[h.TripwireID] = h.Path
	}
	want := map[string]string{"w1": "db/conn.go", "w2": "app/cache.py", "w3": "billing/invoice.go", "w4": "services/grpc/server.go"}
	for id, p := range want {
		if got[id] != p {
			t.Errorf("%s: hit in %q, want %q (all %v)", id, got[id], p, got)
		}
	}
	if _, ok := got["w5"]; ok {
		t.Error("a watch that is off hit")
	}
}
