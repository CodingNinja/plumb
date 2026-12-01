package frontmatter

import (
	"testing"

	"encoding/json/v2"

	"plumb.app/backend/internal/markdown/doc"
)

func storedJSON(t *testing.T, fm *doc.Frontmatter) string {
	t.Helper()
	b, err := json.Marshal(fm, json.Deterministic(true))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func TestFrontmatterMapReadsStoredForm(t *testing.T) {
	raw := storedJSON(t, &doc.Frontmatter{Format: doc.FrontmatterYAML, Fields: []doc.Field{
		{Key: "type", Value: doc.Value{Kind: doc.ValueString, Text: "adr"}},
		{Key: "Status", Value: doc.Value{Kind: doc.ValueString, Text: "Accepted"}},
		{Key: "supersedes", Value: doc.Value{Kind: doc.ValueList, Items: []doc.Value{{Kind: doc.ValueString, Text: "adr-1.md"}}}},
		{Key: "date", Value: doc.Value{Kind: doc.ValueDateTime, Text: "2026-03-04"}},
		{Key: "type", Value: doc.Value{Kind: doc.ValueString, Text: "second"}},
		{Key: "meta", Value: doc.Value{Kind: doc.ValueMap, Fields: []doc.Field{{Key: "a", Value: doc.Value{Kind: doc.ValueInt, Text: "1"}}}}},
	}})
	m := Map(raw)
	if m["type"] != "adr" || m["Status"] != "Accepted" || m["date"] != "2026-03-04" {
		t.Fatalf("scalars: %v", m)
	}
	if l, ok := m["supersedes"].([]any); !ok || len(l) != 1 || l[0] != "adr-1.md" {
		t.Fatalf("list: %#v", m["supersedes"])
	}
	if mm, ok := m["meta"].(map[string]any); !ok || mm["a"] != "1" {
		t.Fatalf("map: %#v", m["meta"])
	}
	sc := Scalars(raw)
	if sc["status"] != "Accepted" || sc["type"] != "adr" || sc["date"] != "2026-03-04" {
		t.Fatalf("Scalars: %v", sc)
	}
	if _, ok := sc["supersedes"]; ok {
		t.Fatal("Scalars kept a list")
	}
	if String(raw, "STATUS") != "Accepted" {
		t.Fatal("String")
	}
}

func TestFrontmatterMapEdgeCases(t *testing.T) {
	if Map("") != nil || Map("not json") != nil || Map(`[1]`) != nil {
		t.Fatal("bad input should be nil")
	}
	if m := Map(`{"status":"draft"}`); m["status"] != "draft" {
		t.Fatalf("flat: %v", m)
	}
	if Scalars(`{"Status":"draft"}`)["status"] != "draft" {
		t.Fatal("flat scalars")
	}
}
