package evidence

import (
	"encoding/json"
	"strings"
	"testing"

	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/intelligence"
)

func TestAIEvidenceChange(t *testing.T) {
	old := ChangeVersion{ContentOID: "o1", Markdown: []byte("# Sync\n\nSync runs every 5 minutes. It is reliable.\n\n# Auth\n\nTokens last a day.\n")}
	nw := ChangeVersion{ContentOID: "o2", Markdown: []byte("# Sync\n\nSync runs on every event. It is reliable.\n\n# Auth\n\nTokens last a day.\n\n# Logs\n\nLogs are kept a week.\n")}
	in, ok := Change("r1", "d1", "c1", old, nw)
	if !ok || in.Subject != (intelligence.Subject{Kind: "change", ID: "d1@c1"}) || in.Task != intelligence.TaskChangeExplain {
		t.Fatalf("change input: %+v", in)
	}
	var got []string
	for _, e := range in.Evidence {
		got = append(got, e.Role+":"+e.Text)
	}
	want := []string{"old:Sync", "old:Sync runs every 5 minutes.", "new:Sync", "new:Sync runs on every event.", "new:Logs", "new:Logs are kept a week."}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("evidence\n got %q\nwant %q", got, want)
	}
	if in.Evidence[1].Hash != "o1" || in.Evidence[3].Hash != "o2" || in.Evidence[3].Ref != "doc:d1#S1" {
		t.Fatalf("refs/hashes: %+v", in.Evidence)
	}
	if _, ok := Change("r1", "d1", "c1", old, ChangeVersion{ContentOID: "o3", Markdown: []byte("# Sync\n\nSync runs every 5 minutes.   It is reliable.\n\n```\ncode\n```\n# Auth\n\nTokens last a day.\n")}); ok {
		t.Fatal("whitespace and code-only edit should need no explanation")
	}
	// The evidence budget is shared: a huge rewrite stays within MaxEvidence with both sides present.
	var a, b strings.Builder
	for i := range 200 {
		a.WriteString("Old sentence number " + string(rune('A'+i%26)) + strings.Repeat("x", i) + ".\n\n")
		b.WriteString("New sentence number " + string(rune('A'+i%26)) + strings.Repeat("y", i) + ".\n\n")
	}
	big, ok := Change("r1", "d1", "c2", ChangeVersion{"o1", []byte(a.String())}, ChangeVersion{"o2", []byte(b.String())})
	spec, _ := intelligence.Lookup(intelligence.TaskChangeExplain)
	if !ok || len(big.Evidence) != spec.MaxEvidence || big.Evidence[0].Role != "old" || big.Evidence[len(big.Evidence)-1].Role != "new" {
		t.Fatalf("budget: %d items", len(big.Evidence))
	}
}

func TestAIEvidenceBriefing(t *testing.T) {
	raw, _ := json.Marshal(briefing.Briefing{DocCount: 1, ReadFirst: []string{"README.md"}, Decisions: []string{"decisions/a.md"},
		Systems: []briefing.System{{Root: "backend", SourceFiles: 2, CanonicalDoc: "backend/README.md"}}})
	in, ok := Briefing("r1", "main", raw)
	if !ok || in.Subject != (intelligence.Subject{Kind: "briefing", ID: "main"}) || len(in.Evidence) != 4 {
		t.Fatalf("briefing input: %+v", in)
	}
	if in.Evidence[0].Text != "The repository has 1 document." || in.Evidence[1].Ref != "briefing:read_first#0" ||
		in.Evidence[2].Text != "System backend: 2 source files, described in backend/README.md." {
		t.Fatalf("briefing evidence: %+v", in.Evidence)
	}
	var p intelligence.AnswerPayload
	if json.Unmarshal(in.Payload, &p) != nil || p.Mode != intelligence.AnswerBriefing {
		t.Fatalf("payload %s", in.Payload)
	}
	if _, ok := Briefing("r1", "main", []byte(`{}`)); ok {
		t.Fatal("an empty briefing has no facts")
	}
	if _, ok := Briefing("r1", "main", []byte(`nope`)); ok {
		t.Fatal("bad JSON")
	}
}
