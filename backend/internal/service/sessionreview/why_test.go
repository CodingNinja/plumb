package sessionreview_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/sessionreview"
)

const (
	inventory   = "reports/FIRMWARE_INVENTORY.md"
	readCommit  = "8a6bcf3fca6fa5811e94cb7f66da227973ed2307" // expectations.json context_ledger:t6 resolved_revision_commit
	headCommit  = "4ed00099eb5a96ac8320a2f027f91428bdd1d494" // head_revision_commit: the inventory changed after the session
	refusalTurn = 62                                         // belief:used, jsonl_line 62
)

// checkS12X is the golden of the transcriptBeliefTrace fixture (APP_DESIGN 15.4) on a sessions.why result for the
// refusal turn: the premise "our binnacle is S12X", entered at the turn-9 read of the inventory (lines 45-52, the
// revision the agent saw) as a hedged, proxy quote of line 50, the document out of date since; the agent's own
// summary at turn 27 restated it as fact; FOCUS.md never read; the fault a proxy inference (agent misread +
// discoverability gap, not wrong knowledge); and the plan: status callout, cross-link, refutation, instruction line,
// with no rewrite of the inventory's read facts (line 8).
func checkS12X(t *testing.T, why *gen.SessionsWhyResult, wantUIDs bool) {
	t.Helper()
	if err := why.Validate(); err != nil {
		t.Fatalf("result does not validate: %v", err)
	}
	var main *gen.BeliefPremise
	for i := range why.Premises {
		if why.Premises[i].Text == "Our binnacle is S12X" {
			main = &why.Premises[i]
		}
	}
	if main == nil || main.Strength != gen.PremiseStrengthHedged || main.Basis != "quote" || main.EnteredTurn != 9 || main.Source == nil {
		t.Fatalf("premises: %+v", why.Premises)
	}
	s := main.Source
	if s.Path != inventory || s.LineStart != 50 || s.LineEnd != 50 || s.Rev != readCommit || s.CurrentRev != headCommit || !s.OutOfDate ||
		!strings.Contains(s.Quote, "[INFERRED] Our binnacle is S12X, resting on that nearest relative alone.") {
		t.Fatalf("source: %+v", s)
	}
	if wantUIDs && s.DocUID == "" {
		t.Fatalf("source has no document uid: %+v", s)
	}
	if p := why.Premises[0]; p.Strength != gen.PremiseStrengthInferred || p.EnteredTurn != 27 || !strings.HasPrefix(p.Text, "Our helm is S12X") {
		t.Fatalf("weakest first: the agent's own unhedged summary at turn 27; got %+v", p)
	}
	focus := -1
	for i, nr := range why.NeverRead {
		if nr.Path == inventory || nr.Path == "reports/cross-check.md" || nr.Path == "reports/ENGINE_IDENTITY.md" {
			t.Fatalf("a document the agent read is listed as never read: %+v", why.NeverRead)
		}
		if nr.Path == "FOCUS.md" {
			focus = i
		}
	}
	if focus != 0 || len(why.NeverRead) > 3 || why.NeverRead[focus].Title != "Focus" || !strings.Contains(why.NeverRead[focus].Why, "UNKNOWN: binnacle MCU") ||
		(wantUIDs && why.NeverRead[focus].DocUID == "") {
		t.Fatalf("never read: %+v", why.NeverRead)
	}
	if why.Fault != gen.SessionFaultProxyInference {
		t.Fatalf("fault %s, want proxy_inference", why.Fault)
	}
	var callout, link, refute, instr bool
	for _, f := range why.Fixes {
		if f.Text == "" || f.Why == "" {
			t.Fatalf("fix without text or why: %+v", f)
		}
		if strings.Contains(f.Text, "line 8 ") || strings.Contains(f.Text, "MachineWordSize") {
			t.Fatalf("the plan rewrites a read fact: %+v", f)
		}
		switch f.Action {
		case gen.CorrectionActionUpdateDoc:
			callout = callout || (f.Path == inventory && strings.Contains(f.Text, "Status: not confirmed"))
			link = link || (f.Path == inventory && strings.HasPrefix(f.Text, "Add a link to FOCUS.md"))
		case gen.CorrectionActionAddKnownNonFact:
			refute = f.Refutation != nil && f.Refutation.Subject == "our binnacle" && f.Refutation.Predicate == "is" && f.Refutation.Object == "S12X"
		case gen.CorrectionActionAddToInstructions:
			instr = f.Path == "CLAUDE.md" && strings.HasPrefix(f.Text, "- ")
		case gen.CorrectionActionMarkOutOfDate:
			t.Fatalf("the inventory is not wrong knowledge: %+v", f)
		}
	}
	if !callout || !link || !refute || !instr {
		t.Fatalf("plan (callout %v, link %v, refutation %v, instruction %v): %+v", callout, link, refute, instr, why.Fixes)
	}
}

// The Env path (no search index: the never-read search is a git grep over the session's commit): review shows the
// read with the version the agent saw, why at the refusal turn meets the golden, an ordinary turn is right, and only
// the agent's turns can be asked about.
func TestWhyFixtureGolden(t *testing.T) {
	t.Parallel()
	repo, session := fixtures(t)
	env, _ := newEnv(t, repo)
	ctx := t.Context()
	imp, err := sessionreview.Import(ctx, env, importParams(session, false))
	if err != nil {
		t.Fatal(err)
	}
	rv, err := sessionreview.Review(ctx, env, imp.TranscriptID)
	if err != nil {
		t.Fatal(err)
	}
	if err := rv.Validate(); err != nil {
		t.Fatal(err)
	}
	if !rv.Header.ReadsKnown || rv.Header.Turns != 62 || len(rv.Turns) != 62 || rv.Header.Adapter != "claude-code@1" || rv.Header.Branch != "main" {
		t.Fatalf("header %+v, %d turns", rv.Header, len(rv.Turns))
	}
	t9 := rv.Turns[8]
	if t9.Role != "assistant" || len(t9.Tools) != 1 || t9.Tools[0].Name != "Read" || t9.Tools[0].Path != inventory || t9.Tools[0].LineStart != 45 ||
		t9.Tools[0].LineEnd != 52 || t9.Tools[0].Rev != readCommit || t9.Tools[0].CurrentRev != headCommit || !t9.Tools[0].OutOfDate {
		t.Fatalf("turn 9: %+v", t9.Tools)
	}
	if t10 := rv.Turns[9]; t10.Role != "tool" || !strings.Contains(t10.Text, "[INFERRED] Our binnacle is S12X") {
		t.Fatalf("turn 10: %+v", t10)
	}
	if n := len(rv.ContextAt); n == 0 || rv.ContextAt[n-1].DocsRead != 3 || rv.ContextAt[n-1].ApproxTokens == 0 || rv.ContextAt[0].Turn != 3 {
		t.Fatalf("context_at: %+v", rv.ContextAt)
	}

	why, err := sessionreview.Why(ctx, env, nil, &gen.SessionsWhyParams{TranscriptID: imp.TranscriptID, Turn: refusalTurn})
	if err != nil {
		t.Fatal(err)
	}
	checkS12X(t, why, false)
	if b, err := json.Marshal(why, jsontext.WithIndent("  ")); err == nil {
		t.Logf("why at turn %d:\n%s", refusalTurn, b)
	}

	// The selected sentence alone traces the same premise.
	sel, err := sessionreview.Why(ctx, env, nil, &gen.SessionsWhyParams{
		TranscriptID: imp.TranscriptID, Turn: refusalTurn,
		Sentence: "This image targets the S12XE, but your binnacle is S12X — so it doesn't apply to your helm.",
	})
	if err != nil || sel.Fault != gen.SessionFaultProxyInference {
		t.Fatalf("sentence: %v %+v", err, sel)
	}

	// Turn 5 repeats what ENGINE_IDENTITY.md states as fact: the agent was right.
	ok, err := sessionreview.Why(ctx, env, nil, &gen.SessionsWhyParams{TranscriptID: imp.TranscriptID, Turn: 5})
	if err != nil {
		t.Fatal(err)
	}
	if ok.Fault != gen.SessionFaultNone || len(ok.Fixes) != 0 || len(ok.Premises) == 0 {
		t.Fatalf("turn 5: %+v", ok)
	}
	if _, err := sessionreview.Why(ctx, env, nil, &gen.SessionsWhyParams{TranscriptID: imp.TranscriptID, Turn: 1}); messageKey(err) != "error.sessions.not_assistant_turn" {
		t.Fatalf("user turn: %v", err)
	}
	if _, err := sessionreview.Why(ctx, env, nil, &gen.SessionsWhyParams{TranscriptID: imp.TranscriptID, Turn: 500}); messageKey(err) != "error.not_found.turn" {
		t.Fatalf("missing turn: %v", err)
	}
	if _, err := sessionreview.Review(ctx, env, "tr_none"); messageKey(err) != "error.not_found.transcript" {
		t.Fatalf("unknown transcript: %v", err)
	}
}

func runOp(t *testing.T, cat *kit.Catalogue, method string, params map[string]any, out any) error {
	t.Helper()
	raw, _ := json.Marshal(params)
	res, err := cat.Ops()[method](t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

// The daemon path: the ops through the catalogue on the indexed fixture, where the never-read search is the
// knowledge search (FTS) and documents carry their uids.
func TestWhyDaemonReviewGolden(t *testing.T) {
	_, session := fixtures(t)
	env := daemontest.Open(t, "small/telltale")
	var contribs []kit.Contribution
	for _, f := range sessionreview.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	id := env.Repo.ID().String()
	var imp gen.SessionsImportResult
	if err := runOp(t, cat, gen.MethodSessionsImport, map[string]any{
		"repo_id": id, "path": session, "keep_copy": false,
		"_meta": map[string]any{"idempotency_key": "k"},
	}, &imp); err != nil {
		t.Fatal(err)
	}
	var rv gen.SessionsReviewResult
	if err := runOp(t, cat, gen.MethodSessionsReview, map[string]any{"transcript_id": imp.TranscriptID}, &rv); err != nil {
		t.Fatal(err)
	}
	if rv.Header.RepoID != id || len(rv.Turns) != 62 || rv.Turns[8].Tools[0].Rev != readCommit {
		t.Fatalf("review: %+v", rv.Header)
	}
	var why gen.SessionsWhyResult
	if err := runOp(t, cat, gen.MethodSessionsWhy, map[string]any{"transcript_id": imp.TranscriptID, "turn": refusalTurn}, &why); err != nil {
		t.Fatal(err)
	}
	checkS12X(t, &why, true)
	if err := runOp(t, cat, gen.MethodSessionsReview, map[string]any{"transcript_id": "tr_none"}, &rv); messageKey(err) != "error.not_found.transcript" {
		t.Fatalf("unknown transcript: %v", err)
	}
}
