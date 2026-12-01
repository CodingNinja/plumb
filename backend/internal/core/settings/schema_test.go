package settings

import "testing"

// agents.discover_transcripts (as-01, APP_DESIGN 4.5.22, 12.8): one repository's switch, off until the person turns
// it on, so Plumb never looks for transcripts by default; it takes only booleans and needs no re-index.
func TestAgentsDiscoverTranscriptsKey(t *testing.T) {
	k, ok := Lookup(AgentsDiscoverTranscripts)
	if !ok {
		t.Fatalf("%s is not in the schema", AgentsDiscoverTranscripts)
	}
	if k.Scope != ScopeRepo || k.Kind != KindBool || !Equal(k.Default, false) || k.Reindex {
		t.Errorf("%s = %+v, want repo scope, bool, default false, no re-index", AgentsDiscoverTranscripts, k)
	}
	if v, err := k.Validate(true); err != nil || v != true {
		t.Errorf("Validate(true) = %v, %v", v, err)
	}
	for _, bad := range []any{"yes", 1, nil} {
		if _, err := k.Validate(bad); err == nil {
			t.Errorf("Validate(%v) accepted", bad)
		}
	}
	vs := Resolve(ScopeRepo)
	if v := valueOf(vs, AgentsDiscoverTranscripts); v.Value != false || v.Source != SourceDefault {
		t.Errorf("unset value = %+v, want false from the default", v)
	}
	vs = Resolve(ScopeRepo, Layer{Source: SourceUser, Values: map[string]any{AgentsDiscoverTranscripts: true}})
	if v := valueOf(vs, AgentsDiscoverTranscripts); v.Value != true || v.Source != SourceUser {
		t.Errorf("turned on = %+v, want true from the user", v)
	}
}

// index.history, index.history_edge and the worktree cap (fp-40a, decisions/fp-40a-indexing-limits.md).
func TestHistoryAndWorktreeKeys(t *testing.T) {
	vs := Map(Resolve(ScopeRepo))
	want := map[string]any{IndexHistory: HistoryAuto, IndexHistoryEdge: HistoryEdgeFixed, IndexWorktreeDays: int64(7), IndexWorktreeMax: int64(8)}
	for name, v := range want {
		if !Equal(vs[name], v) {
			t.Errorf("%s default = %v, want %v", name, vs[name], v)
		}
	}
	k, _ := Lookup(IndexHistory)
	for _, ok := range []string{HistoryAll, History6Mo, History1Yr, History2Yr} {
		if _, err := k.Parse(ok); err != nil {
			t.Errorf("index.history %q refused: %v", ok, err)
		}
	}
	if _, err := k.Parse("90"); err == nil {
		t.Error("index.history accepted a window the menu does not offer")
	}
	e, _ := Lookup(IndexHistoryEdge)
	if _, err := e.Validate("sliding"); err == nil {
		t.Error("index.history_edge accepted a sliding edge")
	}
}
