package parse

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/testsupport"
)

// TestFixtureSmoke parses every Markdown file of the telltale fixture repo.
func TestFixtureSmoke(t *testing.T) {
	fsys := os.DirFS(testsupport.Fixture(t, "small", "telltale"))
	n := 0
	err := fs.WalkDir(fsys, ".", func(p string, e fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if e.IsDir() && e.Name() == ".git" {
			return filepath.SkipDir
		}
		if e.IsDir() || !strings.HasSuffix(p, ".md") {
			return nil
		}
		src, err := fs.ReadFile(fsys, p)
		if err != nil {
			return err
		}
		r, err := Parse(t.Context(), src, Options{Path: p})
		if err != nil {
			t.Errorf("%s: %v", p, err)
			return nil
		}
		checkInvariants(t, src, r.Doc)
		if r.Doc.ParseStatus != doc.ParseComplete {
			t.Errorf("%s: parse status %q", p, r.Doc.ParseStatus)
		}
		n++
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n == 0 {
		t.Fatal("no Markdown files in the telltale fixture")
	}
}

// TestHugeDocMinified checks the hugeDoc expectation: the one-line 1.8 MB
// minified document ends partial_timeout, deterministically.
func TestHugeDocMinified(t *testing.T) {
	path := testsupport.Fixture(t, "edge", "hugeDoc/docs/minified.md")
	src, err := fs.ReadFile(os.DirFS(filepath.Dir(path)), filepath.Base(path))
	if err != nil {
		t.Fatal(err)
	}
	r, err := Parse(t.Context(), src, Options{Path: "docs/minified.md"})
	if err != nil {
		t.Fatal(err)
	}
	d := r.Doc
	if d.ParseStatus != doc.ParsePartialTimeout || d.LineCount != 1 || d.ByteSize != 1800008 {
		t.Errorf("minified.md: status %q, %d lines, %d bytes; want partial_timeout, 1, 1800008",
			d.ParseStatus, d.LineCount, d.ByteSize)
	}
}
