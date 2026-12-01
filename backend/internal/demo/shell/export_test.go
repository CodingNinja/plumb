package shell

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"flag"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"testing/synctest"
	"time"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/host/hosttest"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// TestExport writes (go test ./internal/demo/shell -run TestExport -update) or checks fixtures-demo/responses/shell
// and fixtures-demo/events/shell: the shell's answers and event scripts for M7a's daemon-free tests.
func TestExport(t *testing.T) {
	w := hosttest.World(t)
	tell, _ := w.RepoByName("telltale")
	spec := &host.ExportSpec{Area: Name, Calls: exportCalls(w), Events: exportEvents(w, tell), Session: hosttest.Session()}
	cfg := host.Config{Events: host.DefaultEventInterval, World: w}
	var files map[string][]byte
	synctest.Test(t, func(t *testing.T) {
		spec.NewHost = func() (*host.Host, error) {
			c := cfg
			return host.New(&c, New())
		}
		var err error
		if files, err = host.Export(t.Context(), spec); err != nil {
			t.Fatal(err)
		}
	})
	files["events/"+Name+"/notifications/week.jsonl"] = weekExport(t)
	checkExport(t, files)
}

// checkExport is hosttest.Export's second half, which cannot be reused: it owns events/shell/ and would call the
// week file (built by weekExport, outside host.Export) extra. With -update it rewrites the area's committed
// files; otherwise it fails naming the first missing, stale or extra one.
func checkExport(t *testing.T, files map[string][]byte) {
	t.Helper()
	dir := hosttest.Dir(t)
	owned := []string{"responses/" + Name, "events/" + Name}
	if f := flag.Lookup("update"); f != nil && f.Value.String() == "true" {
		for _, top := range owned {
			//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
			if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(top))); err != nil {
				t.Fatal(err)
			}
		}
		for _, name := range slices.Sorted(maps.Keys(files)) {
			p := filepath.Join(dir, filepath.FromSlash(name))
			//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
			if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
				t.Fatal(err)
			}
			//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
			if err := os.WriteFile(p, files[name], 0o600); err != nil {
				t.Fatal(err)
			}
		}
		return
	}
	committed := map[string]bool{}
	fsys := os.DirFS(dir)
	for _, top := range owned {
		err := fs.WalkDir(fsys, top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			committed[p] = true
			return nil
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		got, err := fs.ReadFile(fsys, name)
		switch {
		case err != nil:
			t.Fatalf("fixtures-demo/%s is missing; run go test -run %s -update", name, t.Name())
		case !bytes.Equal(got, files[name]):
			t.Fatalf("fixtures-demo/%s is stale; run go test -run %s -update", name, t.Name())
		}
	}
	for _, name := range slices.Sorted(maps.Keys(committed)) {
		if _, ok := files[name]; !ok {
			t.Fatalf("fixtures-demo/%s is no longer exported; run go test -run %s -update", name, t.Name())
		}
	}
}

// weekHeader is line 1 of notifications/week.jsonl (decisions/m7a-02-week-export.md).
type weekHeader struct {
	AsOf       time.Time       `json:"as_of"`
	Step       string          `json:"step"`
	Days       int             `json:"days"`
	Caps       weekCaps        `json:"caps"`
	QuietStart []weekQuietLine `json:"quiet_start"`
}

type weekCaps struct {
	PerRepoDay  int `json:"per_repo_day"`
	OverallDay  int `json:"overall_day"`
	PerRuleHour int `json:"per_rule_hour"`
	DigestsDay  int `json:"digests_day"`
}

type weekQuietLine struct {
	RepoID string    `json:"repo_id"`
	Until  time.Time `json:"until"`
}

// weekTotals is the last line: per UTC day, how many candidates the policy refused (they roll into the digest).
type weekTotals struct {
	RolledIntoDigest map[string]int `json:"rolled_into_digest"`
}

// weekExport runs the timer at 30 s steps for seven days and a minute on the demo clock and returns
// notifications/week.jsonl: the header, every notification posted in posted order (the ones before as_of that the
// caps already count, the one at as_of, the real-time ones and the daily summaries), then the totals line.
func weekExport(t *testing.T) []byte {
	t.Helper()
	const step = 30 * time.Second
	var out bytes.Buffer
	line := func(v any) {
		b, err := json.Marshal(v, json.Deterministic(true))
		if err != nil {
			t.Fatal(err)
		}
		out.Write(b)
		out.WriteByte('\n')
	}
	synctest.Test(t, func(t *testing.T) {
		a, stop := timerRig(t, step)
		defer stop()
		time.Sleep(7*24*time.Hour + time.Minute)
		synctest.Wait()
		a.mu.Lock()
		defer a.mu.Unlock()
		asOf := a.w.Manifest.AsOf
		head := weekHeader{
			AsOf: asOf.UTC(), Step: step.String(), Days: 7, QuietStart: []weekQuietLine{},
			Caps: weekCaps{PerRepoDay: capPerRepoDay, OverallDay: capOverallDay, PerRuleHour: 1, DigestsDay: 1},
		}
		for i := range a.w.Repos {
			if q := a.w.Repos[i].QuietStart; q != nil && !q.Over {
				head.QuietStart = append(head.QuietStart, weekQuietLine{RepoID: a.w.Repos[i].ID, Until: asOf.Add(time.Duration(q.Of-q.Day+1) * dayLen).UTC()})
			}
		}
		line(head)
		l := &a.st.ledger
		all := slices.Clone(l.posted)
		for i := range l.history {
			n := &l.history[i]
			all = append(all, a.posted(n, n.At.UTC()))
		}
		slices.SortStableFunc(all, func(x, y gen.NotificationPosted) int { return x.PostedAt.Compare(y.PostedAt) })
		for i := range all {
			all[i].PostedAt = all[i].PostedAt.UTC()
			if err := all[i].Validate(); err != nil {
				t.Errorf("notification %s invalid: %v", all[i].NotificationID, err)
			}
			line(&all[i])
		}
		line(weekTotals{RolledIntoDigest: l.refused})
	})
	if out.Len() > 200<<10 {
		t.Fatalf("week export is %d bytes, over 200 KB", out.Len())
	}
	return out.Bytes()
}

func exportCalls(w *world.World) []host.Call {
	calls := []host.Call{{Method: gen.MethodReposList, Name: "all"}}
	scope := func(r *world.Repo) map[string]any {
		return map[string]any{"repo_id": r.ID, "kind": "default", "name": r.DefaultBranch}
	}
	calls = append(calls, host.Call{Method: gen.MethodTodayGet, Name: "all"}, host.Call{Method: gen.MethodTodayList, Params: map[string]any{"section": "needs_you"}, Name: "all-needs_you"})
	for i := range w.Repos {
		r := &w.Repos[i]
		calls = append(calls,
			host.Call{Method: gen.MethodReposSummary, Params: map[string]any{"scope": scope(r)}, Name: r.Name},
			host.Call{Method: gen.MethodScopesList, Params: map[string]any{"repo_id": r.ID}, Name: r.Name},
			host.Call{Method: gen.MethodTodayGet, Params: map[string]any{"repo_id": r.ID}, Name: r.Name},
			host.Call{Method: gen.MethodFindingsList, Params: map[string]any{"scope": scope(r), "limit": 50}, Name: r.Name + "-page1"},
		)
		for _, sec := range []string{"needs_you", "later", "resolved"} {
			calls = append(calls, host.Call{Method: gen.MethodTodayList, Params: map[string]any{"repo_id": r.ID, "section": sec, "limit": 50}, Name: r.Name + "-" + sec})
		}
	}
	calls = append(calls,
		host.Call{Method: gen.MethodScopesList, Params: map[string]any{"repo_id": "r_missing"}, Name: "unknown-repo"},
		host.Call{Method: gen.MethodFindingsGet, Params: map[string]any{"finding_id": "f_missing"}, Name: "unknown-finding"},
	)
	seen := map[string]bool{}
	for i := range w.Items {
		if id := w.Items[i].FindingID; id != "" && !seen[id] {
			seen[id] = true
			calls = append(calls, host.Call{Method: gen.MethodFindingsGet, Params: map[string]any{"finding_id": id}, Name: id})
		}
	}
	return calls
}

func exportEvents(w *world.World, tell *world.Repo) []host.EventRun {
	var first world.Item
	for i := range w.Items {
		if it := &w.Items[i]; it.RepoID == tell.ID && it.FindingID != "" && it.Section == world.SectionNeedsYou {
			first = *it
			break
		}
	}
	judged := map[string]any{"finding_ids": []string{first.FindingID}, "state": "dismissed", "extent": "item", "_meta": map[string]any{"idempotency_key": "export-1"}}
	return []host.EventRun{
		{Name: "climb", Topic: gen.TopicIndexProgress, Params: &gen.IndexProgressTopicParams{}, Events: 6},
		{Name: "session", Topic: gen.TopicAgentsActivity, Params: &gen.AgentsActivityTopicParams{RepoID: tell.ID}, Events: 5},
		{Name: "digest", Topic: gen.TopicNotifications, Params: &gen.NotificationsTopicParams{}, Events: 3},
		{
			Name: "triage", Topic: gen.TopicToday, Params: &gen.TodayTopicParams{RepoID: tell.ID}, Events: 2,
			Calls: []host.Call{{Method: gen.MethodFindingsSetState, Params: judged}},
		},
		{
			Name: "pause", Topic: gen.TopicRepos, Params: &gen.ReposTopicParams{}, Events: 1,
			Calls: []host.Call{{Method: gen.MethodReposSetWatching, Params: map[string]any{"repo_id": tell.ID, "paused": true, "_meta": map[string]any{"idempotency_key": "export-2"}}}},
		},
	}
}
