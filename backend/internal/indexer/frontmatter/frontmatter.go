// Package frontmatter reads the front matter the indexer stores on a content row.
//
// The index stores a document's front matter as the JSON of markdown/doc.Frontmatter: {format, range, fields: [{key,
// value: {kind, text, items, fields}, line}]} (indexer/content/map.go). Engines and services want plain values
// ("status" -> "accepted"), so this package is the one place that turns the stored form into them. Every reader of
// content_records.frontmatter goes through it: reading the stored JSON as a flat object finds nothing, which is how
// type/status/supersedes/date were dead end to end before m89-09.
package frontmatter

import (
	"encoding/json/v2"
	"strings"
)

type value struct {
	Kind   string  `json:"kind"`
	Text   string  `json:"text"`
	Items  []value `json:"items"`
	Fields []field `json:"fields"`
}

type field struct {
	Key   string `json:"key"`
	Value value  `json:"value"`
}

type stored struct {
	Format *string `json:"format"`
	Fields []field `json:"fields"`
}

// Map returns the top-level fields of a stored front matter as plain values, keyed as written: a scalar is its
// canonical text (string; a bool, number or date as written), a list is []any, a map is map[string]any, null is
// nil. The first of a repeated key wins. A legacy flat JSON object is returned as is. "" or JSON that is neither
// gives nil (the parse error is the adapter's to report).
func Map(raw string) map[string]any {
	if raw == "" {
		return nil
	}
	var s stored
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		return nil
	}
	if s.Format == nil && s.Fields == nil {
		var flat map[string]any
		if json.Unmarshal([]byte(raw), &flat) != nil {
			return nil
		}
		return flat
	}
	out := make(map[string]any, len(s.Fields))
	for i := range s.Fields {
		f := &s.Fields[i]
		if _, dup := out[f.Key]; !dup {
			out[f.Key] = plain(&f.Value)
		}
	}
	return out
}

func plain(v *value) any {
	switch v.Kind {
	case "null":
		return nil
	case "list":
		out := make([]any, 0, len(v.Items))
		for i := range v.Items {
			out = append(out, plain(&v.Items[i]))
		}
		return out
	case "map":
		out := make(map[string]any, len(v.Fields))
		for i := range v.Fields {
			if _, dup := out[v.Fields[i].Key]; !dup {
				out[v.Fields[i].Key] = plain(&v.Fields[i].Value)
			}
		}
		return out
	}
	return v.Text
}

// Scalars returns the top-level scalar fields (not lists, maps or null) as text, keyed by lower-cased name; the
// first of a repeated key (in any case) wins. Never nil.
func Scalars(raw string) map[string]string {
	out := map[string]string{}
	if raw == "" {
		return out
	}
	var s stored
	if json.Unmarshal([]byte(raw), &s) != nil {
		return out
	}
	if s.Format == nil && s.Fields == nil {
		for k, v := range Map(raw) {
			if str, ok := v.(string); ok {
				if lk := strings.ToLower(k); out[lk] == "" {
					out[lk] = str
				}
			}
		}
		return out
	}
	for i := range s.Fields {
		f := &s.Fields[i]
		if f.Value.Kind == "list" || f.Value.Kind == "map" || f.Value.Kind == "null" {
			continue
		}
		if k := strings.ToLower(f.Key); out[k] == "" {
			out[k] = f.Value.Text
		}
	}
	return out
}

// String returns the trimmed text of the top-level scalar field key (case-insensitive), "" for none.
func String(raw, key string) string {
	return strings.TrimSpace(Scalars(raw)[strings.ToLower(key)])
}
