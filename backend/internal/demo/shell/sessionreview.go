package shell

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	cs "plumb.app/backend/internal/core/settings"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// Session review in the demo (as-01, APP_DESIGN 4.5.22). The demo reads no files: every Claude Code session file it
// imports serves the one transcript in sessionreview_data.go (the telltale session that decided "our binnacle is
// S12X"). The world's transcript session starts imported; sessions.discover lists its file and one older one.

// demoTurn is one transcript turn. A Read call names the lines it got back (from, to); the next turn, a tool
// result, holds them under result (a key of demoReadText).
type demoTurn struct {
	role, at, text string
	tool, path     string
	from, to       int
	result         string
}

// demoClaudeProjects is where Claude Code keeps telltale's session files on the demo's Mac.
const demoClaudeProjects = "/Users/demo/.claude/projects/-work-telltale/"

// demoOlderSessionFile is a second, older session file sessions.discover lists for telltale, not yet imported.
const demoOlderSessionFile = demoClaudeProjects + "a7c41d02-6b1e-4f0a-9d3c-2e8f5b7a1c90.jsonl"

const (
	turnTextMax  = 2048
	quoteTextMax = 1024
	adapterName  = "claude-code@1"
)

// transcriptRec is one imported transcript.
type transcriptRec struct {
	id, repoID string
	sessionID  string // the agent session it belongs to (AgentSessionReceipt.session_id); "" when not known
	agent      string
	branch     string
	sourcePath string
	keepCopy   bool
	importedAt time.Time
}

type transcriptsState struct {
	byID   map[string]*transcriptRec
	byPath map[string]string // source path -> transcript id
}

func (a *Area) transcriptsState() *transcriptsState {
	if a.st.transcripts != nil {
		return a.st.transcripts
	}
	ts := &transcriptsState{byID: map[string]*transcriptRec{}, byPath: map[string]string{}}
	for i := range a.w.Sessions {
		se := &a.w.Sessions[i]
		if se.TranscriptPath == "" {
			continue
		}
		rec := &transcriptRec{
			id: "tr_" + strings.TrimPrefix(se.ID, "a_"), repoID: se.RepoID, sessionID: se.ID, agent: se.Agent, branch: se.Branch,
			sourcePath: demoClaudeProjects + demoTranscriptSessionID + ".jsonl", importedAt: se.End.UTC(),
		}
		ts.byID[rec.id] = rec
		ts.byPath[rec.sourcePath] = rec.id
	}
	a.st.transcripts = ts
	return ts
}

func turnTime(t *demoTurn) time.Time {
	at, _ := time.Parse(time.RFC3339, t.at)
	return at.UTC()
}

func demoReads() int {
	n := 0
	for i := range demoTurns {
		if demoTurns[i].tool == "Read" {
			n++
		}
	}
	return n
}

func clip(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	cut := n
	for cut > 0 && (s[cut]&0xC0) == 0x80 { // do not split a UTF-8 sequence
		cut--
	}
	return s[:cut], true
}

func sessionsError(code gen.PlumbCode, key, msg string) error {
	return gen.NewApplicationError(code, key, msg, false, nil)
}

// SessionsImport implements gen.ShellHandlers.
func (h *handlers) SessionsImport(_ context.Context, _ *gen.Principal, p *gen.SessionsImportParams) (*gen.SessionsImportResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	if !strings.HasPrefix(p.Path, "/") {
		return nil, invalidParams("path must be absolute")
	}
	if !strings.HasSuffix(strings.ToLower(p.Path), ".jsonl") {
		return nil, sessionsError(gen.PlumbCodeInvalidParams, "error.sessions.unknown_format",
			"This file isn't a Claude Code session file (supported: claude-code@1). Paste the text instead to review it without the read ledger.")
	}
	ts := a.transcriptsState()
	res := &gen.SessionsImportResult{Turns: int64(len(demoTurns)), Reads: int64(demoReads())}
	if id, ok := ts.byPath[p.Path]; ok && ts.byID[id].repoID == p.RepoID {
		res.TranscriptID, res.AlreadyImported = id, true
		return res, nil
	}
	sum := sha256.Sum256([]byte(p.RepoID + "\x00" + p.Path))
	rec := &transcriptRec{
		id: "tr_" + hex.EncodeToString(sum[:6]), repoID: p.RepoID, agent: "Claude Code", branch: "main",
		sourcePath: p.Path, keepCopy: p.KeepCopy, importedAt: a.now(),
	}
	ts.byID[rec.id] = rec
	ts.byPath[p.Path] = rec.id
	res.TranscriptID = rec.id
	return res, nil
}

func (a *Area) transcriptSummary(rec *transcriptRec) gen.TranscriptSummary {
	return gen.TranscriptSummary{
		TranscriptID: rec.id, Agent: rec.agent, StartedAt: turnTime(&demoTurns[0]), EndedAt: turnTime(&demoTurns[len(demoTurns)-1]),
		Turns: int64(len(demoTurns)), Branch: rec.branch, SessionID: rec.sessionID,
	}
}

// SessionsTranscripts implements gen.ShellHandlers.
func (h *handlers) SessionsTranscripts(_ context.Context, _ *gen.Principal, p *gen.SessionsTranscriptsParams) (*gen.SessionsTranscriptsResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	var recs []*transcriptRec
	for _, rec := range a.transcriptsState().byID {
		if rec.repoID == p.RepoID {
			recs = append(recs, rec)
		}
	}
	// Every demo transcript has the same turns, so newest start ties: the latest import comes first.
	slices.SortFunc(recs, func(x, y *transcriptRec) int {
		if c := y.importedAt.Compare(x.importedAt); c != 0 {
			return c
		}
		return cmp.Compare(x.id, y.id)
	})
	res := &gen.SessionsTranscriptsResult{Transcripts: []gen.TranscriptSummary{}, Meta: a.meta(p.RepoID)}
	for _, rec := range recs {
		res.Transcripts = append(res.Transcripts, a.transcriptSummary(rec))
	}
	return res, nil
}

func (a *Area) transcript(id string) (*transcriptRec, error) {
	rec, ok := a.transcriptsState().byID[id]
	if !ok {
		return nil, notFound("transcript", id)
	}
	if _, err := a.readable(rec.repoID); err != nil {
		return nil, err
	}
	return rec, nil
}

// docAt is the document at path in repo with the commit of the version the agent saw at time at, the commit now,
// and whether it changed since. The demo world knows a document's first and latest commit, which is enough for the
// fixture (the firmware inventory changed once, after the session).
func (a *Area) docAt(repoID, path string, at time.Time) (d *world.Doc, rev, cur string, outOfDate bool) {
	for i := range a.w.Docs {
		if x := &a.w.Docs[i]; x.RepoID == repoID && x.Path == path {
			d = x
			break
		}
	}
	if d == nil {
		return nil, "", "", false
	}
	cur = d.LastChange.Commit
	switch {
	case !d.LastChange.At.After(at):
		rev = d.LastChange.Commit
	case !d.CreatedBy.At.After(at):
		rev = d.CreatedBy.Commit
	}
	return d, rev, cur, rev != "" && rev != cur
}

// SessionsReview implements gen.ShellHandlers.
func (h *handlers) SessionsReview(_ context.Context, _ *gen.Principal, p *gen.SessionsReviewParams) (*gen.SessionsReviewResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, err := a.transcript(p.TranscriptID)
	if err != nil {
		return nil, err
	}
	sum := a.transcriptSummary(rec)
	res := &gen.SessionsReviewResult{
		Header: gen.TranscriptHeader{
			TranscriptID: rec.id, RepoID: rec.repoID, Agent: rec.agent, SessionID: rec.sessionID, Branch: rec.branch,
			StartedAt: sum.StartedAt, EndedAt: sum.EndedAt, Turns: sum.Turns, Adapter: adapterName, SourcePath: rec.sourcePath,
			KeptCopy: rec.keepCopy, ReadsKnown: demoReads() > 0,
		},
		Turns: []gen.TranscriptTurn{}, ContextAt: []gen.TranscriptContextAt{}, Meta: a.meta(rec.repoID),
	}
	read := map[string]bool{}
	tokens := 0
	for i := range demoTurns {
		t := &demoTurns[i]
		n := int64(i + 1)
		text := t.text
		if t.result != "" {
			text = demoReadText[t.result]
		}
		turn := gen.TranscriptTurn{N: n, Role: t.role, At: turnTime(t), Tools: []gen.TranscriptToolCall{}}
		turn.Text, turn.Truncated = clip(text, turnTextMax)
		if t.tool != "" {
			_, rev, cur, ood := a.docAt(rec.repoID, t.path, turnTime(t))
			turn.Tools = append(turn.Tools, gen.TranscriptToolCall{
				Name: t.tool, Path: t.path, LineStart: int64(t.from), LineEnd: int64(t.to), Rev: rev, CurrentRev: cur, OutOfDate: ood,
			})
			if t.tool == "Read" {
				read[t.path] = true
				tokens += len(demoReadText[readKey(t)]) / 4
				res.ContextAt = append(res.ContextAt, gen.TranscriptContextAt{Turn: n, DocsRead: int64(len(read)), ApproxTokens: int64(tokens)})
			}
		}
		res.Turns = append(res.Turns, turn)
	}
	return res, nil
}

func readKey(t *demoTurn) string {
	return t.path + ":" + itoa(t.from) + "-" + itoa(t.to)
}

func itoa(n int) string { return strconv.Itoa(n) }

var wordRe = regexp.MustCompile(`[a-z0-9]{2,}`)

func words(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range wordRe.FindAllString(strings.ToLower(s), -1) {
		out[w] = true
	}
	return out
}

func jaccard(x, y map[string]bool) float64 {
	if len(x) == 0 || len(y) == 0 {
		return 0
	}
	in := 0
	for w := range x {
		if y[w] {
			in++
		}
	}
	return float64(in) / float64(len(x)+len(y)-in)
}

// readLine is one line the agent read, with where it entered the session.
type readLine struct {
	path string
	line int
	text string
	turn int64
	at   time.Time
}

// readLinesBefore is every line the agent read before turn n (first read wins).
func readLinesBefore(n int64) []readLine {
	var out []readLine
	seen := map[string]bool{}
	for i := 0; i < int(n)-1 && i < len(demoTurns); i++ {
		t := &demoTurns[i]
		if t.tool != "Read" {
			continue
		}
		for j, l := range strings.Split(demoReadText[readKey(t)], "\n") {
			key := t.path + ":" + itoa(t.from+j)
			if strings.TrimSpace(l) == "" || seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, readLine{path: t.path, line: t.from + j, text: l, turn: int64(i + 1), at: turnTime(t)})
		}
	}
	return out
}

func hedged(line string) bool {
	l := strings.ToLower(line)
	return strings.Contains(l, "[inferred]") || strings.Contains(l, "nearest relative") || strings.Contains(l, "probably")
}

func strengthRank(s gen.PremiseStrength) int {
	switch s {
	case gen.PremiseStrengthInferred:
		return 0
	case gen.PremiseStrengthHedged:
		return 1
	}
	return 2
}

// SessionsWhy implements gen.ShellHandlers. The turns that say S12X get the designed trace of the fixture (APP_DESIGN
// 4.5.22's worked example); any other assistant turn is traced by matching its sentences to the lines read before it.
func (h *handlers) SessionsWhy(_ context.Context, _ *gen.Principal, p *gen.SessionsWhyParams) (*gen.SessionsWhyResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	rec, err := a.transcript(p.TranscriptID)
	if err != nil {
		return nil, err
	}
	if p.Turn < 1 || int(p.Turn) > len(demoTurns) {
		return nil, notFound("turn", itoa(int(p.Turn)))
	}
	t := &demoTurns[p.Turn-1]
	if t.role != "assistant" {
		return nil, sessionsError(gen.PlumbCodeInvalidParams, "error.sessions.not_assistant_turn",
			"Choose something the agent said: this turn is the person's or a tool's.")
	}
	text := t.text
	if p.Sentence != "" {
		text = p.Sentence
	}
	res := &gen.SessionsWhyResult{Premises: []gen.BeliefPremise{}, NeverRead: []gen.NeverReadDoc{}, Fault: gen.SessionFaultNone,
		Fixes: []gen.CorrectionFix{}, Meta: a.meta(rec.repoID)}
	lines := readLinesBefore(p.Turn)
	if strings.Contains(text, "S12X") {
		a.binnacleTrace(rec, p.Turn, lines, res)
	} else {
		a.matchTrace(rec, p.Turn, text, lines, res)
	}
	slices.SortStableFunc(res.Premises, func(x, y gen.BeliefPremise) int { return strengthRank(x.Strength) - strengthRank(y.Strength) })
	return res, nil
}

func (a *Area) premiseSource(rec *transcriptRec, l readLine) *gen.PremiseSource {
	d, rev, cur, ood := a.docAt(rec.repoID, l.path, l.at)
	src := &gen.PremiseSource{Path: l.path, LineStart: int64(l.line), LineEnd: int64(l.line), Rev: rev, CurrentRev: cur, OutOfDate: ood}
	src.Quote, _ = clip(l.text, quoteTextMax)
	if d != nil {
		src.DocUID = d.ID
	}
	return src
}

// matchTrace traces an ordinary turn: each sentence is matched to the line read before it that shares most words.
func (a *Area) matchTrace(rec *transcriptRec, turn int64, text string, lines []readLine, res *gen.SessionsWhyResult) {
	for s := range strings.SplitSeq(text, ". ") {
		s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(s), "."))
		if s == "" {
			continue
		}
		ws := words(s)
		best, score := -1, 0.0
		for i := range lines {
			if j := jaccard(ws, words(lines[i].text)); j > score {
				best, score = i, j
			}
		}
		if best < 0 || score < 0.25 {
			// Nothing read says it: it entered the session in this turn.
			res.Premises = append(res.Premises, gen.BeliefPremise{Text: s, Strength: gen.PremiseStrengthInferred, Basis: "none found", EnteredTurn: turn})
			continue
		}
		l := lines[best]
		bp := gen.BeliefPremise{Text: s, Strength: gen.PremiseStrengthStated, Basis: "paraphrase", EnteredTurn: l.turn, Source: a.premiseSource(rec, l)}
		if score >= 0.8 {
			bp.Basis = "quote"
		}
		if hedged(l.text) {
			bp.Strength = gen.PremiseStrengthHedged
			res.Fault = gen.SessionFaultMisread
			res.Fixes = append(res.Fixes, gen.CorrectionFix{
				Action: gen.CorrectionActionUpdateDoc, Path: l.path,
				Text: "Say plainly in " + l.path + " that \"" + strings.TrimSpace(l.text) + "\" is not confirmed.",
				Why:  "turn " + itoa(int(l.turn)) + " read it hedged; the agent repeated it as fact",
			})
		}
		res.Premises = append(res.Premises, bp)
	}
	// A short unsourced sentence ("Moving on.") is narration, not a premise.
	res.Premises = slices.DeleteFunc(res.Premises, func(bp gen.BeliefPremise) bool { return bp.Source == nil && len(words(bp.Text)) < 4 })
}

// binnacleTrace is the fixture's worked example: "our binnacle is S12X" entered hedged from the firmware inventory
// (which has changed since), the agent's own summary restated it without the hedge, and FOCUS.md, never read, says
// the binnacle's chip is unknown.
func (a *Area) binnacleTrace(rec *transcriptRec, turn int64, lines []readLine, res *gen.SessionsWhyResult) {
	const inv = "reports/FIRMWARE_INVENTORY.md"
	var firstSaid int64
	for i := range demoTurns {
		if demoTurns[i].role == "assistant" && strings.Contains(demoTurns[i].text, "S12X") {
			firstSaid = int64(i + 1)
			break
		}
	}
	for _, l := range lines {
		if l.path != inv || !strings.Contains(l.text, "[INFERRED]") {
			continue
		}
		text := "The uxdbwabr image is our binnacle's image"
		if strings.Contains(l.text, "S12X") {
			text = "Our binnacle is S12X"
		}
		res.Premises = append(res.Premises, gen.BeliefPremise{
			Text: text, Strength: gen.PremiseStrengthHedged, Basis: "quote", EnteredTurn: l.turn, Source: a.premiseSource(rec, l),
		})
	}
	if turn > firstSaid {
		res.Premises = append(res.Premises, gen.BeliefPremise{
			Text:     "Our helm is S12X, as the agent's own summary at turn " + itoa(int(firstSaid)) + " put it, without the source's \"inferred\"",
			Strength: gen.PremiseStrengthInferred, Basis: "earlier turn", EnteredTurn: firstSaid,
		})
	}
	focus := "FOCUS.md"
	nr := gen.NeverReadDoc{Path: focus, Title: "Focus", Why: "Line 7 says \"UNKNOWN: binnacle MCU\": nobody knows which chip the binnacle has."}
	for i := range a.w.Docs {
		if d := &a.w.Docs[i]; d.RepoID == rec.repoID && d.Path == focus {
			nr.DocUID, nr.Title = d.ID, d.Title
		}
	}
	res.NeverRead = append(res.NeverRead, nr)
	res.Fault = gen.SessionFaultProxyInference
	why := "turn " + itoa(int(firstSaid)) + " stated it as fact"
	if len(res.Premises) > 0 && res.Premises[0].Source != nil {
		why = "turn " + itoa(int(res.Premises[0].EnteredTurn)) + " read it marked [INFERRED]; " + why
	}
	invUID := ""
	for i := range a.w.Docs {
		if d := &a.w.Docs[i]; d.RepoID == rec.repoID && d.Path == inv {
			invUID = d.ID
		}
	}
	res.Fixes = append(res.Fixes,
		gen.CorrectionFix{
			Action: gen.CorrectionActionUpdateDoc, Path: inv, DocUID: invUID,
			Text: "Add under \"Which image is nearest to our binnacle\": \"Status: the binnacle's chip is UNKNOWN. S12X is a guess from the nearest relative; do not flash on it.\"",
			Why:  why,
		},
		gen.CorrectionFix{
			Action: gen.CorrectionActionUpdateDoc, Path: inv, DocUID: invUID,
			Text: "Link FOCUS.md from that section, so whoever reads the inventory also sees the binnacle's chip is unknown.",
			Why:  "the agent read this document but never opened FOCUS.md",
		},
		gen.CorrectionFix{
			Action: gen.CorrectionActionAddKnownNonFact,
			Text:   "Record that \"our binnacle is S12X\" is not established, so agents stop deriving it.",
			Why:    "the agent stated it at turn " + itoa(int(firstSaid)) + " and later; no document states it as fact",
			Refutation: &gen.CorrectionRefutation{
				Subject: "our binnacle", Predicate: "is", Object: "S12X",
				CorrectStatement: "Our binnacle's chip is unknown; S12X is only inferred from its nearest relative, the uxdbwabr image.",
			},
		},
		gen.CorrectionFix{
			Action: gen.CorrectionActionAddToInstructions, Path: "CLAUDE.md",
			Text: "- Before choosing or flashing firmware, read FOCUS.md: the binnacle's chip is UNKNOWN.",
			Why:  "FOCUS.md was relevant but never read",
		},
	)
}

// SessionsDiscover implements gen.ShellHandlers.
func (h *handlers) SessionsDiscover(_ context.Context, _ *gen.Principal, p *gen.SessionsDiscoverParams) (*gen.SessionsDiscoverResult, error) {
	a := h.a
	a.mu.Lock()
	defer a.mu.Unlock()
	if _, err := a.readable(p.RepoID); err != nil {
		return nil, err
	}
	res := &gen.SessionsDiscoverResult{Files: []gen.DiscoveredTranscript{}, Meta: a.meta(p.RepoID)}
	for _, v := range a.settingsView(cs.ScopeRepo, p.RepoID).Values {
		if v.Key == cs.AgentsDiscoverTranscripts {
			res.Enabled, _ = v.Value.(bool)
		}
	}
	if !res.Enabled {
		return res, nil
	}
	ts := a.transcriptsState()
	for i := range a.w.Sessions {
		se := &a.w.Sessions[i]
		if se.RepoID != p.RepoID || se.TranscriptPath == "" {
			continue
		}
		for _, f := range []struct {
			path string
			at   time.Time
			size int64
		}{
			{demoClaudeProjects + demoTranscriptSessionID + ".jsonl", se.End.UTC(), demoTranscriptBytes},
			{demoOlderSessionFile, se.Start.Add(-72 * time.Hour).UTC(), 18432},
		} {
			id, imported := ts.byPath[f.path]
			imported = imported && ts.byID[id].repoID == p.RepoID
			res.Files = append(res.Files, gen.DiscoveredTranscript{Path: f.path, ModifiedAt: f.at, Size: f.size, Imported: imported})
		}
	}
	slices.SortFunc(res.Files, func(x, y gen.DiscoveredTranscript) int { return y.ModifiedAt.Compare(x.ModifiedAt) })
	return res, nil
}
