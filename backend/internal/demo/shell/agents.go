package shell

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// demoSessionLimit is the answer's default size, as the real daemon's.
const demoSessionLimit = 20

// demoGateMax is the most documents a demo gate names (the receipt's docs_to_update cap).
const demoGateMax = 10

// AgentsSessions implements gen.ShellHandlers (ag-03, as-01): the demo's agent sessions as receipts, live first,
// then the world's ended sessions newest first. The live session is the area's (the script grows and ends it); ended
// ones come from the world: the transcript session (hooked) and the sessions inferred from Co-Authored-By commits.
// The world has documents but no code files, so file lists name documents only and impact is not checked.
func (h *handlers) AgentsSessions(_ context.Context, _ *gen.Principal, p *gen.AgentsSessionsParams) (*gen.AgentsSessionsResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if p.RepoID != "" {
		if _, err := a.repo(p.RepoID); err != nil {
			return nil, err
		}
	}
	type row struct {
		s  *gen.AgentSession
		se *world.Session
	}
	var rows []row
	match := func(repoID, id string) bool {
		return (p.RepoID == "" || repoID == p.RepoID) && (p.SessionID == "" || id == p.SessionID)
	}
	for _, s := range a.st.live {
		if match(s.RepoID, s.SessionID) {
			se, _ := a.w.Session(s.SessionID)
			rows = append(rows, row{s, se})
		}
	}
	for i := range a.w.Sessions {
		se := &a.w.Sessions[i]
		if _, known := a.st.live[se.ID]; known || se.Live || !match(se.RepoID, se.ID) {
			continue
		}
		rows = append(rows, row{a.agentSession(se, len(se.Docs)), se})
	}
	slices.SortFunc(rows, func(x, y row) int {
		if x.s.Live != y.s.Live {
			if x.s.Live {
				return -1
			}
			return 1
		}
		if c := y.s.StartedAt.Compare(x.s.StartedAt); c != 0 {
			return c
		}
		return cmp.Compare(x.s.SessionID, y.s.SessionID)
	})
	limit := int(p.Limit)
	if limit <= 0 {
		limit = demoSessionLimit
	}
	res := &gen.AgentsSessionsResult{Sessions: []gen.AgentSessionReceipt{}, Meta: a.meta(p.RepoID)}
	for _, r := range rows {
		if len(res.Sessions) == limit {
			break
		}
		res.Sessions = append(res.Sessions, a.sessionReceipt(r.s, r.se))
	}
	return res, nil
}

// sessionReceipt is one session's receipt. se is nil for a session the world does not know (none today).
func (a *Area) sessionReceipt(s *gen.AgentSession, se *world.Session) gen.AgentSessionReceipt {
	r := gen.AgentSessionReceipt{
		SessionID: s.SessionID, RepoID: s.RepoID, Agent: s.Agent, Branch: s.Branch, Worktree: s.Worktree,
		StartedAt: s.StartedAt.UTC(), Live: s.Live, FilesRead: []string{}, FilesWritten: []string{},
		DocsRead: []string{}, DocsWritten: []string{}, DocsToUpdate: []string{},
	}
	if !s.EndedAt.IsZero() {
		r.EndedAt = s.EndedAt.UTC().Truncate(time.Second)
	}
	r.FilesWrittenCount = s.DocsTouched
	if se == nil {
		return r
	}
	a.detection(&r, se)
	changed := map[string]bool{}
	for _, sd := range se.Docs {
		d, ok := a.w.Doc(sd.DocID)
		if !ok {
			continue
		}
		changed[d.ID] = true
		switch sd.Change {
		case "NEW":
			r.DocsCreated = append(r.DocsCreated, d.Path)
		case "DEL":
			r.DocsDeleted = append(r.DocsDeleted, d.Path)
		default:
			r.DocsUpdated = append(r.DocsUpdated, d.Path)
		}
		if sd.Artifact {
			r.Artifacts = append(r.Artifacts, d.Path)
		}
	}
	for _, rd := range se.Reads {
		d, ok := a.w.Doc(rd.DocID)
		if !ok {
			continue
		}
		if !s.Live {
			r.DocsRead = append(r.DocsRead, d.Path)
		}
		if rd.Findings > 0 {
			r.DocsReadWithFindings = append(r.DocsReadWithFindings, gen.AgentDocReadFinding{
				Path: d.Path, OpenFindings: int64(rd.Findings), WorstSeverity: a.worstOpenSeverity(d.ID),
			})
		}
	}
	r.CouldNotVerify = slices.Clone(se.CouldntVerify)
	if !s.Live {
		// An ended session's lists are complete: the world names every document it touched.
		r.DocsWritten = append(slices.Clone(r.DocsCreated), r.DocsUpdated...)
		r.FilesReadCount = int64(len(r.DocsRead))
		r.Gate = a.demoGate(se, changed)
	}
	if r.Detection == gen.AgentDetectionInferred {
		r.CouldNotVerify = append(r.CouldNotVerify, "Plumb saw only the commits, so it can't tell what the agent read or whether it checked Plumb first.")
	}
	return r
}

// detection fills how Plumb knows about the session (APP_DESIGN 12.8).
func (a *Area) detection(r *gen.AgentSessionReceipt, se *world.Session) {
	if !se.Exact {
		r.Detection, r.Confidence = gen.AgentDetectionInferred, 0.9
		r.DetectionReason = "Its commit says Co-Authored-By: " + se.Agent + "."
		if n := len(se.Commits); n > 1 {
			r.DetectionReason = fmt.Sprintf("Its %d commits say Co-Authored-By: %s; commits within 6 hours count as one session.", n, se.Agent)
		}
		return
	}
	r.Detection, r.Confidence = gen.AgentDetectionHooked, 1
	r.DetectionReason = se.Agent + "'s hooks reported this session while it ran."
	if se.Live {
		// The designed live session starts with get_context and checks its impact before writing (Today's story).
		r.ConsultedContext = true
		r.MCPTools = []gen.AgentMcpToolUse{{Tool: "mcp__plumb__get_context", Calls: 1}, {Tool: "mcp__plumb__impact_of_changes", Calls: 1}}
	}
}

// worstOpenSeverity is the worst severity among a document's open findings ("info" when none is open now).
func (a *Area) worstOpenSeverity(docID string) gen.Severity {
	worst := world.SevInfo
	for _, id := range a.docFind[docID] {
		f := &a.w.Findings[a.findings[id]]
		if st := a.findingState(f).State; (st == world.StateSuspected || st == world.StateConfirmed) && sevRank(f.Severity) < sevRank(worst) {
			worst = f.Severity
		}
	}
	return gen.Severity(worst)
}

// demoGate is the demo's documentation gate for an ended session. The world has no code changes, so it stands in
// with what it has: documents that link to a document the session changed, and documents about the branch's topic
// (feature/can-decoder: paths with "can-decoder"), that the session left as they were.
func (a *Area) demoGate(se *world.Session, changed map[string]bool) *gen.DocGate {
	g := &gen.DocGate{Docs: []gen.DocGateDoc{}}
	if len(changed) == 0 && len(se.Commits) == 0 {
		g.Status, g.Message = gen.DocGateStatusPass, "This session changed no files, so no document fell behind."
		return g
	}
	seen := map[string]bool{}
	add := func(d *world.Doc, reason string) {
		if changed[d.ID] || seen[d.ID] || len(g.Docs) == demoGateMax {
			return
		}
		seen[d.ID] = true
		g.Docs = append(g.Docs, gen.DocGateDoc{Path: d.Path, Reason: reason})
	}
	for i := range a.w.Links {
		l := &a.w.Links[i]
		if l.RepoID != se.RepoID || l.ToDoc == "" || !changed[l.ToDoc] {
			continue
		}
		from, ok1 := a.w.Doc(l.FromDoc)
		to, ok2 := a.w.Doc(l.ToDoc)
		if ok1 && ok2 {
			add(from, fmt.Sprintf("Line %d links to %s, which this session changed; check it still says the same.", l.Line, to.Path))
		}
	}
	if topic := path.Base(se.Branch); strings.Contains(se.Branch, "/") && topic != "" {
		for i := range a.w.Docs {
			if d := &a.w.Docs[i]; d.RepoID == se.RepoID && strings.Contains(path.Base(d.Path), topic) {
				add(d, "Describes the "+strings.ReplaceAll(topic, "-", " ")+" this session worked on ("+se.Branch+") and was not updated.")
			}
		}
	}
	if len(g.Docs) == 0 {
		g.Status, g.Message = gen.DocGateStatusPass, "Every document that points at what this session changed was updated, or none needed it."
		return g
	}
	g.Status = gen.DocGateStatusWarn
	g.Message = fmt.Sprintf("%d %s may now be out of date: this session changed what %s, and left %s as %s. Plumb never blocks the work; have a look when you can.",
		len(g.Docs), plural(len(g.Docs), "document", "documents"), plural(len(g.Docs), "it describes", "they describe"),
		plural(len(g.Docs), "it", "them"), plural(len(g.Docs), "it was", "they were"))
	return g
}
