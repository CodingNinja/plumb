// Package m4env indexes a fixture repository cold with derive (every registered engine, or a catalogue the test
// chooses) at a fixed as_of, optionally over a seeded ledger, and reads back what the engines wrote: findings,
// document classification and scores, topic clusters and the dumps. It builds on m3env and is test support: every
// function takes the *testing.T and fails or skips it, and nothing here is used by production code. The readers
// read the default snapshot, or the indexed folder's working copy when Options.WorkingCopy is set ("the default
// snapshot" below means whichever Key returns). OpenDir indexes a folder a test built itself.
package m4env

import (
	"bytes"
	"cmp"
	"encoding/json/v2"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/indexer/content"
	"plumb.app/backend/internal/indexer/derive"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/store/storetest/ledgerseed"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
)

// DefaultAsOf is the as_of of the fixture expectations (expectations.json "as_of").
var DefaultAsOf = time.Date(2026, time.November, 1, 0, 0, 0, 0, time.UTC)

// DefaultParseTimeout bounds one adapter extraction: generous, because tests run under -race on a loaded machine.
const DefaultParseTimeout = 2 * time.Minute

// Options configure Open. Every field is optional.
type Options struct {
	// AsOf is the frozen as_of of every L2 pass and the pipeline's clock; zero means DefaultAsOf.
	AsOf time.Time
	// LedgerSeed names a fixture ledger seed (fixtures/entropy-small/ledger-seed/<name>.json) loaded before the cold
	// run; "" means an empty ledger. The repository is always registered in the ledger.
	LedgerSeed string
	// NoEvidenceCheck turns off the runner's check for findings without evidence after every engine (invariant #8),
	// which is on by default.
	NoEvidenceCheck bool
	// Catalogue is the engines to derive with; nil means derive.Catalogue(), every registered engine.
	Catalogue []derive.Engine
	// Selector chooses the adapters; nil means the built-in adapter registry.
	Selector content.Selector
	// Subdir is a directory inside the repository folder to index instead of the folder itself, for a bare
	// repository with worktrees (fixture bareWithWorktrees: "main"); "" means the folder.
	Subdir string
	// Prepare, when set, edits the Sandbox copy of the repository (root is the indexed folder) before it is indexed:
	// a test adds documents here. A call with Prepare or Seed gets its own cold index (the cache is skipped).
	Prepare func(t *testing.T, root string)
	// Seed, when set, writes ledger rows after the ledger seed is loaded and before the cold run.
	Seed func(t *testing.T, m *m3env.Env)
	// WorkingCopy makes the readers (Findings, Doc, Label, Dump, ...) read the snapshot of the indexed folder's own
	// working copy (worktree snapshot named by Root) instead of the default snapshot. Use it when the folder has a
	// branch checked out that is not the default branch.
	WorkingCopy bool
}

// Env is one fixture repository indexed cold with derive.
type Env struct {
	*m3env.Env
	// Pipeline is the derive-wired pipeline (m3env's own pipeline, which the Env embeds, is not used).
	Pipeline *pipeline.Pipeline
	asOf     atomic.Int64
	// workingCopy is Options.WorkingCopy: Key returns the working copy's snapshot, not the default.
	workingCopy bool
}

type cacheKey struct {
	t                    *testing.T
	profile, repo, seed  string
	asOf                 int64
	noCheck, defaultCat  bool
	catalogue, selectorP string
	subdir               string
	workingCopy          bool
}

var (
	cacheMu sync.Mutex
	cache   = map[cacheKey]*Env{}
)

// Open copies fixtures/entropy-<profile>/<repo> into a Sandbox, registers it, loads the ledger seed, builds the
// pipeline with derive and runs Cold. A second Open with the same t and arguments returns the same Env, so the
// subtests of one test function share one cold index (pass the test function's t, not a subtest's). It skips the
// test when the fixture is missing (fails with PLUMB_REQUIRE_FIXTURES=1).
func Open(t *testing.T, profile, repo string, o Options) *Env { //nolint:gocritic // hugeParam: an Options literal.
	t.Helper()
	if o.AsOf.IsZero() {
		o.AsOf = DefaultAsOf
	}
	key := cacheKey{
		t: t, profile: profile, repo: repo, seed: o.LedgerSeed, asOf: o.AsOf.UnixMilli(), noCheck: o.NoEvidenceCheck,
		defaultCat: o.Catalogue == nil, catalogue: fmt.Sprintf("%p", o.Catalogue), selectorP: fmt.Sprintf("%p", o.Selector), subdir: o.Subdir,
		workingCopy: o.WorkingCopy,
	}
	if o.Prepare != nil || o.Seed != nil {
		return open(t, profile, repo, o)
	}
	cacheMu.Lock()
	defer cacheMu.Unlock()
	if e, ok := cache[key]; ok {
		return e
	}
	e := open(t, profile, repo, o)
	cache[key] = e
	t.Cleanup(func() {
		cacheMu.Lock()
		delete(cache, key)
		cacheMu.Unlock()
	})
	return e
}

func open(t *testing.T, profile, repo string, o Options) *Env { //nolint:gocritic // hugeParam: as Open.
	t.Helper()
	return openRoot(t, filepath.Join(testsupport.Sandbox(t, profile, repo), repo, o.Subdir), o)
}

// OpenDir is Open over a folder the test built itself (a repository made with git in t.TempDir(), not an entropy
// fixture): it registers root, loads the ledger seed, builds the pipeline with derive and runs Cold. Nothing is
// copied, so Prepare edits root in place; Subdir is ignored. Each call indexes afresh (no cache).
func OpenDir(t *testing.T, root string, o Options) *Env { //nolint:gocritic // hugeParam: an Options literal.
	t.Helper()
	if o.AsOf.IsZero() {
		o.AsOf = DefaultAsOf
	}
	return openRoot(t, root, o)
}

func openRoot(t *testing.T, root string, o Options) *Env { //nolint:gocritic // hugeParam: as Open.
	t.Helper()
	if o.Prepare != nil {
		o.Prepare(t, root)
	}
	clk := clock.Fixed(o.AsOf)
	m3 := m3env.Open(t, root, m3env.Options{Selector: o.Selector, Clock: clk, WithLedger: true, ParseTimeout: DefaultParseTimeout})
	if o.LedgerSeed != "" {
		_, err := ledgerseed.Load(t.Context(), m3.Files.Ledger(), expect.SeedPath(t, o.LedgerSeed),
			ledgerseed.Target{RepoID: m3.ID, Org: m3.Registered.OrgID})
		storetest.NoErr(t, err, "ledgerseed.Load "+o.LedgerSeed)
	}
	if o.Seed != nil {
		o.Seed(t, m3)
	}
	e := &Env{Env: m3, workingCopy: o.WorkingCopy}
	e.asOf.Store(o.AsOf.UnixMilli())
	sel := o.Selector
	if sel == nil {
		var err error
		sel, err = pipeline.DefaultSelector()
		storetest.NoErr(t, err, "DefaultSelector")
	}
	var err error
	e.Pipeline, err = pipeline.New(pipeline.Deps{
		RepoID: m3.ID, Source: m3.Source, Files: m3.Files, Selector: sel, Clock: clk, ParseTimeout: DefaultParseTimeout,
		AsOf: e.asOf.Load, Catalogue: o.Catalogue, CheckEvidence: !o.NoEvidenceCheck,
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")
	return e
}

// Suppressed returns the paths of the default snapshot's findings of rule that a ledger suppression covers (the
// suppression_matches rows), sorted.
func (e *Env) Suppressed(t *testing.T, rule string) []string {
	t.Helper()
	_, _, finds, key := e.db(t)
	matches := all(t, "SuppressionMatches", func(p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
		return finds.SuppressionMatches(t.Context(), key, p)
	})
	covered := map[string]bool{}
	for i := range matches {
		covered[matches[i].Fingerprint] = true
	}
	var out []string
	fs := e.Findings(t, rule)
	for i := range fs {
		if covered[fs[i].Fingerprint] {
			out = append(out, fs[i].Path)
		}
	}
	slices.Sort(out)
	return out
}

// AsOf returns the as_of the next L2 pass uses.
func (e *Env) AsOf() time.Time { return time.UnixMilli(e.asOf.Load()).UTC() }

// SetAsOf changes the as_of of later L2 passes (a day-boundary tick); call Pipeline.DeriveL2 to re-derive.
func (e *Env) SetAsOf(at time.Time) { e.asOf.Store(at.UnixMilli()) }

// index returns the records/index stores over the repository's current index database.
func (e *Env) db(t *testing.T) (*recindex.Documents, *recindex.Scores, *recindex.Findings, store.SnapshotKey) {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	docs, err := recindex.NewDocuments(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewDocuments")
	scores, err := recindex.NewScores(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewScores")
	finds, err := recindex.NewFindings(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewFindings")
	return docs, scores, finds, e.Key(t)
}

// Key returns the snapshot the readers use: the working copy's (Options.WorkingCopy) or the default snapshot's.
func (e *Env) Key(t *testing.T) store.SnapshotKey {
	t.Helper()
	if e.workingCopy {
		return e.WorkingCopy()
	}
	return e.Default(t)
}

// WorkingCopy returns the key of the snapshot of the indexed folder's own working copy (what is checked out there,
// with uncommitted edits).
func (e *Env) WorkingCopy() store.SnapshotKey {
	return store.SnapshotKey{Kind: store.SnapshotWorktree, Name: e.Root}
}

// Default returns the default snapshot's key.
func (e *Env) Default(t *testing.T) store.SnapshotKey {
	t.Helper()
	snaps := all(t, "Snapshots", func(p store.Page) ([]store.Snapshot, store.Cursor, error) {
		return e.Index(t).Snapshots(t.Context(), p)
	})
	for i := range snaps {
		if snaps[i].Default {
			return snaps[i].Key
		}
	}
	t.Fatal("m4env: no default snapshot")
	return store.SnapshotKey{}
}

func all[T any](t *testing.T, what string, page func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var out []T
	p := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := page(p)
		storetest.NoErr(t, err, what)
		out = append(out, rows...)
		if next == "" {
			return out
		}
		p.Cursor = next
	}
}

// Finding is one finding of the default snapshot as tests compare it.
type Finding struct {
	Fingerprint string
	Rule        string
	State       string
	Severity    string
	Title       string
	Path        string
	Line        int
	Evidence    int
	// Basis is the finding's basis ("observed", "inferred", ...).
	Basis string
	// Suggestion is the explanation's suggestion ("" when it has none).
	Suggestion string
	// Explanation is the finding's explanation JSON.
	Explanation string
}

// Findings returns the default snapshot's findings of rule (a stored rule id such as "integrity.broken_link@1";
// "" for every rule), sorted by path, line and fingerprint.
func (e *Env) Findings(t *testing.T, rule string) []Finding {
	t.Helper()
	_, _, finds, key := e.db(t)
	var f store.FindingFilter
	if rule != "" {
		f.Rules = []string{rule}
	}
	recs := all(t, "Findings", func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return finds.Findings(t.Context(), key, f, p)
	})
	out := make([]Finding, len(recs))
	for i := range recs {
		r := &recs[i]
		out[i] = Finding{
			Fingerprint: r.Fingerprint, Rule: r.Rule.String(), State: r.DefaultState, Severity: string(r.Severity),
			Title: r.Title, Path: r.Subject.Path, Line: r.Subject.Line, Evidence: len(r.Evidence),
			Basis: string(r.Basis), Explanation: r.Explanation,
		}
		var expl struct {
			Suggestion string `json:"suggestion"`
		}
		if json.Unmarshal([]byte(r.Explanation), &expl) == nil {
			out[i].Suggestion = expl.Suggestion
		}
	}
	slices.SortFunc(out, func(a, b Finding) int {
		return cmp.Or(cmp.Compare(a.Path, b.Path), cmp.Compare(a.Line, b.Line), cmp.Compare(a.Fingerprint, b.Fingerprint))
	})
	return out
}

// DocView is one document of the default snapshot: its L1 classification and its L2 scores.
type DocView struct {
	Doc            core.DocUID
	Classification store.DocClassification
	Scores         store.DocScoreRecord
}

// Doc returns the document at path in the default snapshot; it fails the test when there is none.
func (e *Env) Doc(t *testing.T, path string) DocView {
	t.Helper()
	docs, scores, _, key := e.db(t)
	p, err := core.ParseRepoPath(path)
	storetest.NoErr(t, err, "ParseRepoPath "+path)
	rec, err := docs.DocumentAt(t.Context(), key, p)
	storetest.NoErr(t, err, "DocumentAt "+path)
	v := DocView{Doc: rec.Doc}
	cls := all(t, "Classifications", func(p store.Page) ([]store.DocClassification, store.Cursor, error) {
		return scores.Classifications(t.Context(), key, p)
	})
	for i := range cls {
		if cls[i].Doc == rec.Doc {
			v.Classification = cls[i]
		}
	}
	sc := all(t, "DocScores", func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return scores.DocScores(t.Context(), key, p)
	})
	for i := range sc {
		if sc[i].Doc == rec.Doc {
			v.Scores = sc[i]
		}
	}
	return v
}

// Clusters returns the default snapshot's topic clusters, as the store orders them.
func (e *Env) Clusters(t *testing.T) []store.TopicCluster {
	t.Helper()
	_, scores, _, key := e.db(t)
	return all(t, "TopicClusters", func(p store.Page) ([]store.TopicCluster, store.Cursor, error) {
		return scores.TopicClusters(t.Context(), key, p)
	})
}

// Dump returns the dump of layers (L1 when none is given): for L1 the IndexDumper's byte-for-byte L1 dump, for L2
// the findings summary of the default snapshot (one line per finding sorted by fingerprint: rule, severity, state
// and its sorted evidence refs, then meta.as_of and ledger_hash). L2 is compared as the same findings, never byte
// for byte over every L2 table (PO 2026-11-26).
func (e *Env) Dump(t *testing.T, layers ...store.DumpLayer) string {
	t.Helper()
	if len(layers) == 0 {
		layers = []store.DumpLayer{store.DumpL1}
	}
	var b strings.Builder
	for _, l := range layers {
		switch l {
		case store.DumpL1:
			var w bytes.Buffer
			e.DumpTo(t, &w)
			b.Write(w.Bytes())
		case store.DumpL2:
			b.WriteString(e.findingsSummary(t))
		default:
			t.Fatalf("m4env: unknown dump layer %q", l)
		}
	}
	return b.String()
}

func (e *Env) findingsSummary(t *testing.T) string {
	t.Helper()
	_, scores, finds, key := e.db(t)
	recs := all(t, "Findings", func(p store.Page) ([]store.FindingRecord, store.Cursor, error) {
		return finds.Findings(t.Context(), key, store.FindingFilter{}, p)
	})
	slices.SortFunc(recs, func(a, b store.FindingRecord) int { return cmp.Compare(a.Fingerprint, b.Fingerprint) })
	var b strings.Builder
	for i := range recs {
		r := &recs[i]
		refs := make([]string, len(r.Evidence))
		for j := range r.Evidence {
			ev := &r.Evidence[j]
			refs[j] = fmt.Sprintf("%s|%s|%s|%s|%s|%d-%d", ev.Kind, ev.Path, ev.ContentOID, ev.CommitOID, ev.SymbolKey,
				ev.StartLine, ev.EndLine)
		}
		slices.Sort(refs)
		fmt.Fprintf(&b, "finding %s %s %s %s [%s]\n", r.Fingerprint, r.Rule, r.Severity, r.DefaultState, strings.Join(refs, " "))
	}
	meta, err := scores.RunMeta(t.Context(), key)
	storetest.NoErr(t, err, "RunMeta")
	fmt.Fprintf(&b, "meta as_of=%d ledger_hash=%s\n", meta.AsOf.UnixMilli(), meta.LedgerHash)
	return b.String()
}

// Label is the authority label and lifecycle of one document of the default snapshot.
type Label = recindex.DocLabels

// Label returns the labels of the document at path in the default snapshot; it fails the test when there is none.
func (e *Env) Label(t *testing.T, path string) Label {
	t.Helper()
	_, scores, _, key := e.db(t)
	p, err := core.ParseRepoPath(path)
	storetest.NoErr(t, err, "ParseRepoPath "+path)
	l, err := scores.DocLabels(t.Context(), key, p)
	storetest.NoErr(t, err, "Label "+path)
	return l
}

// WithoutEvidence returns how many findings of the default snapshot have no evidence row (invariant #8; always 0).
func (e *Env) WithoutEvidence(t *testing.T) int {
	t.Helper()
	_, _, finds, key := e.db(t)
	n, err := finds.WithoutEvidence(t.Context(), key)
	storetest.NoErr(t, err, "WithoutEvidence")
	return n
}

// SuppressionMatches returns the default snapshot's suppression matches (finding fingerprint, suppression id),
// sorted by fingerprint then suppression id.
func (e *Env) SuppressionMatches(t *testing.T) []store.SuppressionMatch {
	t.Helper()
	_, _, finds, key := e.db(t)
	return all(t, "SuppressionMatches", func(p store.Page) ([]store.SuppressionMatch, store.Cursor, error) {
		return finds.SuppressionMatches(t.Context(), key, p)
	})
}
