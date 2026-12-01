package classify

import (
	"errors"
	"path/filepath"
	"slices"
	"testing"
	"testing/fstest"

	"plumb.app/backend/internal/store/infra"
)

const schema = `
CREATE TABLE notes (id INTEGER PRIMARY KEY AUTOINCREMENT, body TEXT NOT NULL, created_at INTEGER NOT NULL) STRICT;
CREATE TABLE settings (key TEXT PRIMARY KEY, value TEXT) STRICT;
CREATE VIRTUAL TABLE fts_notes USING fts5(body, tokenize='trigram');
INSERT INTO notes (body, created_at) VALUES ('x', 0);
`

func TestParse(t *testing.T) {
	fsys := fstest.MapFS{"t.classes": {Data: []byte(`# a comment

notes.id derived
notes.body   doc   # trailing comment
	settings.value secret_prone
`)}}
	tags, err := Parse(fsys, "t.classes")
	if err != nil {
		t.Fatal(err)
	}
	want := Tags{{"notes", "id"}: Derived, {"notes", "body"}: Doc, {"settings", "value"}: SecretProne}
	if len(tags) != len(want) {
		t.Fatalf("Parse = %v, want %v", tags, want)
	}
	for c, cl := range want {
		if tags[c] != cl {
			t.Errorf("tags[%s] = %q, want %q", c, tags[c], cl)
		}
	}
}

func TestParseRejects(t *testing.T) {
	bad := map[string]string{
		"no class":      "notes.id\n",
		"extra field":   "notes.id derived doc\n",
		"no dot":        "notes derived\n",
		"empty table":   ".id derived\n",
		"two dots":      "main.notes.id derived\n",
		"unknown class": "notes.id secret\n",
		"duplicate":     "notes.id derived\nnotes.id doc\n",
	}
	for name, text := range bad {
		_, err := Parse(fstest.MapFS{"t.classes": {Data: []byte(text)}}, "t.classes")
		if !errors.Is(err, ErrSyntax) {
			t.Errorf("%s: err = %v, want ErrSyntax", name, err)
		}
	}
	if _, err := Parse(fstest.MapFS{}, "missing.classes"); err == nil || errors.Is(err, ErrSyntax) {
		t.Errorf("missing file: err = %v, want a read error", err)
	}
}

func TestClassValid(t *testing.T) {
	for _, c := range []Class{"code", "doc", "user", "telemetry", "secret_prone", "derived"} {
		if !c.Valid() {
			t.Errorf("%q.Valid() = false", c)
		}
	}
	if Class("").Valid() || Class("secret").Valid() {
		t.Error("unknown class reported valid")
	}
}

func TestCheck(t *testing.T) {
	ctx := t.Context()
	db, err := infra.Open(ctx, filepath.Join(t.TempDir(), "t.sqlite"), infra.KindCache)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if _, err := db.ExecContext(ctx, schema); err != nil {
		t.Fatal(err)
	}
	complete := Tags{
		{"notes", "id"}: Derived, {"notes", "body"}: Doc, {"notes", "created_at"}: Telemetry,
		{"settings", "key"}: User, {"settings", "value"}: SecretProne,
		{"fts_notes", "body"}: Doc,
	}
	// sqlite_sequence (from AUTOINCREMENT) and fts_notes_data, _idx, _content, _docsize and _config are skipped.
	if err := Check(ctx, db, complete); err != nil {
		t.Fatalf("Check with every column tagged: %v", err)
	}

	partial := Tags{}
	for c, cl := range complete {
		if c != (Column{"settings", "value"}) && c != (Column{"fts_notes", "body"}) {
			partial[c] = cl
		}
	}
	partial[Column{"notes", "deleted_at"}] = Telemetry
	partial[Column{"gone", "x"}] = Derived
	err = Check(ctx, db, partial)
	var m *Mismatch
	if !errors.As(err, &m) {
		t.Fatalf("Check = %v, want a *Mismatch", err)
	}
	wantUntagged := []Column{{"fts_notes", "body"}, {"settings", "value"}}
	wantStale := []Column{{"gone", "x"}, {"notes", "deleted_at"}}
	if !slices.Equal(m.Untagged, wantUntagged) || !slices.Equal(m.Stale, wantStale) {
		t.Errorf("Mismatch = %+v, want untagged %v and stale %v", m, wantUntagged, wantStale)
	}
	const wantMsg = "classify: schema and classes disagree; untagged column fts_notes.body; untagged column settings.value; stale tag gone.x; stale tag notes.deleted_at"
	if err.Error() != wantMsg {
		t.Errorf("Error() = %q, want %q", err.Error(), wantMsg)
	}
}
