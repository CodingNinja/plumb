package engine

import (
	"errors"
	"maps"
	"testing"
)

// missingReference is §10.12's fix prompt for integrity.missing_reference.
const missingReference = "In {doc_path}:{line}, the document references `{target}`, which was deleted in {commit} " +
	"({date}). {renamed_to? \"It now lives at `{renamed_to}`.\" : \"Its replacement appears to be `{candidate}` " +
	"(evidence: {evidence}).\"} Update the reference and any text that describes it. Don't create a new document. " +
	"When done, the finding will close automatically."

func TestRenderTemplate(t *testing.T) {
	base := map[string]string{
		"doc_path": "docs/setup.md", "line": "12", "target": "scripts/install.sh", "commit": "9f2b1d4",
		"date": "2026-10-03",
	}
	with := func(extra map[string]string) map[string]string {
		m := maps.Clone(base)
		maps.Copy(m, extra)
		return m
	}
	cases := []struct {
		name, tpl string
		values    map[string]string
		want      string
	}{
		{"plain", "no placeholders", nil, "no placeholders"},
		{"empty value", "[{a}]", map[string]string{"a": ""}, "[]"},
		{"braces", "{{x}} {a}}}", map[string]string{"a": "1"}, "{x} 1}"},
		{
			"renamed", missingReference, with(map[string]string{"renamed_to": "tools/install.sh"}),
			"In docs/setup.md:12, the document references `scripts/install.sh`, which was deleted in 9f2b1d4 " +
				"(2026-10-03). It now lives at `tools/install.sh`. Update the reference and any text that describes " +
				"it. Don't create a new document. When done, the finding will close automatically.",
		},
		{
			"not renamed", missingReference,
			with(map[string]string{"renamed_to": "", "candidate": "tools/setup.sh", "evidence": "same name"}),
			"In docs/setup.md:12, the document references `scripts/install.sh`, which was deleted in 9f2b1d4 " +
				"(2026-10-03). Its replacement appears to be `tools/setup.sh` (evidence: same name). Update the " +
				"reference and any text that describes it. Don't create a new document. When done, the finding " +
				"will close automatically.",
		},
		{"absent condition", `{x? "yes" : "no"}`, nil, "no"},
		{"escapes", `{x?"say \"hi\" \\":""}`, map[string]string{"x": "1"}, `say "hi" \`},
	}
	for _, c := range cases {
		got, err := RenderTemplate(c.tpl, c.values)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
		if err := CheckTemplate(c.tpl); err != nil {
			t.Errorf("%s: CheckTemplate: %v", c.name, err)
		}
	}
}

func TestRenderTemplateErrors(t *testing.T) {
	cases := []struct {
		name, tpl string
		values    map[string]string
		syntax    bool // CheckTemplate fails too
	}{
		{"missing value", "{a} and {b}", map[string]string{"a": "1"}, false},
		{"missing in taken branch", `{x? "{y}" : "none"}`, map[string]string{"x": "1"}, false},
		{"unclosed", "{a", nil, true},
		{"lone close", "a}", nil, true},
		{"upper case name", "{Name}", nil, true},
		{"empty name", "{}", nil, true},
		{"space in name", "{a b}", nil, true},
		{"no else", `{x? "a"}`, nil, true},
		{"unquoted branch", `{x? a : "b"}`, nil, true},
		{"unterminated branch", `{x? "a : "b}`, nil, true},
		{"bad escape", `{x? "\n" : ""}`, nil, true},
		{"nested conditional", `{x? "{y? \"a\" : \"b\"}" : ""}`, nil, true},
		{"bad placeholder in untaken branch", `{x? "ok" : "{Bad}"}`, map[string]string{"x": "1"}, true},
		{"conditional not closed", `{x? "a" : "b"`, nil, true},
	}
	for _, c := range cases {
		if _, err := RenderTemplate(c.tpl, c.values); !errors.Is(err, ErrTemplate) {
			t.Errorf("%s: RenderTemplate(%q) error = %v, want ErrTemplate", c.name, c.tpl, err)
		}
		if err := CheckTemplate(c.tpl); (err != nil) != c.syntax {
			t.Errorf("%s: CheckTemplate(%q) = %v, want error %v", c.name, c.tpl, err, c.syntax)
		}
	}
}
