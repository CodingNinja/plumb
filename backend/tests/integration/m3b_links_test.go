package integration

import (
	"encoding/json/v2"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport"
	"plumb.app/backend/internal/testsupport/expect"
	"plumb.app/backend/internal/testsupport/m3env"
)

// resolvedLink is one stored link resolution of the default snapshot with the document and line it came from.
type resolvedLink struct {
	Path string
	Line int
	Raw  string
	store.LinkResolution
}

// coldEnv indexes the repository folder name of a sandbox of the profile.
func coldEnv(t *testing.T, profile, name string) *m3env.Env {
	t.Helper()
	sb := testsupport.Sandbox(t, profile, name)
	e := m3env.Open(t, filepath.Join(sb, name), m3env.Options{ParseTimeout: parseTimeout})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "Cold")
	return e
}

// defaultResolutions lists every link resolution of the default snapshot, joined to its document path and line.
func defaultResolutions(t *testing.T, e *m3env.Env) []resolvedLink {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	contents, err := recindex.NewContents(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewContents")
	lr, err := recindex.NewLinkResolutions(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewLinkResolutions")
	key := defaultKey(t, e)
	paths := map[core.ContentOID]string{}
	docs := snapshotDocs(t, e, key)
	for p := range docs {
		paths[docs[p].Content] = p
	}
	links := map[store.LinkKey]store.LinkRecord{}
	for oid := range paths {
		ls := pageAll(t, "Links", func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
			return contents.Links(t.Context(), oid, p)
		})
		for i := range ls {
			links[ls[i].Key] = ls[i]
		}
	}
	var out []resolvedLink
	for _, r := range pageAll(t, "Resolutions", func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return lr.Resolutions(t.Context(), key, p)
	}) {
		l := links[r.Link]
		out = append(out, resolvedLink{Path: paths[r.Link.ContentOID], Line: l.Line, Raw: l.Raw, LinkResolution: r})
	}
	return out
}

func at(rows []resolvedLink, path string, line int) []resolvedLink {
	var out []resolvedLink
	for i := range rows {
		if rows[i].Path == path && rows[i].Line == line {
			out = append(out, rows[i])
		}
	}
	return out
}

// TestM3bLinkResolutions: the link statuses of the edge and small fixtures (§10.5, §10.17).
func TestM3bLinkResolutions(t *testing.T) {
	t.Parallel() // minutes under -race: overlap the package's other tests (go test's 10 min limit)
	t.Run("brokenLinks", func(t *testing.T) {
		e := coldEnv(t, "small", "telltale")
		rows := defaultResolutions(t, e)
		wantStatus := map[string]store.LinkStatus{
			"integrity.broken_link@1":     store.LinkMissingFile,
			"integrity.broken_anchor@1":   store.LinkMissingAnchor,
			"integrity.case_mismatch@1":   store.LinkCaseMismatch,
			"integrity.link_to_renamed@1": store.LinkMissingFile,
		}
		findings := expect.Load(t, "small").Findings(expect.Match{Scenario: "brokenLinks", Repo: "telltale"})
		if len(findings) != 4 {
			t.Fatalf("brokenLinks has %d expected findings, want 4", len(findings))
		}
		for _, f := range findings {
			var det struct {
				Suggestion string `json:"suggestion"`
				Target     string `json:"target"`
			}
			storetest.NoErr(t, json.Unmarshal(f.Details, &det), "details")
			got := at(rows, f.Path, f.Line)
			var hit *resolvedLink
			for i := range got {
				if strings.Contains(got[i].Raw, strings.TrimSuffix(strings.TrimPrefix(f.Needle, "("), ")")) {
					hit = &got[i]
				}
			}
			if hit == nil {
				t.Errorf("%s: no resolution at %s:%d for %s (rows there: %+v)", f.Rule, f.Path, f.Line, f.Needle, got)
				continue
			}
			if hit.Status != wantStatus[f.Rule] {
				t.Errorf("%s at %s:%d: status %s, want %s", f.Rule, f.Path, f.Line, hit.Status, wantStatus[f.Rule])
			}
			if f.Rule == "integrity.link_to_renamed@1" {
				want := path.Join(path.Dir(f.Path), det.Suggestion)
				if hit.RenamedTo.String() != want {
					t.Errorf("%s:%d renamed_to %q, want %q", f.Path, f.Line, hit.RenamedTo, want)
				}
			} else if !hit.RenamedTo.IsZero() {
				t.Errorf("%s:%d has renamed_to %q, want none", f.Path, f.Line, hit.RenamedTo)
			}
		}
	})

	t.Run("sparseCheckout", func(t *testing.T) {
		e := coldEnv(t, "edge", "sparseCheckout")
		rows := defaultResolutions(t, e)
		var notOut []string
		for _, r := range rows {
			if r.Path == "docs/guide.md" && r.Status == store.LinkOKNotCheckedOut {
				notOut = append(notOut, r.TargetFile.String())
			}
		}
		slices.Sort(notOut)
		if want := []string{"services/api/README.md", "services/api/openapi.md", "services/worker/README.md"}; !slices.Equal(notOut, want) {
			t.Errorf("guide.md ok_not_checked_out targets = %v, want %v", notOut, want)
		}
		for _, f := range expect.Load(t, "edge").Findings(expect.Match{Scenario: "sparseCheckout", Repo: "sparseCheckout"}) {
			got := at(rows, f.Path, f.Line)
			if len(got) != 1 || got[0].Status != store.LinkMissingFile {
				t.Errorf("%s:%d resolution = %+v, want one missing_file", f.Path, f.Line, got)
			}
		}
		for _, r := range rows {
			if r.Status == store.LinkMissingFile && (r.Path != "docs/guide.md" || !strings.Contains(r.Raw, "gone.md")) {
				t.Errorf("unexpected missing_file %s:%d %s", r.Path, r.Line, r.Raw)
			}
		}
	})

	t.Run("caseOnlyRename", func(t *testing.T) {
		e := coldEnv(t, "edge", "caseOnlyRename")
		rows := defaultResolutions(t, e)
		ex := expect.Load(t, "edge")
		for _, f := range ex.Findings(expect.Match{Scenario: "caseOnlyRename", Repo: "caseOnlyRename"}) {
			got := at(rows, f.Path, f.Line)
			if len(got) != 1 || got[0].Status != store.LinkCaseMismatch {
				t.Errorf("%s:%d resolution = %+v, want one case_mismatch", f.Path, f.Line, got)
			}
		}
		for _, r := range rows {
			if r.Status == store.LinkCaseMismatch && r.Path != "docs/legacy.md" {
				t.Errorf("case_mismatch outside docs/legacy.md: %s:%d %s", r.Path, r.Line, r.Raw)
			}
		}
		for _, p := range []string{"docs/setup.md", "docs/usage.md"} {
			n := 0
			for _, r := range rows {
				if r.Path == p {
					n++
				}
			}
			if n == 0 {
				t.Errorf("%s has no resolutions", p)
			}
		}

		// README.md continues readme.md's uid through an oid-paired rename.
		x, err := e.Files.Index(t.Context(), e.ID)
		storetest.NoErr(t, err, "Files.Index")
		docs, err := recindex.NewDocuments(x.DB(), e.ID.String())
		storetest.NoErr(t, err, "NewDocuments")
		rec, err := docs.DocumentAt(t.Context(), defaultKey(t, e), repoPath(t, "README.md"))
		storetest.NoErr(t, err, "DocumentAt README.md")
		ps, err := docs.Paths(t.Context(), rec.Doc)
		storetest.NoErr(t, err, "Paths")
		var names []string
		for _, p := range ps {
			names = append(names, p.Path.String())
		}
		if !slices.Contains(names, "readme.md") || !slices.Contains(names, "README.md") {
			t.Errorf("uid %s has paths %v, want readme.md and README.md", rec.Doc, names)
		}
	})
}
