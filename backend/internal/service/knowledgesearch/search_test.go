package knowledgesearch_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/indexer/searchproj"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/service/knowledgesearch"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

const fixture = "entropy-small/telltale"

type harness struct {
	t   *testing.T
	env *daemontest.Env
	cat *kit.Catalogue
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, f := range knowledgesearch.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, env: env, cat: cat}
}

func (h *harness) search(params map[string]any) (gen.KnowledgeSearchResult, error) {
	h.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[gen.MethodKnowledgeSearch](h.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return gen.KnowledgeSearchResult{}, err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	var out gen.KnowledgeSearchResult
	if err := json.Unmarshal(b, &out); err != nil {
		h.t.Fatalf("result: %v", err)
	}
	return out, nil
}

func (h *harness) must(params map[string]any) gen.KnowledgeSearchResult {
	h.t.Helper()
	res, err := h.search(params)
	if err != nil {
		h.t.Fatalf("search %v: %v", params, err)
	}
	return res
}

func (h *harness) git(dir string, args ...string) {
	h.t.Helper()
	full := append([]string{"-c", "user.name=Test Author", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext(h.t.Context(), h.env.Config.Git.Path, full...) //nolint:gosec // G204: the test's own git binary and fixed arguments
	cmd.Dir = dir
	cmd.Env = h.env.Config.GitEnviron()
	if out, err := cmd.CombinedOutput(); err != nil {
		h.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// reindex reconciles the repository at root and waits until it is idle again.
func (h *harness) reindex(root string) {
	h.t.Helper()
	tg, err := knowledge.Resolve(h.t.Context(), h.env.Daemon, root)
	if err != nil {
		h.t.Fatal(err)
	}
	rt := h.env.Daemon.Runtime(tg.Repo.ID())
	if _, err := rt.Reconcile(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
	daemontest.WaitIdle(h.t, rt)
}

var scratchFiles = map[string]string{
	"README.md":       "# Readme\n\nPlain readme, mentions nothing special.\n",
	"docs/guide.md":   "# Guide\n\nIntro text about gardens.\n\n## Zebracorn layers\n\nHow the layers fit.\n\n## Other\n\nThe zebracorn is only mentioned in passing here.\n",
	"docs/inject.md":  "# Inject\n\nBefore" + string(rune(0x202e)) + "hidden" + string(rune(0x200b)) + "chars marker-injected here.\n",
	"notes/ideas.md":  "# Ideas\n\nA note about marmalade.\n",
	"notes/second.md": "# Second\n\nMore marmalade, and some zebracorn too.\n",
}

func (h *harness) scratchRepo() string {
	h.t.Helper()
	dir, err := filepath.EvalSymlinks(h.t.TempDir())
	if err != nil {
		h.t.Fatal(err)
	}
	for p, body := range scratchFiles {
		full := filepath.Join(dir, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o750); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o600); err != nil {
			h.t.Fatal(err)
		}
	}
	h.git(dir, "init", "-q", "-b", "main")
	h.git(dir, "add", ".")
	h.git(dir, "commit", "-q", "-m", "scratch")
	rt, err := h.env.Daemon.Register(h.t.Context(), dir)
	if err != nil {
		h.t.Fatal(err)
	}
	daemontest.WaitIdle(h.t, rt)
	return dir
}

func treeHash(t *testing.T, root string) string {
	t.Helper()
	h := sha256.New()
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		_, _ = fmt.Fprintf(h, "%s|%v|%d|%d\n", rel, info.Mode(), info.Size(), info.ModTime().UnixNano())
		if info.Mode().IsRegular() {
			b, err := os.ReadFile(p) //nolint:gosec // G304: a path walked under the test's own temp dir
			if err != nil {
				return err
			}
			h.Write(b)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func paths(res *gen.KnowledgeSearchResult) []string {
	var out []string
	for i := range res.Results {
		out = append(out, res.Results[i].Doc.Path)
	}
	return out
}

func TestSearchRanksHeadingFirstAndFilters(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	before := treeHash(t, scratch)
	root := map[string]any{"repo_path": scratch}
	with := func(m map[string]any) map[string]any {
		out := map[string]any{}
		maps.Copy(out, root)
		maps.Copy(out, m)
		return out
	}

	res := h.must(with(map[string]any{"query": "zebracorn"}))
	if res.ModeUsed != gen.KnowledgeSearchModeExact || res.Trust != gen.TrustNotice || res.Index.Repo == "" {
		t.Fatalf("envelope = %+v", res)
	}
	if len(res.Results) < 2 {
		t.Fatalf("results = %v", paths(&res))
	}
	top := res.Results[0]
	if top.Kind != gen.KnowledgeResultKindSection || top.Heading != "Zebracorn layers" || top.Doc.Path != "docs/guide.md" {
		t.Fatalf("top hit = %+v (doc %+v)", top, top.Doc)
	}
	if top.Anchor == "" || top.ID != top.Doc.DocID+"#"+top.Anchor || top.Line < 1 || top.Snippet == "" {
		t.Fatalf("top hit shape = %+v", top)
	}
	if !slices.Contains(top.Why.Terms, "zebracorn") || top.Why.Priors == nil || len(top.Why.Priors) != 0 {
		t.Fatalf("why = %+v", top.Why)
	}
	for i := range res.Results {
		if err := res.Results[i].Validate(); err != nil {
			t.Fatalf("hit %d: %v", i, err)
		}
	}

	pre := h.must(with(map[string]any{"query": "zebracorn", "path_prefix": "notes/"}))
	if got := paths(&pre); len(got) == 0 || slices.ContainsFunc(got, func(p string) bool { return !strings.HasPrefix(p, "notes/") }) {
		t.Fatalf("path_prefix notes/ = %v", got)
	}

	docs := h.must(with(map[string]any{"query": "ideas", "kinds": []string{"doc"}}))
	if len(docs.Results) != 1 || docs.Results[0].Kind != gen.KnowledgeResultKindDoc || docs.Results[0].ID != docs.Results[0].Doc.DocID ||
		docs.Results[0].Doc.Path != "notes/ideas.md" {
		t.Fatalf("doc kind = %+v", docs.Results)
	}
	secs := h.must(with(map[string]any{"query": "marmalade", "kinds": []string{"section"}}))
	if len(secs.Results) != 2 {
		t.Fatalf("marmalade sections = %v", paths(&secs))
	}

	if lim := h.must(with(map[string]any{"query": "zebracorn", "limit": 1})); len(lim.Results) != 1 {
		t.Fatalf("limit 1 gave %d", len(lim.Results))
	}
	if hybrid := h.must(with(map[string]any{"query": "zebracorn", "mode": "hybrid"})); hybrid.ModeUsed != gen.KnowledgeSearchModeExact {
		t.Fatalf("hybrid ran as %s", hybrid.ModeUsed)
	}

	inj := h.must(with(map[string]any{"query": "marker-injected"}))
	if len(inj.Results) == 0 || strings.ContainsAny(inj.Results[0].Snippet, string([]rune{0x202e, 0x200b})) {
		t.Fatalf("snippet keeps hidden characters: %+v", inj.Results)
	}

	for _, q := range []string{"", "   ", "!!! ???", "---"} {
		if _, err := h.search(with(map[string]any{"query": q})); !errors.Is(err, gen.ErrInvalidParams) {
			t.Fatalf("query %q: err = %v, want invalid_params", q, err)
		}
	}
	if none := h.must(with(map[string]any{"query": "nonexistentword"})); len(none.Results) != 0 || none.Results == nil {
		t.Fatalf("no match = %+v", none.Results)
	}

	if treeHash(t, scratch) != before {
		t.Fatal("the scratch repository (worktree and .git) changed while searching (#3)")
	}
}

func TestSearchSeesOnlyTheSnapshotsDocuments(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	wt := filepath.Join(filepath.Dir(scratch), filepath.Base(scratch)+"-wt")
	h.git(scratch, "worktree", "add", "-q", "-b", "feature", wt)
	if err := os.WriteFile(filepath.Join(wt, "only-feature.md"), []byte("# Feature only\n\nThe quokkaterm lives here.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.git(wt, "add", ".")
	h.git(wt, "commit", "-q", "-m", "feature doc")
	h.reindex(scratch)

	if got := h.must(map[string]any{"query": "quokkaterm", "repo_path": wt}); len(got.Results) != 1 || got.Results[0].Doc.Path != "only-feature.md" {
		t.Fatalf("from the worktree: %+v", got.Results)
	}
	// The projection now holds the document; the default scope's snapshot does not, so it must not be returned.
	if got := h.must(map[string]any{"query": "quokkaterm", "repo_path": scratch}); len(got.Results) != 0 {
		t.Fatalf("from the main worktree: %v", paths(&got))
	}
}

func TestReprojectionShowsChangedText(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	q := func(w string) gen.KnowledgeSearchResult {
		return h.must(map[string]any{"query": w, "repo_path": scratch})
	}
	if got := q("marmalade"); len(got.Results) == 0 {
		t.Fatal("marmalade not found before the edit")
	}
	if err := os.WriteFile(filepath.Join(scratch, "notes", "ideas.md"), []byte("# Ideas\n\nA note about quincejelly now.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.reindex(scratch)
	if got := q("quincejelly"); len(got.Results) != 1 || got.Results[0].Doc.Path != "notes/ideas.md" || !strings.Contains(got.Results[0].Snippet, "quincejelly") {
		t.Fatalf("new text: %+v", got.Results)
	}
	for _, r := range q("marmalade").Results {
		if r.Doc.Path == "notes/ideas.md" {
			t.Fatalf("old text of an edited document still returned: %+v", r)
		}
	}
}

func TestRebuildThenSearchReturnsTheSame(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	params := map[string]any{"query": "zebracorn", "repo_path": scratch}
	first := h.must(params)

	tg, err := knowledge.Resolve(t.Context(), h.env.Daemon, scratch)
	if err != nil {
		t.Fatal(err)
	}
	rt := h.env.Daemon.Runtime(tg.Repo.ID())
	idx, err := recindex.NewSearch(rt.IndexFile().DB())
	if err != nil {
		t.Fatal(err)
	}
	var docs []searchproj.Doc
	recs, _, err := tg.Repo.Readers().Documents.SnapshotDocuments(t.Context(), tg.Snapshot.Key, store.Page{Limit: 1000})
	if err != nil {
		t.Fatal(err)
	}
	for i := range recs {
		docs = append(docs, searchproj.Doc{Path: recs[i].Path, Content: recs[i].Content})
	}
	deps := &searchproj.Deps{
		Key: "rebuild", Index: idx, Contents: tg.Repo.Readers().Contents,
		Blobs: searchproj.FromSource(tg.Repo.Source(), ""), Clock: h.env.Daemon.Clock(),
	}
	if lonely, err := idx.Search(t.Context(), store.SearchQuery{Text: "zebracorn"}); err != nil || len(lonely) == 0 {
		t.Fatalf("before rebuild: %v, %d hits", err, len(lonely))
	}
	if err := idx.Rebuild(t.Context()); err != nil {
		t.Fatal(err)
	}
	if empty, err := idx.Search(t.Context(), store.SearchQuery{Text: "zebracorn"}); err != nil || len(empty) != 0 {
		t.Fatalf("after Rebuild alone: %v, %d hits", err, len(empty))
	}
	p, err := searchproj.Rebuild(t.Context(), deps, docs)
	if err != nil || p.Projected != len(docs) {
		t.Fatalf("Rebuild = %+v, %v", p, err)
	}
	second := h.must(params)
	a, _ := json.Marshal(first.Results)
	b, _ := json.Marshal(second.Results)
	if !bytes.Equal(a, b) {
		t.Fatalf("results differ after rebuild:\n%s\n%s", a, b)
	}
	// And a search over a cleared projection projects it again on its own.
	if err := idx.Rebuild(t.Context()); err != nil {
		t.Fatal(err)
	}
	third := h.must(params)
	c, _ := json.Marshal(third.Results)
	if !bytes.Equal(a, c) {
		t.Fatalf("results differ after a search-driven catch-up:\n%s\n%s", a, c)
	}
}

func TestSearchOnTelltaleColdThenWarm(t *testing.T) {
	h := newHarness(t)
	before := treeHash(t, h.env.Root)
	start := time.Now()
	res := h.must(map[string]any{"query": "index"})
	perfwarn.Check(t, "knowledge.search first search on a cold projection", time.Since(start), 10*time.Second)
	if len(res.Results) == 0 {
		t.Fatal("no hit for a common word in the telltale fixture")
	}
	for i := range res.Results {
		if err := res.Results[i].Validate(); err != nil {
			t.Fatalf("hit %d: %v", i, err)
		}
	}
	start = time.Now()
	again := h.must(map[string]any{"query": "index"})
	perfwarn.Check(t, "knowledge.search", time.Since(start), 50*time.Millisecond)
	a, _ := json.Marshal(res.Results)
	b, _ := json.Marshal(again.Results)
	if !bytes.Equal(a, b) {
		t.Fatal("a second search answered differently")
	}
	if treeHash(t, h.env.Root) != before {
		t.Fatal("the telltale copy (worktree and .git) changed while searching (#3)")
	}
}
