package links_test

import (
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/links"
	"plumb.app/backend/internal/store"
)

const fixture = "entropy-small/telltale"

type harness struct {
	t   *testing.T
	env *daemontest.Env
	cat *kit.Catalogue
}

// newHarness indexes a sandbox copy of telltale and binds the ops of this package plus extra contributions.
func newHarness(t *testing.T, extra ...kit.Contribution) *harness {
	t.Helper()
	env := daemontest.Open(t, fixture)
	var contribs []kit.Contribution
	for _, f := range links.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, append(contribs, extra...)...)
	if err != nil {
		t.Fatal(err)
	}
	return &harness{t: t, env: env, cat: cat}
}

func (h *harness) scope() map[string]any {
	return map[string]any{"repo_id": h.env.Repo.ID().String(), "kind": "default"}
}

// call runs one op with params and decodes the result into out.
func (h *harness) call(method string, params map[string]any, out any) error {
	h.t.Helper()
	params["scope"] = h.scope()
	raw, err := json.Marshal(params)
	if err != nil {
		h.t.Fatal(err)
	}
	op := h.cat.Ops()[method]
	res, err := op(h.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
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

func (h *harness) connections(uid, dir string) []gen.Connection {
	h.t.Helper()
	var res gen.ConnectionsResult
	if err := h.call(gen.MethodDocumentsConnections, map[string]any{"doc_uid": uid, "direction": dir}, &res); err != nil {
		h.t.Fatalf("connections %s: %v", uid, err)
	}
	return res.Edges
}

// docs lists the default snapshot's documents.
func (h *harness) docs() []store.SnapshotDocumentRecord {
	h.t.Helper()
	rd := h.env.Repo.Readers()
	var key store.SnapshotKey
	for page := (store.Page{}).Normalize(); ; {
		snaps, next, err := rd.Index.Snapshots(h.t.Context(), page)
		if err != nil {
			h.t.Fatal(err)
		}
		for i := range snaps {
			if snaps[i].Default {
				key = snaps[i].Key
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	var out []store.SnapshotDocumentRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := rd.Documents.SnapshotDocuments(h.t.Context(), key, page)
		if err != nil {
			h.t.Fatal(err)
		}
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

// git runs git in the sandbox and fails the test on error.
func (h *harness) git(args ...string) {
	h.t.Helper()
	full := append([]string{"-c", "user.name=Test Author", "-c", "user.email=test@example.com", "-c", "commit.gpgsign=false"}, args...)
	cmd := exec.CommandContext( //nolint:gosec // G204: the test's own git binary and fixed arguments
		h.t.Context(), h.env.Config.Git.Path, full...)
	cmd.Dir = h.env.Root
	cmd.Env = h.env.Config.GitEnviron()
	if out, err := cmd.CombinedOutput(); err != nil {
		h.t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
}

// reindex runs a deep reconcile and waits until the repository is idle again.
func (h *harness) reindex() {
	h.t.Helper()
	if _, err := h.env.Repo.Reconcile(h.t.Context()); err != nil {
		h.t.Fatal(err)
	}
	daemontest.WaitIdle(h.t, h.env.Repo)
}

func TestBacklinksOfLinkedDocIncludeItsSource(t *testing.T) {
	h := newHarness(t)
	for _, d := range h.docs() {
		for _, e := range h.connections(d.Doc.String(), "out") {
			if e.Direction != gen.EdgeDirectionOut || e.TargetKind != gen.TargetKindDocument || e.Doc == nil || e.Doc.DocUID == d.Doc.String() {
				continue
			}
			back := h.connections(e.Doc.DocUID, "in")
			for _, b := range back {
				if b.Direction != gen.EdgeDirectionIn {
					t.Fatalf("direction in returned %+v", b)
				}
				if b.Doc != nil && b.Doc.DocUID == d.Doc.String() {
					if b.Doc.Path != d.Path.String() {
						t.Fatalf("backlink path = %q, want %q", b.Doc.Path, d.Path)
					}
					return
				}
			}
			t.Fatalf("%s links to %s but its backlinks %+v do not include it", d.Path, e.Doc.Path, back)
		}
	}
	t.Skip("telltale has no document linking to another document")
}

func TestHistorySpansARename(t *testing.T) {
	h := newHarness(t)
	var target store.SnapshotDocumentRecord
	var before gen.HistoryResult
	for _, d := range h.docs() {
		if !strings.HasSuffix(d.Path.String(), ".md") {
			continue
		}
		var res gen.HistoryResult
		if err := h.call(gen.MethodDocumentsHistory, map[string]any{"doc_uid": d.Doc.String()}, &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Commits) >= 2 {
			target, before = d, res
			break
		}
	}
	if target.Doc.IsZero() {
		t.Skip("no document with two revisions")
	}
	for i, c := range before.Commits {
		if c.Summary == "" || c.Actor.Name == "" || c.Short != c.Commit[:7] {
			t.Fatalf("commit %d incomplete: %+v", i, c)
		}
	}
	renamed := "renamed-" + filepath.Base(target.Path.String())
	h.git("mv", target.Path.String(), renamed)
	h.git("commit", "-m", "Rename for the history test")
	h.reindex()
	var after gen.HistoryResult
	if err := h.call(gen.MethodDocumentsHistory, map[string]any{"doc_uid": target.Doc.String()}, &after); err != nil {
		t.Fatalf("history after rename: %v", err)
	}
	if len(after.Commits) != len(before.Commits)+1 {
		t.Fatalf("history has %d commits after the rename, want %d", len(after.Commits), len(before.Commits)+1)
	}
	top := after.Commits[0]
	if top.Change != gen.CommitChangeRenamed || top.FromPath != target.Path.String() || top.Summary != "Rename for the history test" || top.Actor.Name != "Test Author" {
		t.Fatalf("newest commit = %+v, want the rename from %s", top, target.Path)
	}
	if after.Commits[1].Commit != before.Commits[0].Commit {
		t.Fatalf("the commit before the rename is %s, want %s", after.Commits[1].Commit, before.Commits[0].Commit)
	}
	// Paging: one commit per page walks the same list.
	var seen []string
	cursor := ""
	for range len(after.Commits) + 1 {
		var page gen.HistoryResult
		p := map[string]any{"doc_uid": target.Doc.String(), "limit": 1}
		if cursor != "" {
			p["cursor"] = cursor
		}
		if err := h.call(gen.MethodDocumentsHistory, p, &page); err != nil {
			t.Fatal(err)
		}
		for _, c := range page.Commits {
			seen = append(seen, c.Commit)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	if len(seen) != len(after.Commits) {
		t.Fatalf("paged history has %d commits, want %d", len(seen), len(after.Commits))
	}
}

func TestSectionDiffNamesTheEditedSection(t *testing.T) {
	h := newHarness(t)
	var target store.SnapshotDocumentRecord
	for _, d := range h.docs() {
		if strings.HasSuffix(d.Path.String(), ".md") && !strings.Contains(d.Path.String(), " ") {
			target = d
			break
		}
	}
	if target.Doc.IsZero() {
		t.Skip("no markdown document")
	}
	abs := filepath.Join(h.env.Root, target.Path.String())
	f, err := os.OpenFile(abs, //nolint:gosec // G304: a path in the test's sandbox
		os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString("\n\n## Zebra crossing notes\n\nA new section the test added.\n"); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	h.git("add", "-A")
	h.git("commit", "-m", "Add a section")
	h.reindex()

	var diff gen.SectionDiff
	if err := h.call(gen.MethodDocumentsSectionDiff, map[string]any{"doc_uid": target.Doc.String(), "base": "previous_commit"}, &diff); err != nil {
		t.Fatal(err)
	}
	if diff.FellBack || diff.Base != gen.DiffBasePreviousCommit || diff.BaseCommit == "" || diff.HeadCommit == "" || diff.BaseCommit == diff.HeadCommit {
		t.Fatalf("diff envelope = %+v", diff)
	}
	if len(diff.Sections) != 1 {
		t.Fatalf("diff changed %d sections, want only the new one: %+v", len(diff.Sections), diff.Sections)
	}
	got := diff.Sections[0]
	if got.Change != gen.SectionChangeKindAdded || got.Heading != "Zebra crossing notes" || !strings.Contains(got.Text, "A new section") {
		t.Fatalf("changed section = %+v", got)
	}
	if len(got.SectionPath) == 0 || got.SectionPath[len(got.SectionPath)-1] != "Zebra crossing notes" {
		t.Fatalf("section path = %v", got.SectionPath)
	}

	// Change the body of that section: a changed section with old and new text.
	if err := os.WriteFile(abs, []byte(strings.Replace(mustRead(t, abs), "A new section the test added.", "A rewritten section.", 1)), 0o600); err != nil {
		t.Fatal(err)
	}
	h.git("commit", "-am", "Rewrite the section")
	h.reindex()
	if err := h.call(gen.MethodDocumentsSectionDiff, map[string]any{"doc_uid": target.Doc.String(), "base": "previous_commit"}, &diff); err != nil {
		t.Fatal(err)
	}
	if len(diff.Sections) != 1 || diff.Sections[0].Change != gen.SectionChangeKindChanged ||
		!strings.Contains(diff.Sections[0].OldText, "A new section") || !strings.Contains(diff.Sections[0].Text, "A rewritten section") {
		t.Fatalf("second diff = %+v", diff.Sections)
	}
}

func mustRead(t *testing.T, p string) string {
	t.Helper()
	b, err := os.ReadFile(p) //nolint:gosec // G304: a path in the test's sandbox
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// diffBase is a DiffBaseProvider for "verified" that has no base for any document.
type diffBase struct {
	kit.Provider
	oid core.ContentOID
	ok  bool
}

func (diffBase) Base() gen.DiffBase { return gen.DiffBaseVerified }
func (d *diffBase) BaseContent(context.Context, kit.Repo, store.Snapshot, core.DocUID) (core.ContentOID, bool, error) {
	return d.oid, d.ok, nil
}

func TestSectionDiffBases(t *testing.T) {
	h := newHarness(t)
	uid := h.docs()[0].Doc.String()
	params := map[string]any{"doc_uid": uid, "base": "verified"}
	var diff gen.SectionDiff
	err := h.call(gen.MethodDocumentsSectionDiff, params, &diff)
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) || rpc.Data == nil || rpc.Data.PlumbCode != gen.PlumbCodeInvalidParams || rpc.Data.MessageKey != "diff.base_unavailable" {
		t.Fatalf("unregistered base: err = %v, want invalid_params diff.base_unavailable", err)
	}

	// A registered provider with no base for the document falls back to the previous commit.
	h2 := newHarness(t, &diffBase{kit.Provider{Pack: "test", Version: "1", Kind: kit.KindDiffBaseProvider, ID: "verified"}, core.ContentOID{}, false})
	uid = h2.docs()[0].Doc.String()
	if err := h2.call(gen.MethodDocumentsSectionDiff, map[string]any{"doc_uid": uid, "base": "verified"}, &diff); err != nil {
		t.Fatal(err)
	}
	if !diff.FellBack || diff.Base != gen.DiffBasePreviousCommit {
		t.Fatalf("fallback diff = %+v", diff)
	}
}

// extraEdges is a ConnectionProvider that lists n fixed edges, to test paging across providers.
type extraEdges struct {
	kit.Provider
	n int
}

func (e extraEdges) Connections(_ context.Context, _ kit.Repo, _ store.Snapshot, _ core.DocUID, page store.Page) ([]gen.Connection, store.Cursor, error) { //nolint:gocritic // hugeParam: the kit.ConnectionProvider signature
	start := 0
	if page.Cursor != "" {
		if _, err := fmt.Sscanf(string(page.Cursor), "%d", &start); err != nil {
			return nil, "", store.ErrInvalidCursor
		}
	}
	end := min(start+page.Limit, e.n)
	var out []gen.Connection
	for i := start; i < end; i++ {
		out = append(out, gen.Connection{
			Direction: gen.EdgeDirectionOut, Kind: gen.ConnectionKindRelated, Tier: gen.RelationshipTierStructural,
			Basis: gen.BasisInferred, TargetKind: gen.TargetKindFile, Path: fmt.Sprintf("extra/%d.md", i), Label: "extra",
		})
	}
	var next store.Cursor
	if end < e.n {
		next = store.Cursor(strconv.Itoa(end))
	}
	return out, next, nil
}

func TestConnectionsAsksEveryProviderAndPages(t *testing.T) {
	h := newHarness(t, extraEdges{kit.Provider{Pack: "test", Version: "1", Kind: kit.KindConnectionProvider, ID: "test/extra"}, 5})
	var uid string
	for _, d := range h.docs() {
		if len(h.connections(d.Doc.String(), "out")) > 5 {
			uid = d.Doc.String()
			break
		}
	}
	if uid == "" {
		uid = h.docs()[0].Doc.String()
	}
	all := h.connections(uid, "both")
	extra := 0
	for _, e := range all {
		if e.Kind == gen.ConnectionKindRelated {
			extra++
		}
	}
	if extra != 5 {
		t.Fatalf("the extra provider's edges = %d, want 5", extra)
	}
	var paged []gen.Connection
	cursor := ""
	for range len(all) + 2 {
		p := map[string]any{"doc_uid": uid, "direction": "both", "limit": 2}
		if cursor != "" {
			p["cursor"] = cursor
		}
		var res gen.ConnectionsResult
		if err := h.call(gen.MethodDocumentsConnections, p, &res); err != nil {
			t.Fatal(err)
		}
		if len(res.Edges) > 2 {
			t.Fatalf("page of %d edges, limit 2", len(res.Edges))
		}
		paged = append(paged, res.Edges...)
		if cursor = res.NextCursor; cursor == "" {
			break
		}
	}
	if len(paged) != len(all) {
		t.Fatalf("paged %d edges, unpaged %d", len(paged), len(all))
	}
	var res gen.ConnectionsResult
	err := h.call(gen.MethodDocumentsConnections, map[string]any{"doc_uid": uid, "direction": "both", "cursor": "bogus"}, &res)
	if err == nil {
		t.Fatal("a cursor this op did not issue was accepted")
	}
}
