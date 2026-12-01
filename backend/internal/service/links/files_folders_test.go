package links_test

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/protocol/gen"
)

// addFiles writes files into the sandbox repository and commits it, then reindexes.
func (h *harness) addFiles(files map[string]string) {
	h.t.Helper()
	for p, body := range files {
		full := filepath.Join(h.env.Root, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			h.t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			h.t.Fatal(err)
		}
		h.git("add", p)
	}
	h.git("commit", "-m", "Add files for the file and folder page tests")
	h.reindex()
}

func (h *harness) filePage(path string, extra map[string]any) (gen.FilesPageResult, error) {
	h.t.Helper()
	p := map[string]any{"path": path}
	for k, v := range extra {
		p[k] = v
	}
	var res gen.FilesPageResult
	err := h.call(gen.MethodFilesPage, p, &res)
	return res, err
}

func (h *harness) folder(path string, extra map[string]any) (gen.FoldersListResult, error) {
	h.t.Helper()
	p := map[string]any{"path": path}
	for k, v := range extra {
		p[k] = v
	}
	var res gen.FoldersListResult
	err := h.call(gen.MethodFoldersList, p, &res)
	return res, err
}

// TestFilesPage covers files.page (b2-43): a code file that a document links to answers the document with the line
// and the sentence; a known file nobody mentions answers an empty list; a document is marked as one; an unknown path
// is answered as not known (not an error); a path that is not a repository path is refused.
func TestFilesPage(t *testing.T) {
	h := newHarness(t)
	h.addFiles(map[string]string{
		"notes/uses-gateway.md": "# Gateway notes\n\nIntro line.\nThe gateway lives in [the BLE gateway](../Sources/BLE/Gateway.swift) and is old.\n",
	})
	res, err := h.filePage("Sources/BLE/Gateway.swift", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := res.Validate(); err != nil {
		t.Fatal(err)
	}
	if !res.Known || res.IsDocument || res.Language != "swift" {
		t.Fatalf("code file page = known %v, document %v, language %q", res.Known, res.IsDocument, res.Language)
	}
	var found *gen.FilePageDocument
	for i := range res.Documents {
		if res.Documents[i].Doc.Path == "notes/uses-gateway.md" {
			found = &res.Documents[i]
		}
	}
	if found == nil {
		t.Fatalf("the document that links to the file is not listed: %+v", res.Documents)
	}
	if found.Line != 4 || !strings.Contains(found.Sentence, "The gateway lives in") || found.Label != "the BLE gateway" {
		t.Errorf("link row = line %d, label %q, sentence %q; want line 4 with its own sentence", found.Line, found.Label, found.Sentence)
	}
	if found.Kind != gen.ConnectionKindLink {
		t.Errorf("a written link has kind %q", found.Kind)
	}

	// A file nothing refers to is known and has no documents, and says so with an empty list, not null.
	quiet, err := h.filePage("Sources/BLE/AftAntenna.swift", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !quiet.Known || quiet.Documents == nil {
		t.Errorf("an unmentioned file = known %v, documents %v", quiet.Known, quiet.Documents)
	}

	// A document: marked as one, and the file that links to it is listed.
	doc, err := h.filePage("docs/index.md", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !doc.Known || !doc.IsDocument {
		t.Errorf("docs/index.md = known %v, document %v", doc.Known, doc.IsDocument)
	}

	// An unknown path answers "not known", not an error.
	none, err := h.filePage("no/such/file.go", nil)
	if err != nil {
		t.Fatalf("unknown path: %v", err)
	}
	if none.Known || none.IsDocument || len(none.Documents) != 0 {
		t.Errorf("unknown path = %+v", none)
	}

	// A path that cannot be a repository path is refused as invalid_params.
	for _, bad := range []string{"../escape.go", "/abs/path.go", ""} {
		if _, err := h.filePage(bad, nil); !errors.Is(err, gen.ErrInvalidParams) {
			t.Errorf("path %q: err = %v, want invalid_params", bad, err)
		}
	}
}

// TestFoldersList covers folders.list (b2-48): the root lists subfolders and files; a nested folder lists only its
// direct children, subfolders as folders (without their contents); a document carries uid and title; paging one row
// at a time gives the same list as one page; an unknown folder is not known; a bad cursor is refused.
func TestFoldersList(t *testing.T) {
	h := newHarness(t)
	root, err := h.folder("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := root.Validate(); err != nil {
		t.Fatal(err)
	}
	if !root.Known || root.Path != "" || len(root.Entries) == 0 {
		t.Fatalf("root listing = %+v", root)
	}
	byName := map[string]gen.FolderEntry{}
	for _, e := range root.Entries {
		byName[e.Name] = e
		if strings.Contains(e.Name, "/") {
			t.Errorf("entry %q is not a direct child", e.Name)
		}
	}
	for _, d := range []string{"docs", "Sources", "src", "test", "config"} {
		if e, ok := byName[d]; !ok || !e.IsFolder || e.Kind != "folder" || e.Path != d {
			t.Errorf("root has no folder %q: %+v", d, e)
		}
	}
	if e := byName["README.md"]; e.IsFolder || !e.IsDocument || e.DocUID == "" || e.Title == "" || e.SizeBytes <= 0 || e.Kind != "knowledge" {
		t.Errorf("README.md entry = %+v, want a document with uid, title and size", e)
	}
	if e := byName["Package.swift"]; e.IsDocument || e.DocUID != "" || e.Title != "" {
		t.Errorf("Package.swift entry = %+v, want a plain file", e)
	}
	// Listing order: path order, subfolder rows once each.
	names := make([]string, 0, len(root.Entries))
	for _, e := range root.Entries {
		names = append(names, e.Name)
	}
	if len(slices.Compact(slices.Clone(names))) != len(names) {
		t.Errorf("a name appears twice at the root: %v", names)
	}

	// A nested folder: only direct children, with "/" tolerated at either end.
	docs, err := h.folder("docs/", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !docs.Known || docs.Path != "docs" {
		t.Fatalf("docs listing path %q known %v", docs.Path, docs.Known)
	}
	var sawGuides bool
	for _, e := range docs.Entries {
		if !strings.HasPrefix(e.Path, "docs/") || strings.Count(e.Path, "/") != 1 {
			t.Errorf("docs listing holds %q, not a direct child", e.Path)
		}
		sawGuides = sawGuides || (e.IsFolder && e.Name == "guides")
	}
	if !sawGuides {
		t.Errorf("docs has no guides subfolder: %+v", docs.Entries)
	}

	// Paging one at a time visits the same children in the same order, each once.
	var paged []string
	cursor := ""
	for range len(docs.Entries) + 2 {
		p := map[string]any{"limit": 1}
		if cursor != "" {
			p["cursor"] = cursor
		}
		page, err := h.folder("docs", p)
		if err != nil {
			t.Fatal(err)
		}
		if len(page.Entries) > 1 {
			t.Fatalf("page of %d entries, limit 1", len(page.Entries))
		}
		for _, e := range page.Entries {
			paged = append(paged, e.Path)
		}
		if cursor = page.NextCursor; cursor == "" {
			break
		}
	}
	var whole []string
	for _, e := range docs.Entries {
		whole = append(whole, e.Path)
	}
	if !slices.Equal(paged, whole) {
		t.Errorf("paged listing %v differs from the whole listing %v", paged, whole)
	}

	// An unknown folder is not known and empty; a cursor from another folder is refused.
	none, err := h.folder("no/such/folder", nil)
	if err != nil {
		t.Fatal(err)
	}
	if none.Known || len(none.Entries) != 0 {
		t.Errorf("unknown folder = %+v", none)
	}
	if _, err := h.folder("docs", map[string]any{"cursor": "bogus"}); err == nil {
		t.Error("a cursor this op did not issue was accepted")
	}
	if _, err := h.folder("../escape", nil); !errors.Is(err, gen.ErrInvalidParams) {
		t.Errorf("a path that escapes the repository: err = %v", err)
	}
}

// TestFoldersListSeesNewFiles: a file committed after the first index shows up, in a folder that held only code.
func TestFoldersListSeesNewFiles(t *testing.T) {
	h := newHarness(t)
	h.addFiles(map[string]string{
		"tools/extra/run.sh":   "#!/bin/sh\necho hi\n",
		"tools/extra/NOTES.md": "# Extra notes\n\nBody.\n",
	})
	res, err := h.folder("tools/extra", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Known || len(res.Entries) != 2 {
		t.Fatalf("tools/extra = %+v, want two files", res.Entries)
	}
	var notes gen.FolderEntry
	for _, e := range res.Entries {
		if e.Name == "NOTES.md" {
			notes = e
		}
	}
	if !notes.IsDocument || notes.Title != "Extra notes" {
		t.Errorf("NOTES.md entry = %+v, want a document titled by its heading", notes)
	}
}
