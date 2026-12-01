package integration

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m4env"
)

// TestGreenfieldSystems asserts row 11 of the WP0 table (report WP8): on the working copy the folders the layout
// block in docs/architecture.md names are systems, planned while they have no files (core, ingest, api, web);
// tools, the one folder with code, is implemented; data and tests are never systems. Each planned system says why
// it is one with its layout line.
func TestGreenfieldSystems(t *testing.T) {
	env := greenfield(t, m4env.Options{})
	x, err := env.Files.Index(t.Context(), env.ID)
	storetest.NoErr(t, err, "Files.Index")
	subs, err := recindex.NewSubsystems(x.DB(), env.ID.String())
	storetest.NoErr(t, err, "NewSubsystems")
	var rows []store.SubsystemRecord
	for p := (store.Page{Limit: store.MaxLimit}); ; {
		page, next, err := subs.Subsystems(t.Context(), env.Key(t), p)
		storetest.NoErr(t, err, "Subsystems")
		rows = append(rows, page...)
		if next == "" {
			break
		}
		p.Cursor = next
	}
	status := map[string]string{}
	byRoot := map[string]store.SubsystemRecord{}
	for _, r := range rows {
		for _, root := range r.RootPaths {
			status[root] = r.Status
			byRoot[root] = r
		}
	}
	for _, root := range []string{"core", "ingest", "api", "web"} {
		r, ok := byRoot[root]
		if !ok {
			t.Errorf("no system for %s/; systems: %v", root, status)
			continue
		}
		if r.Status != store.SubsystemPlanned || r.SourceFiles != 0 {
			t.Errorf("%s: status %q, %d files; want planned with none", root, r.Status, r.SourceFiles)
		}
		if len(r.Derivation.Reasons) == 0 || !strings.HasPrefix(r.Derivation.Reasons[0], "Listed in the layout in docs/architecture.md: ") ||
			r.Derivation.Reasons[len(r.Derivation.Reasons)-1] != "No files yet" {
			t.Errorf("%s: reasons %q", root, r.Derivation.Reasons)
		}
	}
	if r, ok := byRoot["tools"]; !ok || r.Status != store.SubsystemImplemented || r.SourceFiles != 1 {
		t.Errorf("tools = %+v (ok %v), want implemented with its one file", r, ok)
	}
	for _, root := range []string{"data", "tests"} {
		if _, ok := byRoot[root]; ok {
			t.Errorf("%s/ is a system: %v", root, status)
		}
	}
	if len(rows) != 5 {
		var keys []string
		for _, r := range rows {
			keys = append(keys, r.Key+"="+r.Status)
		}
		slices.Sort(keys)
		t.Errorf("systems = %v, want exactly api, core, ingest, tools, web", keys)
	}
}
