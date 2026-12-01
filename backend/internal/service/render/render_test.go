package render_test

import (
	"encoding/json/v2"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/render"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/testsupport/perfwarn"
)

const fixture = "entropy-small/telltale"

const (
	brokenDoc = "docs/mp08-links.md"
	bigDoc    = "docs/mp08-big.md"
)

// env is a daemon over a sandbox copy of telltale with two extra uncommitted documents: one with a broken link,
// one of 5,000 lines. They exist only in the working tree, so reading them exercises the worktree-file path.
type env struct {
	t    *testing.T
	root string
	rt   kit.Repo
	cat  *kit.Catalogue
}

func open(t *testing.T) *env {
	t.Helper()
	root := daemontest.SandboxCopy(t, fixture)
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(brokenDoc, "# Links\n\nSee [the gone page](./nothing-here.md) and [the readme](../README.md).\n\nAn [anchor](../README.md#no-such-heading-anywhere).\n")
	var big strings.Builder
	for i := range 5000 / 5 {
		fmt.Fprintf(&big, "## Section %d\n\nParagraph %d has `inline code` and a [link](../README.md).\n\n", i, i)
	}
	write(bigDoc, big.String())
	d := daemontest.OpenDaemon(t, daemontest.Config(t, t.TempDir()))
	rt, err := d.Register(t.Context(), root)
	if err != nil {
		t.Fatal(err)
	}
	daemontest.WaitIdle(t, rt)
	var contribs []kit.Contribution
	for _, f := range render.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(d, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	return &env{t: t, root: root, rt: rt, cat: cat}
}

func (e *env) scope() map[string]any {
	return map[string]any{"repo_id": e.rt.ID().String(), "kind": "working_tree"}
}

func (e *env) call(method string, params map[string]any, out any) error {
	e.t.Helper()
	if _, ok := params["scope"]; !ok {
		params["scope"] = e.scope()
	}
	raw, err := json.Marshal(params)
	if err != nil {
		e.t.Fatal(err)
	}
	res, err := e.cat.Ops()[method](e.t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, err := json.Marshal(res)
	if err != nil {
		e.t.Fatal(err)
	}
	if err := json.Unmarshal(b, out); err != nil {
		e.t.Fatalf("%s result: %v", method, err)
	}
	return nil
}

// docs lists the working tree snapshot's documents straight from the store.
func (e *env) docs() []store.SnapshotDocumentRecord {
	e.t.Helper()
	snap, err := kit.ResolveScope(e.t.Context(), e.rt, gen.Scope{RepoID: e.rt.ID().String(), Kind: gen.ScopeKindWorkingTree})
	if err != nil {
		e.t.Fatal(err)
	}
	var out []store.SnapshotDocumentRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := e.rt.Readers().Documents.SnapshotDocuments(e.t.Context(), snap.Key, page)
		if err != nil {
			e.t.Fatal(err)
		}
		out = append(out, rows...)
		if next == "" {
			return out
		}
		page.Cursor = next
	}
}

func (e *env) uid(path string) string {
	e.t.Helper()
	for _, d := range e.docs() { //nolint:gocritic // rangeValCopy: a test helper
		if d.Path.String() == path {
			return d.Doc.String()
		}
	}
	e.t.Fatalf("no document %s in the working tree snapshot", path)
	return ""
}

// renderAll renders every page of a document with the given page size and returns them.
func (e *env) renderAll(uid string, limit int) []gen.RenderPage {
	e.t.Helper()
	var pages []gen.RenderPage
	cursor := ""
	for {
		p := map[string]any{"doc_uid": uid, "cursor": cursor}
		if limit > 0 {
			p["limit"] = limit
		}
		var page gen.RenderPage
		if err := e.call(gen.MethodDocumentsRender, p, &page); err != nil {
			e.t.Fatalf("documents.render %s: %v", uid, err)
		}
		if err := page.Validate(); err != nil {
			e.t.Fatalf("documents.render %s does not validate: %v", uid, err)
		}
		pages = append(pages, page)
		if page.NextCursor == "" {
			return pages
		}
		if len(pages) > 100000 {
			e.t.Fatal("paging does not end")
		}
		cursor = page.NextCursor
	}
}

func ids(pages []gen.RenderPage) []string {
	var out []string
	for i := range pages {
		for j := range pages[i].Blocks {
			out = append(out, pages[i].Blocks[j].ID)
		}
	}
	return out
}

func TestReader(t *testing.T) {
	e := open(t)
	t.Run("every document renders and validates, paging returns each block once", func(t *testing.T) {
		e.t = t
		docs := e.docs()
		if len(docs) < 10 {
			t.Fatalf("only %d documents in the snapshot", len(docs))
		}
		for _, d := range docs {
			uid := d.Doc.String()
			whole := e.renderAll(uid, 2000)
			small := e.renderAll(uid, 3)
			got, want := ids(small), ids(whole)
			if !slices.Equal(got, want) || int64(len(got)) != whole[0].TotalBlocks {
				t.Fatalf("%s: paged blocks %d, whole %d, total_blocks %d", d.Path, len(got), len(want), whole[0].TotalBlocks)
			}
			if small[0].Anchors == nil || len(small) > 1 && len(small[1].Anchors) != 0 {
				t.Fatalf("%s: anchors must come on the first page only", d.Path)
			}
			if whole[0].ContentOid != d.Content.String() || whole[0].DocUID != uid {
				t.Fatalf("%s: page names %s %s", d.Path, whole[0].DocUID, whole[0].ContentOid)
			}
		}
	})

	t.Run("a broken link renders with status missing_file", func(t *testing.T) {
		e.t = t
		pages := e.renderAll(e.uid(brokenDoc), 0)
		raw, err := json.Marshal(pages[0])
		if err != nil {
			t.Fatal(err)
		}
		s := string(raw)
		for _, want := range []string{`"status":"missing_file"`, `"status":"ok"`, `"status":"missing_anchor"`, `docs/nothing-here.md`} {
			if !strings.Contains(s, want) {
				t.Errorf("render of %s lacks %s:\n%s", brokenDoc, want, s)
			}
		}
	})

	t.Run("pages hold at most the default and maximum blocks", func(t *testing.T) {
		e.t = t
		uid := e.uid(bigDoc)
		start := time.Now()
		pages := e.renderAll(uid, 0)
		perfwarn.Check(t, "render.5k-lines+first-page", time.Since(start), 300*time.Millisecond)
		if pages[0].TotalBlocks < 1000 || len(pages[0].Blocks) != 400 || len(pages) != int((pages[0].TotalBlocks+399)/400) {
			t.Fatalf("default paging: total %d, first page %d blocks, %d pages", pages[0].TotalBlocks, len(pages[0].Blocks), len(pages))
		}
		var over gen.RenderPage
		if err := e.call(gen.MethodDocumentsRender, map[string]any{"doc_uid": uid, "limit": 2000}, &over); err != nil {
			t.Fatal(err)
		}
		if len(over.Blocks) < 1 || len(over.Blocks) > 2000 || over.NextCursor == "" {
			t.Fatalf("limit 2000 gave %d blocks (next %q)", len(over.Blocks), over.NextCursor)
		}
		for i := range pages {
			if raw, err := json.Marshal(pages[i]); err != nil || len(raw) > 768<<10 {
				t.Fatalf("page %d is %d bytes (%v), over 768 KiB", i, len(raw), err)
			}
		}
		if err := e.call(gen.MethodDocumentsRender, map[string]any{"doc_uid": uid, "limit": 2001}, &over); !errors.Is(err, gen.ErrInvalidParams) {
			t.Fatalf("limit 2001: %v, want invalid_params", err)
		}
		if got, want := ids(pages), ids(e.renderAll(uid, 2000)); !slices.Equal(got, want) {
			t.Fatalf("default and maximum paging disagree: %d and %d blocks", len(got), len(want))
		}
	})

	t.Run("a stale content oid or cursor answers stale_snapshot, a foreign cursor invalid_params", func(t *testing.T) {
		e.t = t
		uid := e.uid(bigDoc)
		var page gen.RenderPage
		err := e.call(gen.MethodDocumentsRender, map[string]any{"doc_uid": uid, "content_oid": strings.Repeat("0", 40)}, &page)
		if code(err) != gen.PlumbCodeStaleSnapshot {
			t.Fatalf("stale content_oid: %v", err)
		}
		if err := e.call(gen.MethodDocumentsRender, map[string]any{"doc_uid": uid, "limit": 10}, &page); err != nil {
			t.Fatal(err)
		}
		var src gen.SourcePage
		if err := e.call(gen.MethodDocumentsSource, map[string]any{"doc_uid": uid, "cursor": page.NextCursor}, &src); code(err) != gen.PlumbCodeInvalidParams {
			t.Fatalf("a render cursor given to documents.source: %v", err)
		}
		other := e.uid(brokenDoc)
		if err := e.call(gen.MethodDocumentsRender, map[string]any{"doc_uid": other, "cursor": page.NextCursor}, &page); code(err) != gen.PlumbCodeStaleSnapshot {
			t.Fatalf("a cursor of another document: %v", err)
		}
	})

	t.Run("documents.source pages every line once", func(t *testing.T) {
		e.t = t
		for _, path := range []string{bigDoc, "README.md"} {
			uid := e.uid(path)
			disk, err := os.ReadFile(filepath.Join(e.root, path)) //nolint:gosec // G304: a path of the sandbox this test built
			if err != nil {
				t.Fatal(err)
			}
			want := strings.Split(strings.TrimSuffix(string(disk), "\n"), "\n")
			var got []gen.SourceLine
			cursor := ""
			for {
				var page gen.SourcePage
				p := map[string]any{"doc_uid": uid, "cursor": cursor, "limit": 700}
				if err := e.call(gen.MethodDocumentsSource, p, &page); err != nil {
					t.Fatal(err)
				}
				if err := page.Validate(); err != nil {
					t.Fatal(err)
				}
				if page.TotalLines != int64(len(want)) || page.SizeBytes != int64(len(disk)) {
					t.Fatalf("%s: total_lines %d size %d, want %d %d", path, page.TotalLines, page.SizeBytes, len(want), len(disk))
				}
				got = append(got, page.Lines...)
				if cursor = page.NextCursor; cursor == "" {
					break
				}
			}
			if len(got) != len(want) {
				t.Fatalf("%s: %d lines, want %d", path, len(got), len(want))
			}
			off := 0
			for i, l := range got {
				if l.Number != int64(i+1) || l.Text != want[i] || l.StartOffset != int64(off) {
					t.Fatalf("%s line %d: %+v, want %q at offset %d", path, i+1, l, want[i], off)
				}
				off += len(want[i]) + 1
			}
		}
	})

	t.Run("code.peek returns the lines of a symbol named in the fixture", func(t *testing.T) {
		e.t = t
		sym, file, start, end := e.someSymbol()
		var peek gen.CodePeek
		if err := e.call(gen.MethodCodePeek, map[string]any{"symbol": sym}, &peek); err != nil {
			t.Fatalf("code.peek %q: %v", sym, err)
		}
		if err := peek.Validate(); err != nil {
			t.Fatal(err)
		}
		disk, err := os.ReadFile(filepath.Join(e.root, file)) //nolint:gosec // G304: a path of the sandbox this test built
		if err != nil {
			t.Fatal(err)
		}
		lines := strings.Split(string(disk), "\n")
		if peek.Path != file || peek.Lines.StartLine != int64(start) || peek.Lines.Language == "" {
			t.Fatalf("peek of %q: path %s from %d language %q, want %s from %d", sym, peek.Path, peek.Lines.StartLine, peek.Lines.Language, file, start)
		}
		want := lines[start-1 : min(end, start+399)]
		if !slices.Equal(peek.Lines.Lines, want) {
			t.Fatalf("peek of %q lines %v, want %v", sym, peek.Lines.Lines, want)
		}
		var byPath gen.CodePeek
		p := map[string]any{"path": file, "line_range": map[string]any{"start": start, "end": start + 1}}
		if err := e.call(gen.MethodCodePeek, p, &byPath); err != nil || len(byPath.Lines.Lines) != 2 || byPath.Lines.Lines[0] != lines[start-1] {
			t.Fatalf("peek by path and range: %+v, %v", byPath.Lines, err)
		}
		if err := e.call(gen.MethodCodePeek, map[string]any{"symbol": "NoSuchSymbolAnywhere9"}, &byPath); code(err) != gen.PlumbCodeNotFound {
			t.Fatalf("peek of an unknown symbol: %v", err)
		}
		if err := e.call(gen.MethodCodePeek, map[string]any{"path": file, "line_range": map[string]any{"start": 999999, "end": 1000000}}, &byPath); err == nil {
			t.Fatal("peek past the end of the file succeeded")
		}
	})
}

// someSymbol finds a code symbol of the snapshot: its name, file and 1-based line range.
func (e *env) someSymbol() (name, file string, start, end int) {
	e.t.Helper()
	snap, err := kit.ResolveScope(e.t.Context(), e.rt, gen.Scope{RepoID: e.rt.ID().String(), Kind: gen.ScopeKindWorkingTree})
	if err != nil {
		e.t.Fatal(err)
	}
	for f, err := range e.rt.Readers().Overlays.EffectiveFiles(e.t.Context(), snap.Key) {
		if err != nil {
			e.t.Fatal(err)
		}
		if f.Kind != store.FileSource || f.Content.IsZero() {
			continue
		}
		syms, _, err := e.rt.Readers().Contents.Symbols(e.t.Context(), f.Content, store.Page{Limit: 50})
		if err != nil {
			e.t.Fatal(err)
		}
		for i := range syms {
			s := &syms[i]
			// A unique name keeps the lookup unambiguous across files.
			named, _, err := e.rt.Readers().Contents.SymbolsNamed(e.t.Context(), s.Name, store.Page{Limit: 5})
			if err != nil {
				e.t.Fatal(err)
			}
			if len(named) == 1 && s.EndLine > s.StartLine {
				return s.Name, f.Path.String(), s.StartLine, s.EndLine
			}
		}
	}
	e.t.Fatal("the fixture has no uniquely named multi-line code symbol")
	return "", "", 0, 0
}

// code is the plumb_code of an op's error, "" for none.
func code(err error) gen.PlumbCode {
	var rpc *gen.RPCError
	if errors.As(err, &rpc) && rpc.Data != nil {
		return rpc.Data.PlumbCode
	}
	return ""
}
