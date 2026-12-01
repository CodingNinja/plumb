package conformance

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// TestRealFolderAndFilePages (tq-03; b2-43, b2-48): on the real service, over a git repository and over a plain
// folder, folders.list lists exactly the direct children of a folder, pages to the same list, and shows every
// document of documents.list under its folder; files.page knows each document and marks it as one, and answers an
// unknown file without an error.
func TestRealFolderAndFilePages(t *testing.T)  { folderAndFilePages(t, openReal(t, false)) }
func TestPlainFolderAndFilePages(t *testing.T) { folderAndFilePages(t, openRealPlain(t)) }

func folderAndFilePages(t *testing.T, r *realEnv) {
	t.Helper()
	guardTree(t, r.env.Root)
	p := r.fixtureParams()

	list := func(dir string, limit int) []map[string]any {
		return r.pageAll(gen.MethodFoldersList, map[string]any{"scope": r.scope, "path": dir}, "entries", limit)
	}
	root := list("", 200)
	if len(root) == 0 {
		t.Fatal("folders.list of the root is empty")
	}
	if paged := list("", 2); len(paged) != len(root) {
		t.Errorf("the root pages to %d entries at 2 a page, %d at once", len(paged), len(root))
	} else {
		for i := range root {
			if asStr(paged[i], "path") != asStr(root[i], "path") {
				t.Errorf("entry %d: paged %s, whole %s", i, asStr(paged[i], "path"), asStr(root[i], "path"))
			}
		}
	}
	for _, e := range root {
		if strings.Contains(asStr(e, "path"), "/") {
			t.Errorf("root entry %v is not a direct child", e)
		}
		if asStr(e, "name") == "" || asStr(e, "kind") == "" {
			t.Errorf("root entry %v has no name or kind", e)
		}
	}

	// Every document is listed in its own folder, once, with its uid; and files.page agrees it is a document.
	dirs := map[string]bool{}
	for _, d := range p.docs {
		dirs[dirOf(asStr(d, "path"))] = true
	}
	checked := 0
	for dir := range dirs {
		entries := list(dir, 200)
		for _, d := range p.docs {
			if dirOf(asStr(d, "path")) != dir {
				continue
			}
			n := 0
			for _, e := range entries {
				if asStr(e, "path") == asStr(d, "path") {
					n++
					if e["is_document"] != true || asStr(e, "doc_uid") != asStr(d, "doc_uid") {
						t.Errorf("%s is listed as %v, want the document %s", asStr(d, "path"), e, asStr(d, "doc_uid"))
					}
				}
			}
			if n != 1 {
				t.Errorf("document %s appears %d times in folder %q", asStr(d, "path"), n, dir)
			}
			checked++
		}
	}
	if checked != len(p.docs) {
		t.Errorf("checked %d of %d documents", checked, len(p.docs))
	}
	if !r.bound(gen.MethodFilesPage) {
		return
	}
	for _, d := range p.docs[:min(len(p.docs), 5)] {
		res := r.ok(gen.MethodFilesPage, map[string]any{"scope": r.scope, "path": asStr(d, "path")})
		if res["known"] != true || res["is_document"] != true {
			t.Errorf("files.page %s = %v, want a known document", asStr(d, "path"), res)
		}
	}
	none := r.ok(gen.MethodFilesPage, map[string]any{"scope": r.scope, "path": "no/such/file.go"})
	if none["known"] != false || len(asList(none["documents"])) != 0 {
		t.Errorf("files.page of an unknown file = %v", none)
	}
	r.wantCode(gen.MethodFilesPage, map[string]any{"scope": r.scope, "path": "../escape.go"}, gen.PlumbCodeInvalidParams)
	r.wantCode(gen.MethodFoldersList, map[string]any{"scope": r.scope, "path": "../escape"}, gen.PlumbCodeInvalidParams)
}

func dirOf(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[:i]
	}
	return ""
}
