package settings

import (
	"errors"
	"testing"
)

func valueOf(vs []Value, key string) Value {
	for _, v := range vs {
		if v.Key == key {
			return v
		}
	}
	return Value{}
}

func TestLayersAndLock(t *testing.T) {
	user := Layer{Source: SourceUser, Values: map[string]any{IndexWorktrees: WorktreesAll, IndexRecentDays: float64(30), IndexBranches: "bogus"}}
	env, err := EnvLayer(ScopeRepo, []string{"PLUMB_SETTING_INDEX_RECENT_MAX=3", "PATH=/bin"})
	if err != nil {
		t.Fatal(err)
	}
	flags, err := FlagLayer(ScopeRepo, []string{"files.max_source_mb=4", "service.log_level=debug"})
	if err != nil {
		t.Fatal(err)
	}
	policy := Layer{Source: SourcePolicy, Values: map[string]any{IndexWorktrees: WorktreesNone}}
	vs := Resolve(ScopeRepo, user, env, flags, policy)
	cases := []struct {
		key    string
		value  any
		source Source
		locked bool
	}{
		{IndexWorktrees, WorktreesNone, SourcePolicy, true},  // policy beats the user
		{IndexRecentDays, int64(30), SourceUser, false},      // JSON number normalised
		{IndexBranches, BranchesRecent, SourceDefault, false}, // an invalid stored value falls through
		{IndexRecentMax, int64(3), SourceEnv, true},
		{FilesMaxSource, int64(4), SourceFlag, true},
		{IndexOthers, OthersOnDemand, SourceDefault, false},
	}
	for _, c := range cases {
		v := valueOf(vs, c.key)
		if !Equal(v.Value, c.value) || v.Source != c.source || v.Locked != c.locked {
			t.Errorf("%s = %v (%s, locked %v), want %v (%s, locked %v)", c.key, v.Value, v.Source, v.Locked, c.value, c.source, c.locked)
		}
	}
	if len(vs) != len(KeysOf(ScopeRepo)) {
		t.Errorf("%d values, want every repo key", len(vs))
	}

	// Plan: a locked key is refused, a stale revision conflicts, a reset removes the user's value.
	u := Normalise(user.Values)
	if _, err := Plan(ScopeRepo, u, vs, []Change{{Key: IndexWorktrees, Value: WorktreesAll}}, ""); !errors.Is(err, ErrLocked) {
		t.Errorf("locked key: %v", err)
	}
	if _, err := Plan(ScopeRepo, u, vs, []Change{{Key: IndexRecentDays, Value: int64(7)}}, "stale"); !errors.Is(err, ErrConflict) {
		t.Errorf("stale revision: %v", err)
	}
	if _, err := Plan(ScopeRepo, u, vs, []Change{{Key: IndexRecentDays, Value: int64(0)}}, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("out of range: %v", err)
	}
	if _, err := Plan(ScopeRepo, u, vs, []Change{{Key: ServiceLogLevel, Value: LogDebug}}, ""); !errors.Is(err, ErrInvalid) {
		t.Errorf("other scope: %v", err)
	}
	next, err := Plan(ScopeRepo, u, vs, []Change{{Key: IndexRecentDays, Reset: true}, {Key: FilesSkipFolders, Value: []any{" a ", "a", "b"}}}, Revision(u))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := next[IndexRecentDays]; ok || !Equal(next[FilesSkipFolders], []string{"a", "b"}) {
		t.Errorf("plan: %v", next)
	}
	changed, reindex := Diff(Resolve(ScopeRepo, Layer{Source: SourceUser, Values: u}), Resolve(ScopeRepo, Layer{Source: SourceUser, Values: next}))
	if len(changed) != 2 || len(reindex) != 2 { // recent_days (reset), skip_folders; index.worktrees keeps the user's value
		t.Errorf("diff: changed %v reindex %v", changed, reindex)
	}
	if _, err := FlagLayer(ScopeRepo, []string{"nope=1"}); err == nil {
		t.Error("unknown flag key accepted")
	}
}
