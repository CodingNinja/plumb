package shell

import (
	"slices"
	"strings"
	"testing"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/protocol/gen"
)

// Receipts carry the as-01 fields: how each session was detected and why, what it created, changed and left as
// notes, what it read with open findings, whether it consulted Plumb, what could not be verified, and the gate.
func TestAgentsSessionsFullReceipts(t *testing.T) {
	r := newRig(t, &host.Config{})
	repo := r.repoByName("telltale").ID
	var res gen.AgentsSessionsResult
	r.must(gen.MethodAgentsSessions, map[string]any{"repo_id": repo}, &res)
	by := map[string]gen.AgentSessionReceipt{}
	for _, s := range res.Sessions {
		by[s.SessionID] = s
	}
	if len(res.Sessions) != 6 || !res.Sessions[0].Live {
		t.Fatalf("want the live session first, then the 5 ended ones; got %d", len(res.Sessions))
	}

	live := res.Sessions[0]
	if live.Detection != gen.AgentDetectionHooked || live.Confidence != 1 || live.DetectionReason == "" || !live.ConsultedContext ||
		live.Gate != nil || len(live.DocsCreated) != 1 || len(live.DocsUpdated) != 2 || len(live.Artifacts) != 1 {
		t.Fatalf("live receipt: %+v", live)
	}
	if len(live.DocsReadWithFindings) != 1 || live.DocsReadWithFindings[0].OpenFindings != 2 || live.DocsReadWithFindings[0].WorstSeverity == "" {
		t.Fatalf("live read with findings: %+v", live.DocsReadWithFindings)
	}

	tr := by["a_043c3ba8b786"] // the transcript session: read three reports, changed nothing
	if tr.Detection != gen.AgentDetectionHooked || tr.ConsultedContext || len(tr.DocsRead) != 3 || len(tr.DocsReadWithFindings) != 2 ||
		len(tr.CouldNotVerify) != 2 || tr.Gate == nil || tr.Gate.Status != gen.DocGateStatusPass || len(tr.Gate.Docs) != 0 {
		t.Fatalf("transcript session receipt: %+v", tr)
	}

	inf := by["a_d2bd552474af"] // inferred from one commit that changed docs/trim-tuning-notes.md, which README links to
	if inf.Detection != gen.AgentDetectionInferred || inf.Confidence != 0.9 || !strings.Contains(inf.DetectionReason, "Co-Authored-By") ||
		inf.ConsultedContext || !slices.Equal(inf.DocsUpdated, []string{"docs/trim-tuning-notes.md"}) || len(inf.CouldNotVerify) != 1 {
		t.Fatalf("inferred receipt: %+v", inf)
	}
	if g := inf.Gate; g == nil || g.Status != gen.DocGateStatusWarn || len(g.Docs) != 1 || g.Docs[0].Path != "README.md" ||
		!strings.Contains(g.Docs[0].Reason, "docs/trim-tuning-notes.md") || g.Message == "" {
		t.Fatalf("inferred gate: %+v", inf.Gate)
	}
	art := by["a_51fdf93f9743"] // five agent-style notes, nothing links to them
	if len(art.DocsCreated) != 5 || len(art.Artifacts) != 5 || art.Gate == nil || art.Gate.Status != gen.DocGateStatusPass {
		t.Fatalf("artifact session: %+v", art)
	}

	// The scripted end of the live session gives it a gate: it worked on feature/can-decoder and left the CAN
	// decoder timeouts document as it was (Today's receipt says "gate: warn").
	a := r.a()
	a.mu.Lock()
	a.st.live[live.SessionID].Live = false
	a.st.live[live.SessionID].EndedAt = a.now()
	a.mu.Unlock()
	r.must(gen.MethodAgentsSessions, map[string]any{"session_id": live.SessionID}, &res)
	if len(res.Sessions) != 1 {
		t.Fatalf("one session: %+v", res.Sessions)
	}
	if g := res.Sessions[0].Gate; g == nil || g.Status != gen.DocGateStatusWarn || len(g.Docs) == 0 ||
		!slices.ContainsFunc(g.Docs, func(d gen.DocGateDoc) bool { return strings.Contains(d.Path, "can-decoder") }) {
		t.Fatalf("ended live session gate: %+v", res.Sessions[0].Gate)
	}
}
