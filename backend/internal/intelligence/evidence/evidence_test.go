package evidence

import (
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/claimrules"
	"plumb.app/backend/internal/engines/dups"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/intelligence"
	"plumb.app/backend/internal/store"
)

func TestAIEvidenceSentences(t *testing.T) {
	md := "---\ntitle: X\n---\n# Sync\n\nSync runs every 5 minutes. It may move to [events](e.md) later.\n\n" +
		"```go\nfunc x() {}\n```\n\n- First item\n- [ ] Second item\n\n| a | b |\n|---|---|\n<!-- hidden -->\n"
	got := Sentences([]byte(md))
	want := []string{"Sync", "Sync runs every 5 minutes.", "It may move to events later.", "First item", "Second item", "a | b"}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("sentences\n got %q\nwant %q", got, want)
	}
	if s := Sentences([]byte(strings.Repeat("word ", 200))); len(s) != 1 || len(s[0]) > MaxSentence+len("…") {
		t.Fatalf("long sentence not clipped: %d", len(s[0]))
	}
}

func TestAIEvidenceDoc(t *testing.T) {
	in, ok := Doc("r1", "d1", "oid1", []byte("# Title\n\nOne. Two."))
	if !ok || len(in.Evidence) != 3 || in.Evidence[2].Ref != "doc:d1#S2" || in.Evidence[0].Hash != "oid1" {
		t.Fatalf("doc input: %+v", in)
	}
	if _, err := in.Check(); err != nil {
		t.Fatal(err)
	}
	if _, ok := Doc("r1", "d2", "oid2", []byte("```\ncode only\n```\n")); ok {
		t.Fatal("a document without prose has no input")
	}
	big := strings.Repeat("A sentence here. ", 500)
	in, _ = Doc("r1", "d3", "o", []byte(big))
	spec, _ := intelligence.Lookup(intelligence.TaskDocSummarize)
	if len(in.Evidence) != spec.MaxEvidence {
		t.Fatalf("evidence not bounded: %d", len(in.Evidence))
	}
}

func TestAIEvidenceFinding(t *testing.T) {
	ev := func(path, text string) engine.Evidence {
		return engine.Evidence{Path: path, ContentOID: "c-" + path, StartLine: 1, EndLine: 2, Excerpt: text}
	}
	dup := &store.FindingRecord{Fingerprint: "f1", Rule: dups.RuleNear,
		Evidence: []engine.Evidence{ev("a.md", "Setup: run make."), ev("b.md", "Setup: run make, then test.")}}
	in, ok := Finding("r1", dup)
	if !ok || in.Task != intelligence.TaskDuplicateAdjudicate || string(in.Payload) != `{"candidates":2}` ||
		in.Evidence[1].Role != "1" || in.Evidence[0].Ref != "file:a.md#L1-2" {
		t.Fatalf("duplicate input: %+v %s", in, in.Payload)
	}
	con := &store.FindingRecord{Fingerprint: "f2", Rule: claimrules.RuleValueConflict,
		Evidence: []engine.Evidence{ev("a.md", "Polls every 5 s."), ev("b.md", "Never polls."), ev("c.md", "Other.")}}
	in, ok = Finding("r1", con)
	if !ok || in.Task != intelligence.TaskContradictionCheck || len(in.Evidence) != 2 || in.Evidence[0].Role != "a" || in.Evidence[1].Role != "b" {
		t.Fatalf("contradiction input: %+v", in)
	}
	one := &store.FindingRecord{Fingerprint: "f3", Rule: claimrules.RuleValueConflict,
		Evidence: []engine.Evidence{ev("a.md", "X is 1."), ev("a.md", "X is 2.")}}
	if in, ok = Finding("r1", one); !ok || in.Evidence[0].Role != "a" || in.Evidence[1].Role != "b" {
		t.Fatalf("one-document contradiction: %+v", in)
	}
	if _, ok := Finding("r1", &store.FindingRecord{Rule: dups.RuleExact, Evidence: []engine.Evidence{ev("a.md", "x"), ev("a.md", "y")}}); ok {
		t.Fatal("a duplicate inside one document is not adjudicated")
	}
	if _, ok := Finding("r1", &store.FindingRecord{Rule: claimrules.RuleLostEvidence, Evidence: dup.Evidence}); ok {
		t.Fatal("a rule without an AI task has no input")
	}
}
