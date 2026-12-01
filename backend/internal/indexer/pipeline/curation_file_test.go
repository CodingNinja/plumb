package pipeline_test

import (
	"database/sql"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/store/storetest"
	"plumb.app/backend/internal/testsupport/m3env"
)

// ac-06 end to end through the indexer: a correction in .plumb/curation.json moves a document into a system and
// makes it the system's source of truth on the next run; deleting the entry brings Plumb's own guess back.
func TestCurationFileOverridesTheGuessAndRemovingItRestoresIt(t *testing.T) {
	t.Parallel()
	clk := clock.Fixed(storetest.Epoch)
	root := tinyRepo(t)
	e := m3env.Open(t, root, m3env.Options{Clock: clk, WithLedger: true})
	p, err := pipeline.New(pipeline.Deps{
		RepoID: e.ID, Source: e.Source, Files: e.Files, Clock: clk, FailFast: true,
		AsOf: func() int64 { return storetest.Epoch.Add(24 * time.Hour).UnixMilli() },
	})
	storetest.NoErr(t, err, "pipeline.New")
	storetest.NoErr(t, p.Cold(t.Context()), "Cold")

	x, err := e.Files.Index(t.Context(), e.ID)
	storetest.NoErr(t, err, "Files.Index")
	db := x.DB().Readers()
	var design string
	storetest.NoErr(t, db.QueryRowContext(t.Context(),
		`SELECT doc_id FROM snapshot_documents WHERE path = 'docs/design.md' LIMIT 1`).Scan(&design), "doc id of docs/design.md")
	// systemsOf is the default snapshot's systems the document is a member of; canonical a system's chosen document.
	systemsOf := func(doc string) []string {
		t.Helper()
		rows, err := db.QueryContext(t.Context(), `SELECT s.key FROM entity_members m JOIN subsystems s ON s.id = m.owner_id
			JOIN snapshots n ON n.id = m.snapshot_id WHERE n.is_default = 1 AND m.owner_kind = 'subsystem' AND m.member_id = ? ORDER BY s.key`, doc)
		storetest.NoErr(t, err, "members")
		defer func() { _ = rows.Close() }()
		var out []string
		for rows.Next() {
			var k string
			storetest.NoErr(t, rows.Scan(&k), "scan")
			out = append(out, k)
		}
		return out
	}
	canonical := func(key string) string {
		t.Helper()
		var c sql.NullString
		err := db.QueryRowContext(t.Context(), `SELECT s.canonical_doc_id FROM subsystems s JOIN snapshots n ON n.id = s.snapshot_id
			WHERE n.is_default = 1 AND s.key = ?`, key).Scan(&c)
		if errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("no system %q", key)
		}
		storetest.NoErr(t, err, "canonical")
		return c.String
	}
	var system string
	storetest.NoErr(t, db.QueryRowContext(t.Context(), `SELECT s.key FROM subsystems s JOIN snapshots n ON n.id = s.snapshot_id
		WHERE n.is_default = 1 ORDER BY s.key = 'other', s.key LIMIT 1`).Scan(&system), "a system")
	guess := systemsOf(design)
	if slices.Equal(guess, []string{system}) || canonical(system) == design {
		t.Fatalf("the test needs a guess to correct: docs/design.md is in %v, %s's source of truth %q", guess, system, canonical(system))
	}

	// A person says docs/design.md belongs to the system and is its source of truth.
	f := &curation.File{Version: curation.Version}
	at := curation.Now(storetest.Epoch)
	storetest.NoErr(t, f.Set(curation.Entry{Kind: curation.KindMembership, Subject: "docs/design.md", Answer: system, Who: "person", When: at}), "Set membership")
	storetest.NoErr(t, f.Set(curation.Entry{Kind: curation.KindSourceOfTruth, Subject: system, Answer: "docs/design.md", Who: "person", When: at}), "Set source")
	storetest.NoErr(t, curation.Save(root, f), "Save")
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 with the corrections")
	if got := systemsOf(design); !slices.Equal(got, []string{system}) {
		t.Errorf("with the correction docs/design.md is in %v, want only %s", got, system)
	}
	if got := canonical(system); got != design {
		t.Errorf("with the correction %s's source of truth = %q, want docs/design.md (%s)", system, got, design)
	}

	// Deleting the file returns to Plumb's guess.
	storetest.NoErr(t, os.Remove(filepath.Join(root, curation.Path)), "remove the file")
	storetest.NoErr(t, p.DeriveL2(t.Context()), "DeriveL2 without the corrections")
	if got := systemsOf(design); !slices.Equal(got, guess) {
		t.Errorf("without the correction docs/design.md is in %v, want the guess %v", got, guess)
	}
	if got := canonical(system); got != "" {
		t.Errorf("without the correction %s's source of truth = %q, want none chosen", system, got)
	}
}
