package cli

import (
	"strings"
	"testing"
)

const meta = `"_meta":{"snapshot_id":"s","generation":1,"indexed_at":"2026-01-01T00:00:00Z","stale":false}`

const reviewJSON = `{"header":{"transcript_id":"tr1","repo_id":"r1","agent":"claude-code","branch":"main","started_at":"2026-01-01T00:00:00Z","ended_at":"2026-01-01T01:00:00Z","turns":3,"adapter":"claude-code@1","kept_copy":false,"redactions":0,"reads_known":true},"turns":[` +
	`{"n":1,"role":"user","text":"Is the inventory ready?","tools":[]},` +
	`{"n":2,"role":"assistant","text":"Yes, the inventory is complete.","tools":[{"name":"Read","path":"docs/inventory.md","line_start":1,"line_end":9,"out_of_date":true}]},` +
	`{"n":3,"role":"assistant","text":"Done.","tools":[]}],"context_at":[],` + meta + `}`

const whyBad = `{"premises":[{"text":"the inventory is complete","strength":"inferred","basis":"it was never stated","entered_turn":2,"source":{"path":"docs/inventory.md","line_start":1,"line_end":9,"out_of_date":true,"quote":"q"}}],"never_read":[{"path":"docs/review.md","title":"Review log","why":"it says 3 items are missing"}],"fault":"proxy_inference","fixes":[{"action":"update_doc","path":"docs/inventory.md","text":"Add a status line saying 3 items are missing."}],` + meta + `}`
const whyOK = `{"premises":[],"never_read":[],"fault":"none","fixes":[],` + meta + `}`

func reviewRig(t *testing.T, why string) *rig {
	r := newRig(t)
	r.daemon(map[string]string{
		"sessions.import": `{"transcript_id":"tr1","already_imported":false,"turns":3,"reads":1,"redactions":2}`,
		"sessions.review": reviewJSON,
		"sessions.why":    why,
	})
	return r
}

func TestReviewSessionPrintsSessionAndTrace(t *testing.T) {
	r := reviewRig(t, whyBad)
	out, err := r.run("review-session", "s.jsonl")
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{"Session with claude-code, 3 turn(s), 1 file read(s)", "2 secret(s)", "Is the inventory ready?", "read docs/inventory.md (lines 1-9) - the file has changed since",
		"Turn 2: The agent guessed", "the inventory is complete [inferred]", "docs/review.md: it says 3 items are missing", "1. Add a status line"} {
		if !strings.Contains(out, w) {
			t.Errorf("missing %q in\n%s", w, out)
		}
	}
}

func TestReviewSessionSaysWhenNothingWentWrong(t *testing.T) {
	r := reviewRig(t, whyOK)
	out, err := r.run("review-session", "s.jsonl")
	if err != nil || !strings.Contains(out, "No turn went wrong") || strings.Contains(out, "How to fix") {
		t.Errorf("out %q err %v", out, err)
	}
}

func TestReviewSessionTurnAndJSON(t *testing.T) {
	r := reviewRig(t, whyOK)
	out, err := r.run("review-session", "s.jsonl", "--turn", "2", "--no-transcript")
	if err != nil || !strings.Contains(out, "Turn 2: Nothing went wrong") || strings.Contains(out, "Is the inventory ready?") {
		t.Errorf("out %q err %v", out, err)
	}
	if _, err := r.run("review-session", "s.jsonl", "--turn", "1"); exitCode(err) != ExitUsage {
		t.Errorf("user turn: %v", err)
	}
	r = reviewRig(t, whyBad)
	out, err = r.run("review-session", "s.jsonl", "--json")
	if err != nil || !strings.Contains(out, `"flagged"`) || !strings.Contains(out, `"proxy_inference"`) {
		t.Errorf("json %q err %v", out, err)
	}
}

func TestReviewSessionSaysWhenATurnCouldNotBeChecked(t *testing.T) {
	r := newRig(t)
	r.daemon(map[string]string{"sessions.import": `{"transcript_id":"tr1","already_imported":false,"turns":3,"reads":1,"redactions":0}`, "sessions.review": reviewJSON})
	out, err := r.run("review-session", "s.jsonl")
	if err != nil || !strings.Contains(out, "could not check 2 turn(s) (turn 2, 3)") || strings.Contains(out, "No turn went wrong") {
		t.Errorf("out %q err %v", out, err)
	}
	out, err = r.run("review-session", "s.jsonl", "--json")
	if err != nil || !strings.Contains(out, `"unchecked"`) {
		t.Errorf("json %q err %v", out, err)
	}
}
