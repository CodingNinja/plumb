// Package hosttest helps demo areas test against the committed world: it finds and loads fixtures-demo, builds
// hosts on the synctest bubble's clock, and runs an area's fixture export (`go test ./internal/demo/<area> -run
// TestExport -update` rewrites the files; without -update the same test fails when the committed files are
// stale). This package owns the -update flag; area tests must not define their own.
package hosttest

import (
	"bytes"
	"errors"
	"flag"
	"io/fs"
	"maps"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"testing/synctest"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/server"
)

var update = flag.Bool("update", false, "rewrite the committed demo fixtures (fixtures-demo/responses, fixtures-demo/events)")

// Dir is the fixtures-demo directory of this checkout: PLUMB_DEMO_DATA if set, else the nearest fixtures-demo
// above the working directory.
func Dir(t testing.TB) string {
	t.Helper()
	if d := os.Getenv("PLUMB_DEMO_DATA"); d != "" {
		return d
	}
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for d := wd; ; d = filepath.Dir(d) {
		if _, err := os.Stat(filepath.Join(d, "fixtures-demo", world.ManifestFile)); err == nil {
			return filepath.Join(d, "fixtures-demo")
		}
		if filepath.Dir(d) == d {
			t.Fatalf("no fixtures-demo above %s (set PLUMB_DEMO_DATA)", wd)
			return ""
		}
	}
}

var (
	loadOnce  sync.Once
	loaded    *world.World
	loadError error
)

// World loads fixtures-demo once per test binary. The world is read-only and shared.
func World(t testing.TB) *world.World {
	t.Helper()
	dir := Dir(t)
	loadOnce.Do(func() {
		root, err := os.OpenRoot(dir)
		if err != nil {
			loadError = err
			return
		}
		loaded, loadError = world.Load(root) // root stays open for World.Source
	})
	if loadError != nil {
		t.Fatalf("load %s: %v", dir, loadError)
	}
	return loaded
}

// Host builds a host on the world with the timer off unless cfg says otherwise; call it inside the synctest
// bubble so the demo clock starts at as_of on the bubble's clock.
func Host(t testing.TB, cfg *host.Config, areas ...host.Area) *host.Host {
	t.Helper()
	c := *cfg
	if c.World == nil {
		c.World = World(t)
	}
	if c.Clock == nil {
		c.Clock = clock.System{}
	}
	h, err := host.New(&c, areas...)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// Session is the base session config of a test: the local owner over the peer door, server "test".
func Session() session.Config {
	principal, account := server.LocalOwner("tester")
	return session.Config{
		Server:       gen.ServerInfo{Version: "test", Build: "test", Protocol: gen.ProtocolVersion},
		AuthKind:     gen.AuthKindPeer,
		Principal:    principal,
		Account:      account,
		Authorizer:   server.LocalAuthorizer(),
		NewSessionID: func() string { return "ses_test" },
	}
}

// Export runs spec inside a synctest bubble on fresh hosts of fresh areas (events every cfg.Events, default
// host.DefaultEventInterval) and either rewrites the area's committed files (-update) or fails naming the first
// file that differs. spec.NewHost and spec.Session are filled in when empty.
func Export(t *testing.T, spec *host.ExportSpec, config *host.Config, areas func() []host.Area) {
	t.Helper()
	cfg := *config
	if cfg.Events == 0 {
		cfg.Events = host.DefaultEventInterval
	}
	w := World(t)
	var files map[string][]byte
	synctest.Test(t, func(t *testing.T) {
		if spec.NewHost == nil {
			spec.NewHost = func() (*host.Host, error) {
				c := cfg
				c.World = w
				return host.New(&c, areas()...)
			}
		}
		if spec.Session.Authorizer == nil {
			spec.Session = Session()
		}
		var err error
		files, err = host.Export(t.Context(), spec)
		if err != nil {
			t.Fatal(err)
		}
	})
	dir := Dir(t)
	owned := []string{path.Join("responses", spec.Area), path.Join("events", spec.Area)}
	if *update {
		write(t, dir, owned, files)
		return
	}
	committed := read(t, dir, owned)
	for _, name := range slices.Sorted(maps.Keys(files)) {
		got, ok := committed[name]
		switch {
		case !ok:
			t.Fatalf("fixtures-demo/%s is missing; run go test -run %s -update", name, t.Name())
		case !bytes.Equal(got, files[name]):
			t.Fatalf("fixtures-demo/%s is stale; run go test -run %s -update", name, t.Name())
		}
	}
	for _, name := range slices.Sorted(maps.Keys(committed)) {
		if _, ok := files[name]; !ok {
			t.Fatalf("fixtures-demo/%s is no longer exported; run go test -run %s -update", name, t.Name())
		}
	}
}

// read returns every file below the owned directories (slash paths relative to dir).
func read(t *testing.T, dir string, owned []string) map[string][]byte {
	t.Helper()
	out := map[string][]byte{}
	fsys := os.DirFS(dir)
	for _, top := range owned {
		err := fs.WalkDir(fsys, top, func(p string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return err
			}
			data, err := fs.ReadFile(fsys, p)
			out[p] = data
			return err
		})
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			t.Fatal(err)
		}
	}
	return out
}

// write replaces the owned directories with files.
func write(t *testing.T, dir string, owned []string, files map[string][]byte) {
	t.Helper()
	for _, top := range owned {
		//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
		if err := os.RemoveAll(filepath.Join(dir, filepath.FromSlash(top))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(files)) {
		p := filepath.Join(dir, filepath.FromSlash(name))
		//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
		if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
			t.Fatal(err)
		}
		//plumblint:ignore repowrite the exporter rewrites the committed demo fixtures in the source tree, never a user repository
		if err := os.WriteFile(p, files[name], 0o600); err != nil {
			t.Fatal(err)
		}
	}
}
