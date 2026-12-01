package judge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/judged"
)

// fakeModel answers by rule name and counts its calls.
type fakeModel struct {
	ready   bool
	answers map[string]Answer
	calls   int
}

func (*fakeModel) ID() string     { return "fake-1" }
func (*fakeModel) OnDevice() bool { return true }
func (m *fakeModel) Ready(context.Context) (bool, string) {
	if m.ready {
		return true, ""
	}
	return false, judged.WaitModelNotReady
}
func (m *fakeModel) Judge(_ context.Context, c *Candidate) (Answer, error) {
	m.calls++
	a, ok := m.answers[judged.RuleName(c.Rule)]
	if !ok {
		return Answer{}, errors.New("no answer")
	}
	return a, nil
}

func finding(fp, rule, path string, line int, excerpt string) engine.Finding {
	return engine.Finding{Fingerprint: fp, Candidate: engine.Candidate{
		Rule: engine.MustRuleID(rule), Title: "title of " + fp, Severity: engine.Medium,
		Subject:  engine.Subject{Kind: engine.NodeDoc, ID: "d1", Path: path, Line: line},
		Evidence: []engine.Evidence{{Kind: "span", Path: path, StartLine: line, EndLine: line, Excerpt: excerpt, CommitOID: "c1"}},
	}}
}

func repo(t *testing.T) DirSource {
	t.Helper()
	dir := t.TempDir()
	var lines []string
	for i := 1; i <= 20; i++ {
		lines = append(lines, "line "+string(rune('a'+i)))
	}
	lines[9] = "See docs/plans/marathon-log.md for the run."
	lines[14] = "Use window_h hours for the polled feed."
	if err := os.WriteFile(filepath.Join(dir, "README.md"), []byte(strings.Join(lines, "\n")+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return DirSource{Root: dir, DiffFunc: func(path, commit string) (string, error) {
		return "--- a/" + path + "\n+++ b/" + path + "\n-old words\n+Use window_h hours for the polled feed.", nil
	}}
}

func TestVerdictsDecideWhereFindingsShow(t *testing.T) {
	ctx := context.Background()
	src := repo(t)
	fs := []engine.Finding{
		finding("fp-trip", "decision.tripwire_hit@1", "README.md", 10, ""),
		finding("fp-claim", "consistency.claim_value_conflict@1", "README.md", 15, "Use window_h hours for the polled feed."),
		finding("fp-ref", "integrity.missing_reference@1", "README.md", 10, ""),
	}
	var cands []Candidate
	for i := range fs {
		cands = append(cands, Nominate(&fs[i], src))
	}
	ref := cands[2]
	if len(ref.Passages) != 1 || ref.Passages[0].Quote != "See docs/plans/marathon-log.md for the run." ||
		!strings.Contains(ref.Passages[0].Context, "line e") || !strings.Contains(ref.Diff, "+Use window_h") {
		t.Fatalf("candidate lacks quote, surrounding text or diff: %+v", ref)
	}

	model := &fakeModel{ready: true, answers: map[string]Answer{
		"decision.tripwire_hit":            {Outcome: judged.NotReal, Why: "The line only mentions the word; it doesn't go against the decision."},
		"consistency.claim_value_conflict": {Outcome: judged.NotSure, Why: "Can't tell if these are the same setting."},
		"integrity.missing_reference": {Outcome: judged.Real, Why: "The file it points to isn't there.",
			Quote: "see docs/plans/marathon-log.md", Counter: "made up words", Fix: "Fix the link.", Severity: engine.High},
	}}
	st := &Stage{Store: FileStore{Dir: t.TempDir()}, OnDevice: model, Now: func() time.Time { return time.Unix(100, 0) }}
	rep, err := st.Run(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	ids := func(items []Item) (out []string) {
		for _, it := range items {
			out = append(out, it.Candidate.Fingerprint)
		}
		return out
	}
	if got := ids(rep.Briefing()); len(got) != 1 || got[0] != "fp-ref" {
		t.Errorf("Briefing = %v, want only the confirmed fp-ref", got)
	}
	if got := strings.Join(ids(rep.List()), ","); got != "fp-claim,fp-ref" {
		t.Errorf("List = %v, want fp-claim,fp-ref (not real hidden)", got)
	}
	if got := strings.Join(ids(rep.Audit()), ","); got != "fp-trip,fp-claim,fp-ref" {
		t.Errorf("Audit = %v, want every candidate", got)
	}
	if it := rep.Items[0]; it.State != judged.Rejected || it.Help != "The line only mentions the word; it doesn't go against the decision." {
		t.Errorf("rejected item = %+v", it)
	}
	if it := rep.Items[1]; it.State != judged.Unsure || it.Label != "Not sure" {
		t.Errorf("not sure item: state %q label %q", it.State, it.Label)
	}
	if v := rep.Items[2].Verdict; v == nil || v.Quote == "" || v.Counter != "" || v.Severity != engine.High || v.Fix == "" || v.Hash != cands[2].Hash() {
		t.Errorf("confirmed verdict: %+v (the made-up second quote must be dropped)", v)
	}

	// Same candidates again: every verdict comes from the store, the model is not asked.
	before := model.calls
	rep2, err := st.Run(ctx, cands)
	if err != nil || model.calls != before || rep2.Items[0].State != judged.Rejected {
		t.Errorf("second run asked the model again: calls %d -> %d, err %v", before, model.calls, err)
	}
}

func TestNoModelUntrustedRulesWait(t *testing.T) {
	ctx := context.Background()
	fs := []engine.Finding{
		finding("fp-orphan", "orphan.no_inbound@1", "README.md", 3, "line d"),
		finding("fp-good", "instructions.agent_written_unreviewed@1", "README.md", 4, "line e"),
	}
	var cands []Candidate
	for i := range fs {
		cands = append(cands, Nominate(&fs[i], nil))
	}
	model := &fakeModel{ready: false}
	key := map[string]judged.Precision{"instructions.agent_written_unreviewed": {Real: 19, Total: 20}}
	st := &Stage{Store: NewMemStore(), OnDevice: model, Key: key}
	rep, err := st.Run(ctx, cands)
	if err != nil {
		t.Fatal(err)
	}
	if model.calls != 0 {
		t.Errorf("a model that isn't ready was asked %d times", model.calls)
	}
	if rep.Items[0].State != judged.Waiting || rep.Items[1].State != judged.Unchecked {
		t.Errorf("states = %q, %q; want waiting, unchecked", rep.Items[0].State, rep.Items[1].State)
	}
	if rep.NothingNeedsYou() {
		t.Error("NothingNeedsYou is true while a candidate waits")
	}
	want := "1 possible problem is waiting to be checked. Plumb checks them on this Mac once Apple Intelligence is ready."
	if got := rep.Status(); got != want {
		t.Errorf("Status = %q, want %q", got, want)
	}

	// Only the waiting one left: still not "nothing needs you".
	only, _ := st.Run(ctx, cands[:1])
	if len(only.List()) != 0 || only.NothingNeedsYou() || only.Status() == "" {
		t.Errorf("with only waiting candidates: list %d, nothing needs you %v, status %q", len(only.List()), only.NothingNeedsYou(), only.Status())
	}
}
