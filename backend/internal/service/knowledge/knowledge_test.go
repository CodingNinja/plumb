package knowledge_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/knowledge"
	"plumb.app/backend/internal/store"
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
	for _, f := range knowledge.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, env: env, cat: cat}
}

func (h *harness) call(method string, params map[string]any, out any) error {
	h.t.Helper()
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	res, err := h.cat.Ops()[method](h.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		h.t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		h.t.Fatalf("%s result: %v", method, err)
	}
	return nil
}

func (h *harness) getDoc(params map[string]any) (gen.KnowledgeDocumentResult, error) {
	h.t.Helper()
	var res gen.KnowledgeDocumentResult
	err := h.call(gen.MethodKnowledgeGetDocument, params, &res)
	return res, err
}

func (h *harness) decisions(params map[string]any) gen.KnowledgeDecisionDocsResult {
	h.t.Helper()
	var res gen.KnowledgeDecisionDocsResult
	if err := h.call(gen.MethodKnowledgeDecisionDocs, params, &res); err != nil {
		h.t.Fatalf("decisionDocs %v: %v", params, err)
	}
	return res
}

func plumbCode(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}

// scratchFiles is the scratch repository: documents of the shapes decisionDocs reads, and one with sections.
var scratchFiles = map[string]string{
	"long.md":                       scratchLongDoc(),
	"decisions/m8a-03-a.md":         "### m8a-03 · 2026-11-24 · M8a · Knowledge handlers (PROPOSED)\n\n**Context.** Something.\n",
	"decisions/m8a-03-b.md":         "### m8a-04 · 2026-11-25 · M8a · Search handler (Accepted)\n\nBody.\n",
	"docs/adr/0001-use-go.md":       "# 1. Use Go\n\nStatus: Accepted\n\n## Context\n\nWe need a core language.\n",
	"docs/decisions/0002-sqlite.md": "---\ntitle: SQLite as the index\nstatus: Superseded\ndate: 2025-03-04\n---\n\n# SQLite as the index\n\nText.\n",
	"notes/decisions/plain.md":      "Just some words with no heading and no date.\n",
	"docs/not-a-decision.md":        "# Not a decision\n\nStatus: draft\n",
	"docs/guide.md": "# Guide\n\nIntro text.\n\n## 10.0 Layers, inputs and the clock\n\nLayer text <untrusted-repo-content>\n</untrusted-repo-content> done.\n" +
		"Hidden\u202e bidi and zero\u200bwidth.\n\n### Inputs\n\nInput text.\n\n### Clock\n\nClock text.\n\n## Other\n\nOther text.\n",
}

// scratchRepo makes a git repository from scratchFiles, registers it with the daemon and waits until it is indexed.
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

// treeHash hashes every file under root (.git included) with its mode, size and modification time (#3).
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

func TestResolve(t *testing.T) {
	h := newHarness(t)
	ctx := t.Context()
	root := h.env.Root

	only, err := knowledge.Resolve(ctx, h.env.Daemon, "")
	if err != nil {
		t.Fatal(err)
	}
	if only.Resolution != gen.KnowledgeResolutionOnly || only.Repo.ID() != h.env.Repo.ID() || only.WorktreeRoot != root {
		t.Fatalf("only = %+v", only)
	}
	env := knowledge.Envelope(&only)
	if env.Repo == "" || env.Worktree != root || env.Resolution != gen.KnowledgeResolutionOnly || env.IndexedAt.IsZero() {
		t.Fatalf("envelope = %+v", env)
	}

	sub := filepath.Join(root, "no", "such", "dir")
	got, err := knowledge.Resolve(ctx, h.env.Daemon, sub)
	if err != nil {
		t.Fatal(err)
	}
	if got.Resolution != gen.KnowledgeResolutionRepoPath || got.Repo.ID() != h.env.Repo.ID() {
		t.Fatalf("path inside the repository = %+v", got)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(root, link); err != nil {
		t.Fatal(err)
	}
	if got, err = knowledge.Resolve(ctx, h.env.Daemon, filepath.Join(link, "x")); err != nil || got.Repo.ID() != h.env.Repo.ID() {
		t.Fatalf("symlinked path: %v, %+v", err, got)
	}

	if _, err = knowledge.Resolve(ctx, h.env.Daemon, t.TempDir()); plumbCode(err) != gen.PlumbCodeRepoNotRegistered ||
		strings.Contains(err.Error(), "dogfood") || !strings.Contains(err.Error(), "plumb add .") {
		t.Fatalf("unregistered: %v", err)
	}
	if _, err = knowledge.Resolve(ctx, h.env.Daemon, "relative/dir"); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("relative: %v", err)
	}

	scratch := h.scratchRepo()
	if _, err = knowledge.Resolve(ctx, h.env.Daemon, ""); plumbCode(err) != gen.PlumbCodeAmbiguousRepo ||
		!strings.Contains(err.Error(), scratch) || !strings.Contains(err.Error(), root) {
		t.Fatalf("ambiguous: %v", err)
	}
	if got, err = knowledge.Resolve(ctx, h.env.Daemon, filepath.Join(scratch, "docs")); err != nil || got.WorktreeRoot != scratch ||
		got.Branch != "main" || got.Repo.ID() == h.env.Repo.ID() {
		t.Fatalf("scratch: %v, %+v", err, got)
	}
	if env := knowledge.Envelope(&got); env.Branch != "main" || len(env.Head) != 7 {
		t.Fatalf("scratch envelope = %+v", env)
	}
}

func TestResolveLinkedWorktree(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	wt := filepath.Join(filepath.Dir(scratch), filepath.Base(scratch)+"-wt")
	h.git(scratch, "worktree", "add", "-q", "-b", "feature", wt)
	rt := h.env.Daemon.Runtime(mustTarget(t, h, scratch).Repo.ID())
	reindex := func() {
		t.Helper()
		if _, err := rt.Reconcile(t.Context()); err != nil {
			t.Fatal(err)
		}
		daemontest.WaitIdle(t, rt)
	}
	reindex()

	// A new worktree is merged and clean: the indexer gives it no snapshot of its own (only an evicted row), and a path
	// inside it still resolves, to the worktree and branch it is in, answering from the default branch's snapshot.
	got, err := knowledge.Resolve(t.Context(), h.env.Daemon, filepath.Join(wt, "docs"))
	if err != nil {
		t.Fatalf("a path in a new, clean worktree: %v", err)
	}
	if got.WorktreeRoot != wt || got.Branch != "feature" || !got.Snapshot.Default {
		t.Fatalf("clean linked worktree resolved to %+v (snapshot %+v), want the worktree and branch, answered by the default snapshot", got, got.Snapshot.Key)
	}

	// Once it has a change of its own it gets its own snapshot, and that answers.
	if err := os.WriteFile(filepath.Join(wt, "docs", "worktree-only.md"), []byte("# Only here\n\nWritten in the linked worktree.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	reindex()
	got, err = knowledge.Resolve(t.Context(), h.env.Daemon, filepath.Join(wt, "docs"))
	if err != nil {
		t.Fatal(err)
	}
	if got.WorktreeRoot != wt || got.Branch != "feature" || got.Snapshot.Key.Kind != store.SnapshotWorktree {
		t.Fatalf("changed linked worktree resolved to %+v (snapshot %+v), want its own worktree snapshot", got, got.Snapshot.Key)
	}
	if main := mustTarget(t, h, filepath.Join(scratch, "docs")); main.WorktreeRoot != scratch || main.Branch != "main" {
		t.Fatalf("main worktree resolved to %+v", main)
	}
}

func mustTarget(t *testing.T, h *harness, path string) knowledge.Target {
	t.Helper()
	got, err := knowledge.Resolve(t.Context(), h.env.Daemon, path)
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestGetDocumentOnScratch(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	before := treeHash(t, scratch)
	guide := filepath.Join(scratch, "docs", "guide.md")

	// outline, by absolute path (which also picks the repository among two)
	out, err := h.getDoc(map[string]any{"path": guide})
	if err != nil {
		t.Fatal(err)
	}
	if out.Trust != gen.TrustNotice || out.Content != "" || out.Doc.Path != "docs/guide.md" || out.Doc.Title != "Guide" ||
		out.Index.Resolution != gen.KnowledgeResolutionRepoPath || out.Meta.SnapshotID == "" {
		t.Fatalf("outline result = %+v", out)
	}
	byTitle := map[string]gen.KnowledgeOutlineEntry{}
	for _, e := range out.Outline {
		byTitle[e.Title] = e
	}
	layers := byTitle["10.0 Layers, inputs and the clock"]
	if len(out.Outline) != 5 || byTitle["Guide"].Line != 1 || layers.Line != 5 || layers.Anchor == "" {
		t.Fatalf("outline = %+v", out.Outline)
	}

	// section by anchor: the section with its subsections, wrapped, cleaned, closing tag escaped
	sec, err := h.getDoc(map[string]any{"doc": out.Doc.DocID, "part": "section", "section": layers.Anchor, "repo_path": scratch})
	if err != nil {
		t.Fatal(err)
	}
	c := sec.Content
	wantOpen := fmt.Sprintf("<untrusted-repo-content id=\"docs/guide.md#%s\">\n## 10.0 Layers, inputs and the clock\n", layers.Anchor)
	if !strings.HasPrefix(c, wantOpen) || !strings.HasSuffix(c, "Clock text.\n</untrusted-repo-content>") {
		t.Fatalf("section content = %q", c)
	}
	for _, bad := range []string{"\u202e", "\u200b", "Other text", "Intro text"} {
		if strings.Contains(c, bad) {
			t.Fatalf("section content has %q: %q", bad, c)
		}
	}
	if strings.Count(c, "</untrusted-repo-content>") != 1 || !strings.Contains(c, "### Inputs") || !strings.Contains(c, "### Clock") ||
		!strings.Contains(c, "Hidden bidi and zerowidth.") {
		t.Fatalf("section content = %q", c)
	}

	// the heading's own words find it too, a missing one lists the nearest anchors
	byHead, err := h.getDoc(map[string]any{"path": "docs/guide.md", "part": "section", "section": "10.0", "repo_path": scratch})
	if err != nil || byHead.Content != c {
		t.Fatalf("section by heading text: %v", err)
	}
	_, err = h.getDoc(map[string]any{"path": "docs/guide.md", "part": "section", "section": "inptus", "repo_path": scratch})
	if plumbCode(err) != gen.PlumbCodeAnchorNotFound || !strings.Contains(err.Error(), "inputs") {
		t.Fatalf("unknown anchor: %v", err)
	}
	if _, err = h.getDoc(map[string]any{"path": "docs/guide.md", "part": "section", "repo_path": scratch}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("section without section: %v", err)
	}
	if _, err = h.getDoc(map[string]any{"repo_path": scratch}); !errors.Is(err, gen.ErrInvalidParams) {
		t.Fatalf("neither doc nor path: %v", err)
	}
	if _, err = h.getDoc(map[string]any{"path": "docs/missing.md", "repo_path": scratch}); plumbCode(err) != gen.PlumbCodeNotFound {
		t.Fatalf("unknown path: %v", err)
	}
	if _, err = h.getDoc(map[string]any{"path": guide, "repo_path": h.env.Root}); err == nil {
		t.Fatal("a path of another repository was served")
	}

	// full document
	full, err := h.getDoc(map[string]any{"path": "docs/guide.md", "part": "full", "repo_path": scratch})
	if err != nil || !strings.Contains(full.Content, "Intro text.") || !strings.Contains(full.Content, "Other text.") ||
		strings.Contains(full.Content, "more lines") {
		t.Fatalf("full: %v %q", err, full.Content)
	}

	// token budget: 100 tokens of a long section end with the "more lines" line
	cut, err := h.getDoc(map[string]any{"path": "long.md", "part": "full", "max_tokens": 100, "repo_path": scratch})
	if err != nil {
		t.Fatal(err)
	}
	body := strings.TrimSuffix(strings.TrimPrefix(cut.Content, "<untrusted-repo-content id=\"long.md\">\n"), "\n</untrusted-repo-content>")
	lines := strings.Split(body, "\n")
	last := lines[len(lines)-1]
	m := regexp.MustCompile(`^\.\.\. (\d+) more lines \(call get_document with a larger max_tokens or a deeper section\)$`).FindStringSubmatch(last)
	if m == nil {
		t.Fatalf("last line = %q", last)
	}
	kept := len(lines) - 1
	if kept < 1 || strconv.Itoa(longLines-kept) != m[1] || knowledge.EstimateTokens(len(strings.Join(lines[:kept], "\n"))) > 100 {
		t.Fatalf("kept %d lines, says %s more", kept, m[1])
	}
	// outline of a many-heading document is pruned deepest level first
	ol, err := h.getDoc(map[string]any{"path": "long.md", "max_tokens": 100, "repo_path": scratch})
	if err != nil {
		t.Fatal(err)
	}
	if len(ol.Outline) == 0 || len(ol.Outline) >= 31 {
		t.Fatalf("pruned outline has %d entries", len(ol.Outline))
	}
	for _, e := range ol.Outline {
		if strings.HasPrefix(e.Title, "Deep") {
			t.Fatalf("a deepest-level entry survived: %+v", e)
		}
	}
	if treeHash(t, scratch) != before {
		t.Fatal("the scratch repository (worktree and .git) changed while the handlers ran (#3)")
	}
}

// scratchLongDoc is a document of exactly longLines lines with 30 headings of two levels at the top.
func scratchLongDoc() string {
	var b strings.Builder
	b.WriteString("# Long\n")
	for i := range 29 {
		fmt.Fprintf(&b, "## Chapter %d\n### Deep %d\n", i, i)
	}
	for n := strings.Count(b.String(), "\n"); n < longLines; n++ {
		fmt.Fprintf(&b, "line %d of the long document with some filler words\n", n)
	}
	return b.String()
}

const longLines = 300

func TestDecisionDocs(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	before := treeHash(t, scratch)
	byPath := func(res *gen.KnowledgeDecisionDocsResult) map[string]gen.KnowledgeDecisionDoc {
		m := map[string]gen.KnowledgeDecisionDoc{}
		for _, d := range res.Decisions {
			m[d.Path] = d
		}
		return m
	}
	res := h.decisions(map[string]any{"repo_path": scratch})
	if res.Total != 5 || len(res.Decisions) != 5 || res.Trust != gen.TrustNotice || res.NextCursor != "" {
		t.Fatalf("decisions = %+v", res)
	}
	for i := 1; i < len(res.Decisions); i++ {
		if res.Decisions[i-1].Path >= res.Decisions[i].Path {
			t.Fatalf("not ordered by path: %+v", res.Decisions)
		}
	}
	d := byPath(&res)
	if _, ok := d["docs/not-a-decision.md"]; ok {
		t.Fatal("a document outside decisions/ and the adr adapter's directories was listed")
	}
	repoStyle := d["decisions/m8a-03-a.md"]
	if repoStyle.Date != "2026-11-24" || repoStyle.DateFrom != gen.KnowledgeDateSourceHeading || repoStyle.Status != "proposed" ||
		repoStyle.StatusFrom != gen.KnowledgeStatusSourceHeading ||
		repoStyle.Title != "m8a-03 · 2026-11-24 · M8a · Knowledge handlers (PROPOSED)" {
		t.Fatalf("this repository's shape = %+v", repoStyle)
	}
	if b := d["decisions/m8a-03-b.md"]; b.Status != "accepted" || b.Date != "2026-11-25" {
		t.Fatalf("second decision = %+v", b)
	}
	nygard := d["docs/adr/0001-use-go.md"]
	if nygard.Title != "1. Use Go" || nygard.Status != "accepted" || nygard.StatusFrom != gen.KnowledgeStatusSourceBody ||
		nygard.DateFrom != gen.KnowledgeDateSourceFirstSeen || len(nygard.Date) != 10 {
		t.Fatalf("Nygard ADR = %+v", nygard)
	}
	fm := d["docs/decisions/0002-sqlite.md"]
	if fm.Title != "SQLite as the index" || fm.Status != "superseded" || fm.StatusFrom != gen.KnowledgeStatusSourceFrontmatter ||
		fm.Date != "2025-03-04" || fm.DateFrom != gen.KnowledgeDateSourceFrontmatter {
		t.Fatalf("front matter ADR = %+v", fm)
	}
	plain := d["notes/decisions/plain.md"]
	if plain.Status != "" || plain.StatusFrom != "" || (plain.Date != "" && plain.DateFrom != gen.KnowledgeDateSourceFirstSeen) {
		t.Fatalf("file with neither = %+v", plain)
	}

	// filters and paging
	if r := h.decisions(map[string]any{"repo_path": scratch, "query": "SQLITE"}); r.Total != 1 || r.Decisions[0].Path != fm.Path {
		t.Fatalf("query = %+v", r)
	}
	if r := h.decisions(map[string]any{"repo_path": scratch, "query": "m8a-03-a"}); r.Total != 1 {
		t.Fatalf("query by path = %+v", r)
	}
	if r := h.decisions(map[string]any{"repo_path": scratch, "status": []string{"Accepted", "proposed"}}); r.Total != 3 {
		t.Fatalf("status filter = %+v", r)
	}
	if r := h.decisions(map[string]any{"repo_path": scratch, "path_prefix": "decisions/"}); r.Total != 2 {
		t.Fatalf("path_prefix = %+v", r)
	}
	var seen []string
	cursor := ""
	for range 10 {
		p := map[string]any{"repo_path": scratch, "limit": 2}
		if cursor != "" {
			p["cursor"] = cursor
		}
		page := h.decisions(p)
		if page.Total != 5 || len(page.Decisions) > 2 {
			t.Fatalf("page = %+v", page)
		}
		for _, x := range page.Decisions {
			seen = append(seen, x.Path)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if len(seen) != 5 {
		t.Fatalf("paging saw %v", seen)
	}
	var bad gen.KnowledgeDecisionDocsResult
	err := h.call(gen.MethodKnowledgeDecisionDocs, map[string]any{"repo_path": scratch, "cursor": "nonsense"}, &bad)
	if plumbCode(err) != gen.PlumbCodeInvalidParams {
		t.Fatalf("bad cursor: %v", err)
	}

	if treeHash(t, scratch) != before {
		t.Fatal("the scratch repository (worktree and .git) changed while the handlers ran (#3)")
	}
}

func TestOnTelltale(t *testing.T) {
	h := newHarness(t)
	before := treeHash(t, h.env.Root)
	rd := h.env.Repo.Readers()
	snap := mustTarget(t, h, "").Snapshot
	var path string
	var uid string
	for page := (store.Page{}).Normalize(); path == ""; {
		rows, next, err := rd.Documents.SnapshotDocuments(t.Context(), snap.Key, page)
		if err != nil {
			t.Fatal(err)
		}
		for i := range rows {
			if !strings.HasSuffix(rows[i].Path.String(), ".md") || rows[i].Content.IsZero() {
				continue
			}
			secs, _, err := rd.Contents.Sections(t.Context(), rows[i].Content, store.Page{Limit: 10})
			if err != nil {
				t.Fatal(err)
			}
			if len(secs) >= 3 {
				path, uid = rows[i].Path.String(), rows[i].Doc.String()
				break
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if path == "" {
		t.Skip("telltale has no Markdown document with three sections")
	}
	out, err := h.getDoc(map[string]any{"doc": uid})
	if err != nil {
		t.Fatal(err)
	}
	if out.Doc.Path != path || len(out.Outline) == 0 || out.Index.Resolution != gen.KnowledgeResolutionOnly {
		t.Fatalf("outline of %s = %+v", path, out)
	}
	start := time.Now()
	sec, err := h.getDoc(map[string]any{"path": path, "part": "section", "section": out.Outline[0].Anchor})
	perfwarn.Check(t, "knowledge.getDocument section", time.Since(start), 100*time.Millisecond)
	if err != nil || !strings.HasPrefix(sec.Content, "<untrusted-repo-content id=") {
		t.Fatalf("section: %v %q", err, sec.Content)
	}
	if _, err := h.getDoc(map[string]any{"doc": uid, "part": "full"}); err != nil {
		t.Fatal(err)
	}
	res := h.decisions(map[string]any{})
	if res.Total < 0 || res.Index.Repo == "" {
		t.Fatalf("decisions = %+v", res)
	}
	if treeHash(t, h.env.Root) != before {
		t.Fatal("the telltale copy (worktree and .git) changed while the handlers ran (#3)")
	}
}

// A call from inside a checked-out copy is answered about that copy, never about the main checkout around it. Agent
// tools keep each agent's worktree inside the repository's own folder (.worktrees/x), so the repository root is a
// prefix of every one of them; and a worktree is usually asked about before the index has a copy of it.
func TestResolveWorktreeInsideTheRepositoryFolder(t *testing.T) {
	h := newHarness(t)
	scratch := h.scratchRepo()
	main := mustTarget(t, h, scratch)
	wt := filepath.Join(scratch, ".worktrees", "agent-1")
	h.git(scratch, "worktree", "add", "-q", "-b", "agent-1", wt)

	// Just created: nothing in it differs from the default branch, which answers in the worktree's name.
	got := mustTarget(t, h, filepath.Join(wt, "docs"))
	if got.WorktreeRoot != wt || got.Branch != "agent-1" || got.Snapshot.Key == main.Snapshot.Key && main.Snapshot.Key.Kind == store.SnapshotWorktree {
		t.Fatalf("new nested worktree resolved to %+v (snapshot %+v); want the worktree itself, not the main checkout's working copy", got, got.Snapshot.Key)
	}

	// It commits work of its own, and is asked about before the index has read it.
	if err := os.WriteFile(filepath.Join(wt, "docs", "agent-notes.md"), []byte("# Agent notes\n\nWritten in the worktree.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	h.git(wt, "add", "-A")
	h.git(wt, "commit", "-q", "-m", "Agent notes")
	got = mustTarget(t, h, filepath.Join(wt, "docs"))
	if got.Snapshot.Key.Kind == store.SnapshotWorktree && got.Snapshot.Key == main.Snapshot.Key {
		t.Fatalf("a worktree with its own commit was answered from the main checkout's working copy: %+v", got.Snapshot.Key)
	}
	env := knowledge.Envelope(&got)
	if got.Snapshot.Default && (env.Worktree != scratch || env.Branch != "main") {
		t.Fatalf("the default branch answered for a worktree at another commit, but the envelope says %+v; want the main checkout and its branch named", env)
	}
	// The main checkout is still answered by its own working copy.
	if again := mustTarget(t, h, filepath.Join(scratch, "docs")); again.Snapshot.Key != main.Snapshot.Key || again.WorktreeRoot != scratch {
		t.Fatalf("main checkout resolved to %+v", again)
	}
}
