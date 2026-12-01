package pipeline_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/infra"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m2env"
	"plumb.app/backend/internal/testsupport/m3env"
)

// overlayRepo makes a repository on main with five documents, a branch "feature" checked out in the linked
// worktree ../feat (so it is tracked, m3b-14) whose one commit renames a heading of docs/a.md, and a detached
// linked worktree ../wt with an uncommitted edit of docs/a.md. Both overlays change exactly one document.
func overlayRepo(t *testing.T) (root, feat, wt string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root, feat, wt = filepath.Join(dir, "repo"), filepath.Join(dir, "feat"), filepath.Join(dir, "wt")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	scratchGit(t, root, "init", "-q", "-b", "main")
	write(t, root, "README.md", "# Readme\n\nStart at [A](docs/a.md).\n")
	write(t, root, "docs/a.md", "# A\n\n## Setup\n\nInstall it.\n")
	write(t, root, "docs/b.md", "# B\n\nSee [the setup](a.md#setup) and [C](c.md).\n")
	write(t, root, "docs/c.md", "# C\n\nBack to [B](b.md).\n")
	write(t, root, "docs/d.md", "# D\n\nNothing links here; see [gone](gone.md).\n")
	scratchGit(t, root, "add", "-A")
	scratchGit(t, root, "commit", "-q", "-m", "Initial")
	scratchGit(t, root, "worktree", "add", "-q", "-b", "feature", feat)
	write(t, feat, "docs/a.md", "# A\n\n## Install\n\nInstall it.\n")
	scratchGit(t, feat, "commit", "-q", "-a", "-m", "Rename the setup heading")
	scratchGit(t, root, "worktree", "add", "-q", "--detach", wt)
	write(t, wt, "docs/a.md", "# A\n\n## Setup\n\nInstall it. Also see [C](c.md).\n")
	return root, feat, wt
}

// linkStores are one environment's link resolution readers.
type linkStores struct {
	raw *recindex.LinkResolutions
	eff *recindex.EffectiveLinkResolutions
}

func linksOf(t *testing.T, e *m3env.Env) linkStores {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	raw, err := recindex.NewLinkResolutions(x.DB(), e.ID.String())
	storetest.NoErr(t, err, "NewLinkResolutions")
	return linkStores{raw: raw, eff: raw.Effective()}
}

func pages[T any](t *testing.T, list func(store.Page) ([]T, store.Cursor, error)) []T {
	t.Helper()
	var out []T
	for p := (store.Page{Limit: 7}); ; { // a small page also walks the read-through cursors
		rows, next, err := list(p)
		storetest.NoErr(t, err, "list")
		out = append(out, rows...)
		if next == "" {
			return out
		}
		p.Cursor = next
	}
}

// byContent groups resolutions by content.
func byContent(rs []store.LinkResolution) map[core.ContentOID][]store.LinkResolution {
	out := map[core.ContentOID][]store.LinkResolution{}
	for i := range rs {
		out[rs[i].Link.ContentOID] = append(out[rs[i].Link.ContentOID], rs[i])
	}
	return out
}

// derivedDump is the L1 and L2 dump of e without its link_resolutions rows, which the reuse changes by design.
func derivedDump(t *testing.T, e *m3env.Env) []string {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	d, err := recindex.NewDumper(x.DB())
	storetest.NoErr(t, err, "NewDumper")
	var b bytes.Buffer
	_, err = d.DumpDerived(t.Context(), &b, store.DumpOptions{Layers: []store.DumpLayer{store.DumpL1, store.DumpL2}})
	storetest.NoErr(t, err, "DumpDerived")
	var out []string
	for l := range strings.SplitSeq(b.String(), "\n") {
		if !strings.Contains(l, `"table":"link_resolutions"`) {
			out = append(out, l)
		}
	}
	return out
}

func blobAt(t *testing.T, e *m3env.Env, key store.SnapshotKey, path string) core.ContentOID {
	t.Helper()
	ov, err := recindex.NewOverlays(indexDB(t, e), e.ID.String())
	storetest.NoErr(t, err, "NewOverlays")
	f, err := ov.EffectiveFile(t.Context(), key, repoPath(t, path))
	storetest.NoErr(t, err, "EffectiveFile "+path)
	return f.Content
}

func indexDB(t *testing.T, e *m3env.Env) *infra.DB {
	t.Helper()
	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	return x.DB()
}

// TestOverlaysInheritWhatEqualsTheDefault is §10.2 (lead-77): an overlay that is neither the default snapshot nor
// the active worktree stores only the link resolutions that differ from the default's, every overlay stores only
// the findings of subjects whose findings differ, and what any snapshot shows (resolutions read through the
// overlay, relationships, evidence, findings) equals a run that stores every snapshot in full.
func TestOverlaysInheritWhatEqualsTheDefault(t *testing.T) {
	t.Parallel()
	root, _, wt := overlayRepo(t)
	id := m2env.NewID()
	e := m3env.Open(t, root, m3env.Options{RepoID: id})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")
	ref := m3env.Open(t, root, m3env.Options{RepoID: id})
	pipeline.StoreOverlaysInFull(ref.Pipeline)
	storetest.NoErr(t, ref.Pipeline.Cold(t.Context()), "cold reference")

	snaps, _, err := e.Index(t).Snapshots(t.Context(), store.Page{Limit: store.MaxLimit})
	storetest.NoErr(t, err, "Snapshots")
	var def store.SnapshotKey
	for i := range snaps {
		if snaps[i].Default {
			def = snaps[i].Key
		}
	}
	branch := store.SnapshotKey{Kind: store.SnapshotBranch, Name: "refs/heads/feature"}
	wtKey := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt}
	seen := map[store.SnapshotKey]bool{}
	for i := range snaps {
		seen[snaps[i].Key] = true
	}
	if !seen[branch] || !seen[wtKey] {
		t.Fatalf("snapshots %v: want the feature branch and the detached worktree", snaps)
	}

	got, want := linksOf(t, e), linksOf(t, ref)
	defRows := byContent(pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return want.raw.Resolutions(t.Context(), def, p)
	}))
	for i := range snaps {
		key := snaps[i].Key
		full := pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
			return want.raw.Resolutions(t.Context(), key, p)
		})
		t.Run(key.ViewID(), func(t *testing.T) {
			// (a) what readers see equals the full computation, listed and per content.
			eff := pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
				return got.eff.Resolutions(t.Context(), key, p)
			})
			if !reflect.DeepEqual(eff, full) {
				t.Fatalf("effective resolutions differ from the full computation:\n got %v\nwant %v", eff, full)
			}
			for oid, rs := range byContent(full) {
				one := pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
					return got.eff.ResolutionsFor(t.Context(), key, oid, p)
				})
				if !reflect.DeepEqual(one, rs) {
					t.Fatalf("ResolutionsFor %s: %v, want %v", oid, one, rs)
				}
			}
			// (b) the overlay stores rows only for what differs from the default (the default and the active
			// worktree store everything).
			stored := byContent(pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
				return got.raw.Resolutions(t.Context(), key, p)
			}))
			wantStored := byContent(full)
			if snaps[i].Base != nil && (key.Kind != store.SnapshotWorktree || key.Name != e.Root) {
				for oid, rs := range wantStored {
					if reflect.DeepEqual(rs, defRows[oid]) {
						delete(wantStored, oid)
					}
				}
			}
			if !reflect.DeepEqual(stored, wantStored) {
				t.Fatalf("stored rows for %d contents, want %d (only those that differ)", len(stored), len(wantStored))
			}
		})
	}

	t.Run("the overlays hold exactly the changed documents", func(t *testing.T) {
		rows := func(key store.SnapshotKey) []core.ContentOID {
			var out []core.ContentOID
			for oid := range byContent(pages(t, func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
				return got.raw.Resolutions(t.Context(), key, p)
			})) {
				out = append(out, oid)
			}
			slices.SortFunc(out, core.ContentOID.Compare)
			return out
		}
		// The branch's a.md has no links; b.md's #setup link breaks there. Nothing else differs.
		if r, b := rows(branch), blobAt(t, e, def, "docs/b.md"); !slices.Equal(r, []core.ContentOID{b}) {
			t.Errorf("branch stores rows for %v, want docs/b.md (%s) only", r, b)
		}
		// The worktree's a.md gains a link; b.md's #setup still resolves.
		if r, a := rows(wtKey), blobAt(t, e, wtKey, "docs/a.md"); !slices.Equal(r, []core.ContentOID{a}) {
			t.Errorf("worktree stores rows for %v, want its docs/a.md (%s) only", r, a)
		}
	})

	t.Run("overlays store fewer findings and the default the same", func(t *testing.T) {
		count := func(env *m3env.Env, overlays bool) int {
			var n int
			q := `SELECT count(*) FROM findings f JOIN snapshots s ON s.id = f.snapshot_id WHERE s.kind <> 'commit'
				AND (s.base_snapshot_id IS NOT NULL) = ?`
			storetest.NoErr(t, indexDB(t, env).Readers().QueryRowContext(t.Context(), q, overlays).Scan(&n), "count findings")
			return n
		}
		if g, w := count(e, false), count(ref, false); g != w || g == 0 {
			t.Errorf("default snapshot stores %d findings, the full reference %d", g, w)
		}
		if g, w := count(e, true), count(ref, true); g >= w {
			t.Errorf("overlays store %d findings, the full reference %d: nothing inherited", g, w)
		}
	})

	t.Run("everything derived equals the full computation", func(t *testing.T) {
		g, w := derivedDump(t, e), derivedDump(t, ref)
		if !slices.Equal(g, w) {
			gl, wl := lines(strings.Join(g, "\n")), lines(strings.Join(w, "\n"))
			var diff []string
			for l := range gl {
				if !wl[l] {
					diff = append(diff, "+ "+l)
				}
			}
			for l := range wl {
				if !gl[l] {
					diff = append(diff, "- "+l)
				}
			}
			slices.Sort(diff)
			t.Fatalf("%d differing dump lines (+ reuse only, - full only):\n%s", len(diff), strings.Join(diff[:min(len(diff), 20)], "\n"))
		}
	})
}

// TestOverlayDerivesOnlyItsDifference is fp-40b: a linked worktree that changed 3 of 500 documents starts from the
// default's derived rows and derives about 3 documents (they and their neighbours), not 500, and what it shows
// equals a derive in full.
func TestOverlayDerivesOnlyItsDifference(t *testing.T) {
	t.Parallel()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	storetest.NoErr(t, err, "EvalSymlinks")
	root, wt := filepath.Join(dir, "repo"), filepath.Join(dir, "wt")
	storetest.NoErr(t, os.MkdirAll(root, 0o750), "MkdirAll")
	scratchGit(t, root, "init", "-q", "-b", "main")
	const total = 500
	for i := range total {
		write(t, root, fmt.Sprintf("docs/n%03d.md", i), fmt.Sprintf("# Note %d\n\nSee [the next](n%03d.md).\n", i, (i+1)%total))
	}
	scratchGit(t, root, "add", "-A")
	scratchGit(t, root, "commit", "-q", "-m", "Initial")
	scratchGit(t, root, "worktree", "add", "-q", "--detach", wt)
	for _, i := range []int{10, 200, 400} {
		write(t, wt, fmt.Sprintf("docs/n%03d.md", i), fmt.Sprintf("# Note %d\n\nChanged in the worktree.\n", i))
	}
	id := m2env.NewID()
	e := m3env.Open(t, root, m3env.Options{RepoID: id})
	storetest.NoErr(t, e.Pipeline.Cold(t.Context()), "cold")

	work := e.Pipeline.DocsDerived()
	view := store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wt}.ViewID()
	if got := work[view]; got == 0 || got > 12 {
		t.Errorf("the worktree derived %d documents, want about 3 (the changed ones and their neighbours): %v", got, work)
	}
	var most int64
	for _, n := range work {
		most = max(most, n)
	}
	if most < total {
		t.Errorf("no snapshot derived all %d documents: %v", total, work)
	}

	ref := m3env.Open(t, root, m3env.Options{RepoID: id})
	pipeline.StoreOverlaysInFull(ref.Pipeline)
	storetest.NoErr(t, ref.Pipeline.Cold(t.Context()), "cold reference")
	if g, w := derivedDump(t, e), derivedDump(t, ref); !slices.Equal(g, w) {
		gl, wl := lines(strings.Join(g, "\n")), lines(strings.Join(w, "\n"))
		var diff []string
		for l := range gl {
			if !wl[l] {
				diff = append(diff, "+ "+l)
			}
		}
		for l := range wl {
			if !gl[l] {
				diff = append(diff, "- "+l)
			}
		}
		slices.Sort(diff)
		t.Fatalf("%d differing dump lines (+ incremental only, - full only):\n%s", len(diff), strings.Join(diff[:min(len(diff), 20)], "\n"))
	}
}
