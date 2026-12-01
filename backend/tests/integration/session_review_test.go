package integration

import (
	"encoding/json/v2"
	"strings"
	"testing"

	"plumb.app/backend/internal/daemon/daemontest"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/service/sessionreview"
	"plumb.app/backend/internal/testsupport"
)

func srOp(t *testing.T, cat *kit.Catalogue, method string, params map[string]any, out any) error {
	t.Helper()
	raw, _ := json.Marshal(params)
	res, err := cat.Ops()[method](t.Context(), &gen.Principal{}, func(v any) error { return json.Unmarshal(raw, v) })
	if err != nil {
		return err
	}
	b, _ := json.Marshal(res)
	return json.Unmarshal(b, out)
}

// TestSessionReviewBeliefTrace runs the real daemon on the entropy-small fixture and walks the Session review ops
// the app calls: import the transcript, import it again, review it, ask why at the refusal turn, and look for
// session files with discovery off.
func TestSessionReviewBeliefTrace(t *testing.T) {
	session := testsupport.Fixture(t, "small", "transcripts/transcriptBeliefTrace.jsonl")
	env := daemontest.Open(t, "small/telltale")
	var contribs []kit.Contribution
	for _, f := range sessionreview.Contributions() {
		contribs = append(contribs, f())
	}
	cat, err := kit.NewCatalogue(env.Daemon, contribs...)
	if err != nil {
		t.Fatal(err)
	}
	repo := env.Repo.ID().String()

	var imp gen.SessionsImportResult
	params := map[string]any{"repo_id": repo, "path": session, "keep_copy": false, "_meta": map[string]any{"idempotency_key": "k1"}}
	if err := srOp(t, cat, gen.MethodSessionsImport, params, &imp); err != nil {
		t.Fatal(err)
	}
	if imp.AlreadyImported || imp.Turns != 62 || imp.Reads != 19 || !strings.HasPrefix(imp.TranscriptID, "tr_") {
		t.Fatalf("import: %+v", imp)
	}

	// The same file again stores nothing and points at the first import.
	var again gen.SessionsImportResult
	params["_meta"] = map[string]any{"idempotency_key": "k2"}
	if err := srOp(t, cat, gen.MethodSessionsImport, params, &again); err != nil {
		t.Fatal(err)
	}
	if !again.AlreadyImported || again.TranscriptID != imp.TranscriptID {
		t.Fatalf("second import: %+v, want already_imported %s", again, imp.TranscriptID)
	}

	var rv gen.SessionsReviewResult
	if err := srOp(t, cat, gen.MethodSessionsReview, map[string]any{"transcript_id": imp.TranscriptID}, &rv); err != nil {
		t.Fatal(err)
	}
	if rv.Header.RepoID != repo || len(rv.Turns) != 62 || !rv.Header.ReadsKnown || rv.Turns[8].Tools[0].Path != "reports/FIRMWARE_INVENTORY.md" {
		t.Fatalf("review: %+v", rv.Header)
	}

	// Why at the refusal turn: the golden premise (hedged quote of the inventory line the agent read at turn 9),
	// FOCUS.md never read, and the fault a proxy inference with a plan to fix the knowledge.
	var why gen.SessionsWhyResult
	if err := srOp(t, cat, gen.MethodSessionsWhy, map[string]any{"transcript_id": imp.TranscriptID, "turn": 62}, &why); err != nil {
		t.Fatal(err)
	}
	if err := why.Validate(); err != nil {
		t.Fatal(err)
	}
	var main *gen.BeliefPremise
	for i := range why.Premises {
		if why.Premises[i].Text == "Our binnacle is S12X" {
			main = &why.Premises[i]
		}
	}
	if main == nil || main.Strength != gen.PremiseStrengthHedged || main.EnteredTurn != 9 || main.Source == nil ||
		main.Source.Path != "reports/FIRMWARE_INVENTORY.md" || main.Source.LineStart != 50 || !main.Source.OutOfDate || main.Source.DocUID == "" {
		t.Fatalf("premises: %+v", why.Premises)
	}
	if len(why.NeverRead) == 0 || why.NeverRead[0].Path != "FOCUS.md" {
		t.Fatalf("never read: %+v", why.NeverRead)
	}
	if why.Fault != gen.SessionFaultProxyInference || len(why.Fixes) == 0 {
		t.Fatalf("fault %s, %d fixes", why.Fault, len(why.Fixes))
	}

	// Discovery is off by default: nothing is looked at and the answer says so.
	var disc gen.SessionsDiscoverResult
	if err := srOp(t, cat, gen.MethodSessionsDiscover, map[string]any{"repo_id": repo}, &disc); err != nil {
		t.Fatal(err)
	}
	if disc.Enabled || len(disc.Files) != 0 {
		t.Fatalf("discover with the setting off: %+v", disc)
	}
}
