package cli

import (
	"strings"
	"testing"
)

// wrap adds the index and freshness fields every knowledge result carries.
func wrap(j string) string {
	return strings.TrimSuffix(j, "}") + `,"index":{"repo":"r1"},"trust":"untrusted-repo-content","_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}}`
}

func TestReadCommandsPrintPlainText(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{
		"knowledge.getAuthoritative":     wrap(`{"contested":false,"candidates":[],"superseded":[],"avoid":[],"message":"Trust this one."}`),
		"knowledge.getContext":           wrap(`{"capsule_id":"c","capsule_hash":"h","subsystem":"s","as_of":"2026-01-01T00:00:00Z","token_estimate":12,"format":"markdown","content":"# Briefing","omitted":[]}`),
		"knowledge.checkFreshness":       wrap(`{"items":[],"unknown":["nope.md"],"not_scored":true}`),
		"knowledge.impactOfChanges":      wrap(`{"changed":{"source":["a.go"],"docs":[]},"impacted":[]}`),
		"knowledge.docsForPaths":         wrap(`{"items":[],"undocumented":["Foo"]}`),
		"knowledge.getHistory":           wrap(`{"doc":{"doc_id":"d","path":"docs/a.md","title":"A"},"events":[],"more":false}`),
		"knowledge.getAgentInstructions": wrap(`{"path":"src","stacks":[],"directives":[],"conflicts":[],"stale_refs":[],"truncated":false}`),
	})
	cases := [][]string{
		{"authoritative", "release"}, {"context", "billing"}, {"freshness"}, {"impact", "a.go"},
		{"docs-for", "a.go", "pkg.Foo"}, {"history", "docs/a.md"}, {"instructions", "src"},
	}
	want := []string{"Trust this one.", "# Briefing", "hasn't judged", "No documents are affected", "No documentation found for: Foo", "No changes found", "No agent instruction files"}
	for i, c := range cases {
		out, err := r.run(c...)
		if err != nil || !strings.Contains(out, want[i]) {
			t.Errorf("%v: %q %v", c, out, err)
		}
	}
	out, _ := r.run("--json", "freshness")
	if !strings.Contains(out, `"not_scored"`) {
		t.Errorf("json: %q", out)
	}
}

func TestReadCommandOnOldPlumbSaysWhatToDo(t *testing.T) {
	r := newRig(t)
	r.daemon(nil)
	_, err := r.run("freshness")
	if exitCode(err) != ExitUnavailable || !strings.Contains(err.Error(), "Update the Plumb app") {
		t.Errorf("err = %v", err)
	}
}

func TestLooksLikePath(t *testing.T) {
	for x, want := range map[string]bool{"a/b.go": true, "main.go": true, "pkg.Func": false, "release": false} {
		if looksLikePath(x) != want {
			t.Errorf("%s", x)
		}
	}
}

// TestReadCommandsPrintPopulatedResults covers the text a person reads when the answer has content
// (m89-13 "Not done": the fixtures above use empty lists).
func TestReadCommandsPrintPopulatedResults(t *testing.T) {
	r := newRig(t)
	doc := func(p, title string) string {
		return `{"doc_id":"d-` + p + `","path":"` + p + `","title":"` + title + `"}`
	}
	r.daemon(map[string]string{
		"knowledge.getAuthoritative": wrap(`{"contested":true,"candidates":[{"doc":` + doc("docs/release.md", "Release") + `,"score":90,"label":"canonical","freshness":"fresh","why":"Newest and linked from the README."}],"superseded":[],"avoid":[{"doc":` + doc("docs/old.md", "Old") + `,"reason":"Replaced by docs/release.md."}],"message":"Two documents claim this."}`),
		"knowledge.checkFreshness": wrap(`{"items":[{"doc":` + doc("docs/a.md", "A") + `,"band":"stale","age_days":400,"validity":"valid","reason":"Code it describes changed since.","signals":[]}],"unknown":["x.md"],"not_scored":false}`),
		"knowledge.impactOfChanges": wrap(`{"changed":{"source":["a.go"],"docs":[]},"impacted":[{"doc":` + doc("docs/a.md", "A") + `,"tier":"direct","confidence":0.9,"via":"mentions a.go","updated_in_change":true},{"doc":` + doc("docs/b.md", "B") + `,"tier":"direct","confidence":0.8,"via":"mentions Foo","updated_in_change":false}]}`),
		"knowledge.docsForPaths": wrap(`{"items":[{"target":"a.go","docs":[{"doc":` + doc("docs/a.md", "Guide") + `,"tier":"direct","confidence":1,"mentions":[{"line":12}]}]},{"target":"b.go","docs":[]}],"undocumented":[]}`),
		"knowledge.getHistory": wrap(`{"doc":` + doc("docs/a.md", "A") + `,"events":[{"commit":"abc1234567","short":"abc1234","actor":{"kind":"human","name":"Dana"},"summary":"Reword intro","change":"modified","lines_added":3,"lines_removed":1,"at":"2026-02-03T10:00:00Z"},{"commit":"def","short":"def5678","actor":{"kind":"agent","name":"x"},"agent":"claude","summary":"Add section","change":"added","lines_added":9,"lines_removed":0,"at":"2026-01-02T10:00:00Z"}],"more":true}`),
		"knowledge.getAgentInstructions": wrap(`{"path":"src","stacks":[{"agent":"claude","directory":"src","tokens_est":10,"files":[{"doc":` + doc("CLAUDE.md", "Claude") + `,"tokens_est":5,"broken_imports":[]}]}],"directives":[{"text":"Always run tests.","modality":"must","agents":["claude"],"source":{"path":"CLAUDE.md","line":4}}],"conflicts":[{"subject":"tests","a":{"text":"x","modality":"must","agents":[],"source":{}},"b":{"text":"y","modality":"never","agents":[],"source":{}},"why":"one says always, one says never"}],"stale_refs":["gone.md"],"truncated":false}`),
	})
	cases := []struct {
		args []string
		want []string
	}{
		{[]string{"authoritative", "release"}, []string{"Two documents claim this.", "trust: docs/release.md", "Newest and linked", "don't rely on: docs/old.md", "Replaced by"}},
		{[]string{"freshness"}, []string{"docs/a.md: stale. Code it describes changed since.", "doesn't know these as documents: x.md"}},
		{[]string{"impact", "a.go"}, []string{"2 document(s) may need a look:", "docs/a.md  (already updated in this change)", "mentions a.go", "docs/b.md", "mentions Foo"}},
		{[]string{"docs-for", "a.go", "b.go"}, []string{"a.go", "docs/a.md  (Guide) line 12", "no document mentions this"}},
		{[]string{"history", "docs/a.md"}, []string{"abc1234  2026-02-03  modified by Dana  +3 -1  Reword intro", "claude (an AI agent)", "Older changes exist"}},
		{[]string{"instructions", "src"}, []string{"claude reads: CLAUDE.md", "[must] Always run tests.  (CLAUDE.md:4)", "These instructions disagree: one says", "A file it points to is missing: gone.md"}},
	}
	for _, c := range cases {
		out, err := r.run(c.args...)
		if err != nil {
			t.Errorf("%v: %v", c.args, err)
			continue
		}
		for _, w := range c.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: missing %q in\n%s", c.args, w, out)
			}
		}
	}
}
