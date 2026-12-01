package integration

import (
	"encoding/json/v2"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
)

// identityEnv is one scenario's repository: cold-indexed, registered, with the scenario's seed loaded.
type identityEnv struct {
	*m3env.Env
	asOf time.Time
}

func parseTime(t *testing.T, s string) time.Time {
	t.Helper()
	v, err := time.Parse(time.RFC3339, s)
	storetest.NoErr(t, err, "as_of")
	return v
}

func openIdentity(t *testing.T, root, scenario string) *identityEnv {
	t.Helper()
	ex := expect.Load(t, "small")
	asOf := parseTime(t, ex.AsOf)
	e := m3env.Open(t, root, m3env.Options{ParseTimeout: parseTimeout, WithLedger: true, Clock: clock.Fixed(asOf)})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")
	_, err := ledgerseed.Load(t.Context(), e.Files.Ledger(), expect.SeedPath(t, scenario),
		ledgerseed.Target{RepoID: e.ID, Org: e.Registered.OrgID})
	storetest.NoErr(t, err, "ledgerseed.Load")
	return &identityEnv{Env: e, asOf: asOf}
}

// docs returns the document reader and the default snapshot's key.
func (e *identityEnv) docs(t *testing.T) (*recindex.Documents, store.SnapshotKey) {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	d, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	snaps := pageAll(t, "Snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return e.Index(t).Snapshots(t.Context(), p)
	})
	for i := range snaps {
		if snaps[i].Default {
			return d, snaps[i].Key
		}
	}
	t.Fatal("no default snapshot")
	return nil, store.SnapshotKey{}
}

func (e *identityEnv) liveUID(t *testing.T, path string) core.DocUID {
	t.Helper()
	d, key := e.docs(t)
	rec, err := d.DocumentAt(t.Context(), key, repoPath(t, path))
	storetest.NoErr(t, err, "DocumentAt "+path)
	return rec.Doc
}

func repoPath(t *testing.T, s string) core.RepoPath {
	t.Helper()
	p, err := core.ParseRepoPath(s)
	storetest.NoErr(t, err, "ParseRepoPath")
	return p
}

func docUID(t *testing.T, s string) core.DocUID {
	t.Helper()
	u, err := core.ParseDocUID(s)
	storetest.NoErr(t, err, "ParseDocUID")
	return u
}

// judgmentDocIDs returns the document id of each judgment row the scenario's seed holds (finding states,
// verifications, document overrides, refutations with a source document), one entry per row, and asserts that the
// ledger still holds that many judgment rows for the repository (a finding state names its document only through
// the seed, its fingerprint is opaque to the ledger).
func (e *identityEnv) judgmentDocIDs(t *testing.T, scenario string) []string {
	t.Helper()
	data, err := os.ReadFile(expect.SeedPath(t, scenario))
	storetest.NoErr(t, err, "read seed")
	var seed struct {
		Findings []struct {
			DocID string `json:"doc_id"`
		} `json:"finding_states"`
		Verifications []struct {
			DocID string `json:"doc_id"`
		} `json:"verifications"`
		Overrides []struct {
			DocID string `json:"doc_id"`
		} `json:"doc_overrides"`
		Refutations []struct {
			DocID *string `json:"source_doc_id"`
		} `json:"refutations"`
	}
	storetest.NoErr(t, json.Unmarshal(data, &seed), "parse seed")
	var out []string
	for _, r := range seed.Findings {
		out = append(out, r.DocID)
	}
	for _, r := range seed.Verifications {
		out = append(out, r.DocID)
	}
	for _, r := range seed.Overrides {
		out = append(out, r.DocID)
	}
	for _, r := range seed.Refutations {
		if r.DocID != nil {
			out = append(out, *r.DocID)
		}
	}
	var inLedger int
	storetest.NoErr(t, e.Files.Ledger().Readers().QueryRowContext(t.Context(), `
		SELECT (SELECT count(*) FROM finding_states WHERE repo_id = ?1) + (SELECT count(*) FROM verifications WHERE repo_id = ?1)
		+ (SELECT count(*) FROM doc_overrides WHERE repo_id = ?1) + (SELECT count(*) FROM refutations WHERE repo_id = ?1)`,
		e.ID.String()).Scan(&inLedger), "count judgments")
	if inLedger != len(out) {
		t.Fatalf("ledger holds %d judgment rows, the seed has %d", inLedger, len(out))
	}
	return out
}

func (e *identityEnv) aliases(t *testing.T) []store.Alias {
	t.Helper()
	return pageAll(t, "Aliases", func(p store.Page) ([]store.Alias, store.Cursor, error) {
		return e.Ledger.Aliases(t.Context(), e.ID, p)
	})
}

// check asserts the expected alias row of the scenario and that all of its judgments follow it.
func (e *identityEnv) check(t *testing.T, want *expect.Alias) {
	t.Helper()
	var d struct {
		Path        string `json:"path"`
		CanonicalID string `json:"canonical_doc_id"`
	}
	storetest.NoErr(t, json.Unmarshal(want.Details, &d), "alias details")
	live := e.liveUID(t, d.Path)
	if d.CanonicalID != "" && live.String() != d.CanonicalID {
		t.Errorf("live uid of %s = %s, expectation says %s", d.Path, live, d.CanonicalID)
	}
	from := docUID(t, want.FromID)
	var rows []store.Alias
	for _, a := range e.aliases(t) {
		if a.Doc == from {
			rows = append(rows, a)
		}
	}
	if len(rows) != 1 {
		t.Fatalf("%d alias rows for %s, want 1 (all rows %v)", len(rows), from, e.aliases(t))
	}
	a := rows[0]
	if string(a.Reason) != want.Reason || string(a.Method) != want.Method {
		t.Errorf("alias %s: reason %q method %q, want %q and %q", from, a.Reason, a.Method, want.Reason, want.Method)
	}
	if a.Canonical != live {
		t.Errorf("alias %s -> %s, want the live uid %s of %s", from, a.Canonical, live, d.Path)
	}
	ids := e.judgmentDocIDs(t, want.Scenario)
	if len(ids) != want.Judgments {
		t.Fatalf("%d judgment rows in the ledger, want %d", len(ids), want.Judgments)
	}
	survived := 0
	for _, id := range ids {
		got, err := e.Ledger.Resolve(t.Context(), e.ID, docUID(t, id))
		storetest.NoErr(t, err, "Resolve")
		if got == live {
			survived++
		}
	}
	t.Logf("judgments surviving: %d/%d", survived, want.Judgments)
	if survived != want.Judgments {
		t.Errorf("%d of %d judgments resolve to %s", survived, want.Judgments, live)
	}
	orph, err := e.Ledger.Orphans(t.Context(), e.ID, e.liveUIDs(t))
	storetest.NoErr(t, err, "Orphans")
	if len(orph) != 0 {
		t.Errorf("orphans %v, want none", orph)
	}
}

func (e *identityEnv) liveUIDs(t *testing.T) func(yield func(core.DocUID) bool) {
	t.Helper()
	d, key := e.docs(t)
	recs := pageAll(t, "SnapshotDocuments", func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return d.SnapshotDocuments(t.Context(), key, p)
	})
	return func(yield func(core.DocUID) bool) {
		for i := range recs {
			if !yield(recs[i].Doc) {
				return
			}
		}
	}
}

func TestM3bHistoryRewrites(t *testing.T) {
	ex := expect.Load(t, "small")
	for _, scenario := range []string{"squashMergeAgentBranch", "rebaseAgentBranch", "filterRepoRewrite", "shallowThenUnshallow"} {
		rows := ex.Aliases(expect.Match{Scenario: scenario})
		if len(rows) != 1 {
			t.Fatalf("%s: %d expected aliases, want 1", scenario, len(rows))
		}
		want := rows[0]
		t.Run(scenario, func(t *testing.T) {
			t.Parallel()
			names := []string{want.Repo}
			if scenario == "shallowThenUnshallow" {
				names = append(names, "telltale")
			}
			sb := testsupport.Sandbox(t, "small", names...)
			e := openIdentity(t, filepath.Join(sb, want.Repo), scenario)
			if scenario == "shallowThenUnshallow" {
				var d struct {
					Path string `json:"path"`
				}
				storetest.NoErr(t, json.Unmarshal(want.Details, &d), "details")
				if got := e.liveUID(t, d.Path); got != docUID(t, want.FromID) {
					t.Fatalf("shallow clone: live uid of %s = %s, want the seed's boundary id %s", d.Path, got, want.FromID)
				}
				testsupport.ScratchGit(t, e.Root, "remote", "set-url", "origin", filepath.Join(sb, "telltale"))
				testsupport.ScratchGit(t, e.Root, "fetch", "--unshallow", "origin")
				storetest.NoErr(t, e.Pipeline.Apply(t.Context(), change.Job{Kind: change.GitMetadata, Lane: change.P1}), "Apply")
			}
			res, err := e.Pipeline.Reattach(t.Context(), e.asOf)
			storetest.NoErr(t, err, "Reattach")
			t.Logf("reattach: %d attached, %d ties, %d orphans", len(res.Attached), len(res.Ties), len(res.Orphans))
			e.check(t, &want)
		})
	}
}

func TestM3bRenameRewriteLineage(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests (go test's 10 min limit)
	ex := expect.Load(t, "small")
	rows := ex.Docs(expect.Match{Scenario: "renameRewrite"})
	if len(rows) != 1 {
		t.Fatalf("%d renameRewrite docs, want 1", len(rows))
	}
	var d struct {
		From string `json:"lineage_from"`
		Via  string `json:"lineage_via"`
	}
	storetest.NoErr(t, json.Unmarshal(rows[0].Details, &d), "details")
	sb := testsupport.Sandbox(t, "small", "telltale")
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{ParseTimeout: parseTimeout, Clock: clock.Fixed(parseTime(t, ex.AsOf))})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")
	ie := &identityEnv{Env: e}
	uid := ie.liveUID(t, rows[0].Path)
	docs, _ := ie.docs(t)
	paths, err := docs.Paths(t.Context(), uid)
	storetest.NoErr(t, err, "Paths")
	// The document keeps its old path (added) and moved to the new one in the same commit, by the heuristic.
	oldIdx := slices.IndexFunc(paths, func(p store.DocumentPath) bool { return p.Path.String() == d.From })
	newIdx := slices.IndexFunc(paths, func(p store.DocumentPath) bool {
		return p.Path.String() == rows[0].Path && string(p.Via) == d.Via
	})
	if oldIdx < 0 || newIdx < 0 {
		t.Fatalf("%s (uid %s) has paths %+v, want %s and %s via %s", rows[0].Path, uid, paths, d.From, rows[0].Path, d.Via)
	}
	if paths[oldIdx].To != paths[newIdx].From || paths[newIdx].From.IsZero() {
		t.Errorf("rename not in one commit: %s ends at %q, %s starts at %q", d.From, paths[oldIdx].To, rows[0].Path, paths[newIdx].From)
	}
	rec, err := docs.Document(t.Context(), uid)
	storetest.NoErr(t, err, "Document")
	t.Logf("%s: uid %s, basis %s, %d paths", rows[0].Path, uid, rec.Basis, len(paths))
}

func TestM3bAgentBurst(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests (go test's 10 min limit)
	ex := expect.Load(t, "small")
	cl := ex.Clusters(expect.Match{Scenario: "agentBurst", Kind: "doc_burst"})
	if len(cl) != 1 {
		t.Fatalf("%d doc_burst clusters, want 1", len(cl))
	}
	var d struct {
		Agent  string `json:"agent_kind"`
		Window int    `json:"window_minutes_at_most"`
		Count  int    `json:"doc_count"`
	}
	storetest.NoErr(t, json.Unmarshal(cl[0].Details, &d), "details")
	wantKind, ok := agentkind.Parse(d.Agent)
	if !ok {
		t.Fatalf("fixture agent kind %q does not parse", d.Agent)
	}
	sb := testsupport.Sandbox(t, "small", "telltale")
	e := m3env.Open(t, filepath.Join(sb, "telltale"), m3env.Options{ParseTimeout: parseTimeout, Clock: clock.Fixed(parseTime(t, ex.AsOf))})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")
	ie := &identityEnv{Env: e}
	docs, _ := ie.docs(t)
	bursts := pageAll(t, "Bursts", func(p store.Page) ([]store.BurstRecord, store.Cursor, error) { return docs.Bursts(t.Context(), p) })

	want := map[core.DocUID]string{}
	for _, m := range cl[0].Members {
		want[ie.liveUID(t, m)] = m
	}
	var match []store.BurstRecord
	for _, b := range bursts {
		for _, m := range b.Members {
			if _, in := want[m.Doc]; in {
				match = append(match, b)
				break
			}
		}
	}
	if len(match) != 1 {
		t.Fatalf("%d bursts hold the expected docs, want 1 (all bursts: %d)", len(match), len(bursts))
	}
	b := match[0]
	got := map[core.DocUID]bool{}
	for _, m := range b.Members {
		got[m.Doc] = true
	}
	if len(got) != len(want) || len(got) != d.Count {
		t.Errorf("burst has %d docs, want the %d expected ones", len(got), len(want))
	}
	for u, path := range want {
		if !got[u] {
			t.Errorf("%s is not in the burst", path)
		}
		rec, err := docs.Document(t.Context(), u)
		storetest.NoErr(t, err, "Document "+path)
		if rec.CreatedByAgent == "" {
			t.Errorf("%s: created_by_agent is not set", path)
		}
	}
	if b.AgentKind != wantKind {
		t.Errorf("burst agent %q, want %q", b.AgentKind, wantKind)
	}
	if span := b.Ended.Sub(b.Started); span > time.Duration(d.Window)*time.Minute {
		t.Errorf("burst spans %s, want at most %d minutes", span, d.Window)
	}
	t.Logf("burst %s: %d docs, %s, %s", b.ID, len(got), b.AgentKind, b.Ended.Sub(b.Started))
}
