package world_test

import (
	"io/fs"
	"os"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// demoRoot is fixtures-demo/ at the repository root, two levels above backend/.
const demoRoot = "../../../../fixtures-demo"

func loadWorld(t *testing.T) *world.World {
	t.Helper()
	root, err := os.OpenRoot(demoRoot)
	if err != nil {
		t.Fatalf("open %s: %v (run make demo-data)", demoRoot, err)
	}
	t.Cleanup(func() { _ = root.Close() })
	w, err := world.Load(root)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	return w
}

func TestLoadValidatesAndIndexes(t *testing.T) {
	w := loadWorld(t)
	if w.Manifest.Kind != world.ManifestKind || w.Manifest.WorldVersion != world.SupportedVersion {
		t.Fatalf("manifest = %+v", w.Manifest)
	}
	if got, want := w.Manifest.AsOf.Format(time.RFC3339), "2026-10-23T09:00:00Z"; got != want {
		t.Errorf("as_of = %s, want %s (09:00 UTC on the day after the fixture HEAD commit)", got, want)
	}
	for _, name := range []string{"telltale", "helm-ios", "edge-proxy", "empty-notes", "telltale-shallow"} {
		if _, ok := w.RepoByName(name); !ok {
			t.Errorf("repo %s is missing", name)
		}
	}
	tt, _ := w.RepoByName("telltale")
	d, ok := w.DocByPath(tt.ID, "docs/architecture-final-v2.md")
	if !ok {
		t.Fatal("docs/architecture-final-v2.md is not indexed by path")
	}
	if got, ok := w.Doc(d.ID); !ok || got.Path != d.Path || !strings.HasPrefix(d.ID, "d_") || len(d.ID) != 14 {
		t.Errorf("doc id %q does not round-trip as d_ + 12 hex", d.ID)
	}
	src, err := w.Source(d.ID)
	if err != nil || !strings.HasPrefix(string(src), "# Architecture") {
		t.Errorf("Source(architecture-final-v2) = %q, %v", firstLine(string(src)), err)
	}
}

func firstLine(s string) string {
	line, _, _ := strings.Cut(s, "\n")
	return line
}

// TestLoadRejectsBrokenReferences copies the committed world, breaks one reference at a time and expects Load to
// name the problem.
func TestLoadRejectsBrokenReferences(t *testing.T) {
	w := loadWorld(t)
	tt, _ := w.RepoByName("telltale")
	cases := []struct {
		name   string
		file   string
		old    string
		new    string
		expect string
	}{
		{"finding with an unknown doc", "world/findings.json", `"subject_id": "` + w.Findings[0].SubjectID + `"`, `"subject_id": "d_000000000000"`, "subject doc d_000000000000 does not exist"},
		{"item with an unknown subject", "world/today.json", `"subject_id": "` + w.Items[0].SubjectID + `"`, `"subject_id": "d_ffffffffffff"`, "subject doc d_ffffffffffff does not exist"},
		{"unknown repo", "world/docs.json", `"repo_id": "` + tt.ID + `"`, `"repo_id": "r_unknown"`, "unknown repo r_unknown"},
		{"wrong kind", "manifest.json", `"plumb-demo"`, `"other"`, "manifest kind"},
		{"duplicate finding id", "world/findings.json", `"id": "` + w.Findings[1].ID + `"`, `"id": "` + w.Findings[0].ID + `"`, "duplicate finding id"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := copyDemo(t)
			data, err := dir.ReadFile(tc.file)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), tc.old) {
				t.Fatalf("%s does not contain %q", tc.file, tc.old)
			}
			if err := dir.WriteFile(tc.file, []byte(strings.Replace(string(data), tc.old, tc.new, 1)), 0o600); err != nil {
				t.Fatal(err)
			}
			if _, err := world.Load(dir); err == nil || !strings.Contains(err.Error(), tc.expect) {
				t.Fatalf("Load error = %v, want it to contain %q", err, tc.expect)
			}
		})
	}
}

// copyDemo copies the whole committed demo directory into a temp dir, so a test can break one file.
func copyDemo(t *testing.T) *os.Root {
	t.Helper()
	src, err := os.OpenRoot(demoRoot)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = src.Close() }()
	dst, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = dst.Close() })
	err = fs.WalkDir(src.FS(), ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p == "." {
				return nil
			}
			return dst.MkdirAll(p, 0o750)
		}
		data, err := src.ReadFile(p)
		if err != nil {
			return err
		}
		return dst.WriteFile(p, data, 0o600)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}
