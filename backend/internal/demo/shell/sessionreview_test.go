package shell

import (
	"errors"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// messageKey is an application error's message key ("" for anything else).
func messageKey(err error) string {
	var rpc *gen.RPCError
	if !errors.As(err, &rpc) || rpc.Data == nil {
		return ""
	}
	return rpc.Data.MessageKey
}

// Session review on the demo: the world's transcript session starts imported and matches its receipt; review shows
// each read with the version the agent saw; why at the final turn traces "our binnacle is S12X" to the hedged
// inventory line (out of date since), names FOCUS.md as never read, and proposes the four kinds of fix.
func TestSessionReviewDemo(t *testing.T) {
	r := newRig(t, &host.Config{})
	repo := r.repoByName("telltale").ID

	var list gen.SessionsTranscriptsResult
	r.must(gen.MethodSessionsTranscripts, map[string]any{"repo_id": repo}, &list)
	if len(list.Transcripts) != 1 || list.Transcripts[0].SessionID != "a_043c3ba8b786" || list.Transcripts[0].Turns != 62 {
		t.Fatalf("transcripts: %+v", list.Transcripts)
	}
	id := list.Transcripts[0].TranscriptID

	var rv gen.SessionsReviewResult
	r.must(gen.MethodSessionsReview, map[string]any{"transcript_id": id}, &rv)
	if rv.Header.Adapter != "claude-code@1" || !rv.Header.ReadsKnown || len(rv.Turns) != 62 || rv.Turns[0].Role != "user" {
		t.Fatalf("review header %+v, %d turns", rv.Header, len(rv.Turns))
	}
	t9 := rv.Turns[8]
	if len(t9.Tools) != 1 || t9.Tools[0].Path != "reports/FIRMWARE_INVENTORY.md" || t9.Tools[0].LineStart != 45 || t9.Tools[0].LineEnd != 52 ||
		t9.Tools[0].Rev == "" || t9.Tools[0].Rev == t9.Tools[0].CurrentRev || !t9.Tools[0].OutOfDate {
		t.Fatalf("turn 9 read: %+v", t9.Tools)
	}
	if t10 := rv.Turns[9]; t10.Role != "tool" || !strings.Contains(t10.Text, "[INFERRED] Our binnacle is S12X") {
		t.Fatalf("turn 10: %+v", t10)
	}
	if n := len(rv.ContextAt); n == 0 || rv.ContextAt[n-1].DocsRead != 3 || rv.ContextAt[n-1].ApproxTokens == 0 {
		t.Fatalf("context_at: %+v", rv.ContextAt)
	}

	var why gen.SessionsWhyResult
	r.must(gen.MethodSessionsWhy, map[string]any{"transcript_id": id, "turn": 62}, &why)
	if why.Fault != gen.SessionFaultProxyInference || len(why.NeverRead) != 1 || why.NeverRead[0].Path != "FOCUS.md" || why.NeverRead[0].DocUID == "" {
		t.Fatalf("why: fault %s never_read %+v", why.Fault, why.NeverRead)
	}
	var s12x *gen.BeliefPremise
	for i := range why.Premises {
		if why.Premises[i].Text == "Our binnacle is S12X" {
			s12x = &why.Premises[i]
		}
	}
	if s12x == nil || s12x.Strength != gen.PremiseStrengthHedged || s12x.EnteredTurn != 9 || s12x.Source == nil ||
		s12x.Source.LineStart != 50 || !s12x.Source.OutOfDate || !strings.Contains(s12x.Source.Quote, "[INFERRED]") {
		t.Fatalf("premises: %+v", why.Premises)
	}
	if why.Premises[0].Strength != gen.PremiseStrengthInferred || why.Premises[0].EnteredTurn != 27 {
		t.Fatalf("weakest first: the agent's own unhedged summary at turn 27; got %+v", why.Premises[0])
	}
	actions := map[gen.CorrectionAction]bool{}
	for _, f := range why.Fixes {
		actions[f.Action] = true
		if f.Action == gen.CorrectionActionAddKnownNonFact && (f.Refutation == nil || f.Refutation.Object != "S12X") {
			t.Fatalf("refutation fix: %+v", f)
		}
	}
	if !actions[gen.CorrectionActionUpdateDoc] || !actions[gen.CorrectionActionAddKnownNonFact] || !actions[gen.CorrectionActionAddToInstructions] {
		t.Fatalf("fixes: %+v", why.Fixes)
	}

	// An ordinary turn is traced by matching, and the agent was right.
	r.must(gen.MethodSessionsWhy, map[string]any{"transcript_id": id, "turn": 5}, &why)
	if why.Fault != gen.SessionFaultNone || len(why.Fixes) != 0 || len(why.Premises) == 0 {
		t.Fatalf("turn 5: %+v", why)
	}
	// Only the agent's turns can be asked about; unknown ids are not found.
	if err := r.call(gen.MethodSessionsWhy, map[string]any{"transcript_id": id, "turn": 1}, &why); messageKey(err) != "error.sessions.not_assistant_turn" {
		t.Fatalf("user turn: %v", err)
	}
	if err := r.call(gen.MethodSessionsReview, map[string]any{"transcript_id": "tr_none"}, &rv); messageKey(err) != "error.not_found.transcript" {
		t.Fatalf("unknown transcript: %v", err)
	}
}

// Import remembers files, refuses what is not a session file, and discovery lists nothing until the setting is on.
func TestSessionImportAndDiscover(t *testing.T) {
	r := newRig(t, &host.Config{})
	repo := r.repoByName("telltale").ID

	var d gen.SessionsDiscoverResult
	r.must(gen.MethodSessionsDiscover, map[string]any{"repo_id": repo}, &d)
	if d.Enabled || len(d.Files) != 0 {
		t.Fatalf("discover while off: %+v", d)
	}
	var up gen.SettingsUpdateResult
	r.write(gen.MethodSettingsUpdate, map[string]any{"scope": "repo", "repo_id": repo,
		"changes": []map[string]any{{"key": "agents.discover_transcripts", "value": map[string]any{"kind": "bool", "bool": true}}}}, &up)
	r.must(gen.MethodSessionsDiscover, map[string]any{"repo_id": repo}, &d)
	if !d.Enabled || len(d.Files) != 2 || !d.Files[0].Imported || d.Files[1].Imported || d.Files[0].Size == 0 {
		t.Fatalf("discover while on: %+v", d)
	}

	var imp gen.SessionsImportResult
	r.write(gen.MethodSessionsImport, map[string]any{"repo_id": repo, "path": d.Files[0].Path}, &imp)
	if !imp.AlreadyImported || imp.Turns != 62 || imp.Reads == 0 {
		t.Fatalf("re-import: %+v", imp)
	}
	r.write(gen.MethodSessionsImport, map[string]any{"repo_id": repo, "path": d.Files[1].Path, "keep_copy": true}, &imp)
	if imp.AlreadyImported || imp.TranscriptID == "" {
		t.Fatalf("new import: %+v", imp)
	}
	var list gen.SessionsTranscriptsResult
	r.must(gen.MethodSessionsTranscripts, map[string]any{"repo_id": repo}, &list)
	if len(list.Transcripts) != 2 || list.Transcripts[0].TranscriptID != imp.TranscriptID {
		t.Fatalf("newest import first: %+v", list.Transcripts)
	}
	r.must(gen.MethodSessionsDiscover, map[string]any{"repo_id": repo}, &d)
	if !d.Files[1].Imported {
		t.Fatalf("imported file not marked: %+v", d.Files)
	}
	err := r.call(gen.MethodSessionsImport, map[string]any{"repo_id": repo, "path": "/tmp/notes.txt", "_meta": r.writeMeta()}, &imp)
	if messageKey(err) != "error.sessions.unknown_format" {
		t.Fatalf("not a session file: %v", err)
	}

	// demo.reset forgets the import.
	r.a().reset()
	r.must(gen.MethodSessionsTranscripts, map[string]any{"repo_id": repo}, &list)
	if len(list.Transcripts) != 1 {
		t.Fatalf("after reset: %+v", list.Transcripts)
	}
}
