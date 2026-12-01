package history

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"plumb.app/backend/internal/core/agentkind"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/attribution"
)

const (
	oidA  = "1111111111111111111111111111111111111111"
	oidB  = "2222222222222222222222222222222222222222"
	tree  = "3333333333333333333333333333333333333333"
	blob1 = "4444444444444444444444444444444444444444"
	blob2 = "5555555555555555555555555555555555555555"
	zero  = "0000000000000000000000000000000000000000"
)

func header(oid, parents, subject, body string) []string {
	return []string{"\x01" + oid, parents, tree, "An Author", "a@example.com", "1700000000", "1700000100", subject, body, ""}
}

func feed(t *testing.T, records []string) ([]Entry, error) {
	t.Helper()
	var p logParser
	var out []Entry
	for _, r := range records {
		e, err := p.push([]byte(r))
		if err != nil {
			return out, err
		}
		if e != nil {
			out = append(out, *e)
		}
	}
	last, err := p.finish()
	if last != nil {
		out = append(out, *last)
	}
	return out, err
}

func TestParserHandlesEmptyBodiesRenamesAndNumstat(t *testing.T) {
	var recs []string
	recs = append(recs, header(oidA, oidB, "rename it", "")...)
	recs = append(recs,
		"\n:100644 100644 "+blob1+" "+blob2+" R068", "old name.md", "new\nname.md",
		":000000 100644 "+zero+" "+blob2+" A", "added\ttab.md",
		"3\t1\t", "old name.md", "new\nname.md",
		"-\t-\tadded\ttab.md")
	recs = append(recs, header(oidB, "", "root", "")...) // merge-less, empty, no diff at all
	got, err := feed(t, recs)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("want 2 commits, got %d", len(got))
	}
	first := got[0]
	if first.Commit.Body != "" || first.Commit.Trailers != nil || first.Commit.AgentKind != "" || first.Commit.AgentRule != "" {
		t.Errorf("empty body commit: %+v", first.Commit)
	}
	if len(first.Files) != 2 {
		t.Fatalf("files: %+v", first.Files)
	}
	r := first.Files[0]
	if r.Status != repo.Renamed || r.OldPath.String() != "old name.md" || r.Path.String() != "new\nname.md" ||
		r.LinesAdded == nil || *r.LinesAdded != 3 || *r.LinesDeleted != 1 || r.Blob.IsZero() || r.OldBlob.IsZero() {
		t.Errorf("rename: %+v", r)
	}
	a := first.Files[1]
	if a.Status != repo.Added || a.Path.String() != "added\ttab.md" || !a.OldBlob.IsZero() || a.LinesAdded != nil || a.LinesDeleted != nil {
		t.Errorf("binary add: %+v", a)
	}
	if len(got[1].Files) != 0 || len(got[1].Commit.Parents) != 0 || got[1].Commit.AuthoredAt.Unix() != 1700000000 {
		t.Errorf("second: %+v", got[1])
	}
}

func TestParserAwkwardBytes(t *testing.T) {
	body := "line one\x01 with a control byte\n\nnot a trailer \xff\xfe\n"
	recs := header(oidA, "", "subject \xc3\x28 broken", body)
	got, err := feed(t, recs)
	if err != nil {
		t.Fatal(err)
	}
	c := got[0].Commit
	if !strings.Contains(c.Subject, "�") || !strings.Contains(c.Body, "�") || strings.HasSuffix(c.Body, "\n") {
		t.Errorf("subject %q body %q", c.Subject, c.Body)
	}
}

func TestParserMalformed(t *testing.T) {
	cases := map[string][]string{
		"no header":     {"junk"},
		"cut header":    header(oidA, "", "s", "")[:5],
		"bad separator": {"\x01" + oidA, "", tree, "a", "e", "1", "2", "s", "b", "notempty"},
		"bad time":      {"\x01" + oidA, "", tree, "a", "e", "x", "2", "s", "b", ""},
		"bad meta":      append(header(oidA, "", "s", ""), ":100644 100644 nonsense"),
		"cut entry":     append(header(oidA, "", "s", ""), ":000000 100644 "+zero+" "+blob2+" A"),
		"bad numstat":   append(header(oidA, "", "s", ""), "x\ty\tz"),
		"bad oid":       {"\x01nothex", "", tree, "a", "e", "1", "2", "s", "b", "", ""},
	}
	for name, recs := range cases {
		if _, err := feed(t, recs); !errors.Is(err, ErrMalformedRecord) {
			t.Errorf("%s: err %v", name, err)
		}
	}
}

func TestTrailersAndAttribution(t *testing.T) {
	tests := []struct {
		name, body, kind string
		want             map[string][]string
	}{
		{
			"claude name", "Did a thing.\n\nCo-Authored-By: Claude Opus <noreply@anthropic.com>\nDecision: d1 keep\n  continued\nOther: x",
			string(agentkind.ClaudeCode),
			map[string][]string{"Co-Authored-By": {"Claude Opus <noreply@anthropic.com>"}, "Decision": {"d1 keep continued"}},
		},
		{"noreply only", "x\n\nco-authored-by: Bot <noreply@anthropic.com>", string(agentkind.ClaudeCode), map[string][]string{"Co-Authored-By": {"Bot <noreply@anthropic.com>"}}},
		{"human", "x\n\nCo-Authored-By: Jane <jane@example.com>\nDocs-Not-Needed: yes", "", map[string][]string{"Co-Authored-By": {"Jane <jane@example.com>"}, "Docs-Not-Needed": {"yes"}}},
		{"claudette is not claude", "x\n\nCo-Authored-By: Claudette <c@example.com>", "", map[string][]string{"Co-Authored-By": {"Claudette <c@example.com>"}}},
		{"marker", "Made it\n\nGenerated with [Claude Code]", string(agentkind.ClaudeCode), nil},
		{"prose paragraph", "x\n\nDecision made here, then Co-Authored-By: later", "", nil},
		{"leading continuation", "x\n\n  indented first", "", nil},
		{"empty", "", "", nil},
	}
	for _, tc := range tests {
		got := parseTrailers(tc.body)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s: trailers %v want %v", tc.name, got, tc.want)
		}
		kind, rule := attribution.Attribute(&attribution.Meta{Trailers: got, Body: "subject\n\n" + tc.body})
		if string(kind) != tc.kind || (kind != "" && rule != attribution.RuleTrailers) || (kind == "" && rule != "") {
			t.Errorf("%s: kind %q rule %q want %q", tc.name, kind, rule, tc.kind)
		}
	}
	if j := TrailersJSON(map[string][]string{"Decision": {"a/b <c>"}, "Co-Authored-By": {"x"}}); j != `{"Co-Authored-By":["x"],"Decision":["a/b <c>"]}` {
		t.Errorf("json %s", j)
	}
	if TrailersJSON(nil) != "" {
		t.Error("nil trailers must give an empty string")
	}
}

func TestParserAppliesSignatureRule(t *testing.T) {
	cases := []struct {
		name, authorName, authorEmail, body string
		kind                                agentkind.Kind
		rule                                string
	}{
		{"copilot author", "copilot-swe-agent[bot]", "198982749+Copilot@users.noreply.github.com", "", agentkind.Copilot, attribution.RuleSignatures},
		{"codex trailer", "An Author", "a@example.com", "x\n\nCo-Authored-By: Codex <noreply@openai.com>", agentkind.Codex, attribution.RuleSignatures},
		{"claude beats codex", "An Author", "a@example.com", "x\n\nCo-Authored-By: Claude <noreply@anthropic.com>\nCo-Authored-By: Codex <noreply@openai.com>", agentkind.ClaudeCode, attribution.RuleTrailers},
		{"human", "An Author", "a@example.com", "x", "", ""},
	}
	for _, tc := range cases {
		rec := header(oidA, "", "subject", tc.body)
		rec[3], rec[4] = tc.authorName, tc.authorEmail
		got, err := feed(t, rec)
		if err != nil || len(got) != 1 {
			t.Fatalf("%s: %v %d", tc.name, err, len(got))
		}
		if c := got[0].Commit; c.AgentKind != tc.kind.String() || c.AgentRule != tc.rule {
			t.Errorf("%s: got %q %q want %q %q", tc.name, c.AgentKind, c.AgentRule, tc.kind, tc.rule)
		}
	}
}
