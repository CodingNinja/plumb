package sessionreview

import (
	"context"
	"strconv"
	"time"
	"unicode/utf8"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store/records/activity"
	"plumb.app/backend/internal/transcripts"
)

// sessions.review and sessions.why (sr-02).
func init() {
	contributions = append(contributions, op(gen.MethodSessionsReview, reviewOp), op(gen.MethodSessionsWhy, whyOp))
}

// turnTextMax bounds a turn's text in a review (the catalogue: at most 2 KB).
const turnTextMax = 2048

func errTranscriptNotFound(id string) error {
	return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found.transcript",
		"Plumb can't find that session. It may have been removed: import the session file again.", false,
		map[string]string{"transcript_id": id})
}

func errTurnNotFound(n int64) error {
	return gen.NewApplicationError(gen.PlumbCodeNotFound, "error.not_found.turn",
		"That turn isn't in this session. Choose a turn from the timeline.", false,
		map[string]string{"turn": strconv.FormatInt(n, 10)})
}

func errNotAssistantTurn() error {
	return gen.NewApplicationError(gen.PlumbCodeInvalidParams, "error.sessions.not_assistant_turn",
		"Choose something the agent said: this turn is the person's or a tool's.", false, nil)
}

// transcriptEnv finds the repository of a stored transcript and its Env. An unknown id, or a runtime that keeps no
// transcripts, is not found.
func transcriptEnv(ctx context.Context, call *kit.Call, id string) (*Env, kit.Repo, error) {
	h, ok := kit.As[Host](call.Runtime)
	if !ok || h.TranscriptLog() == nil {
		return nil, nil, errTranscriptNotFound(id)
	}
	s, found, err := h.TranscriptLog().Transcript(ctx, id)
	if err != nil {
		return nil, nil, err
	}
	if !found {
		return nil, nil, errTranscriptNotFound(id)
	}
	e, _, ok, err := env(ctx, call, s.RepoID)
	if err != nil {
		return nil, nil, err
	}
	if !ok {
		return nil, nil, errTranscriptNotFound(id)
	}
	r, err := call.Runtime.Repo(ctx, s.RepoID)
	if err != nil {
		return nil, nil, err
	}
	return e, r, nil
}

func reviewOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SessionsReviewParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	e, _, err := transcriptEnv(ctx, call, p.TranscriptID)
	if err != nil {
		return nil, err
	}
	return Review(ctx, e, p.TranscriptID)
}

func whyOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.SessionsWhyParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	e, r, err := transcriptEnv(ctx, call, p.TranscriptID)
	if err != nil {
		return nil, err
	}
	return Why(ctx, e, knowledgeOf(ctx, r), &p)
}

// stored is one transcript as stored: its row, events and reads.
type stored struct {
	sum    activity.TranscriptSummary
	events []activity.TranscriptEvent
	reads  []activity.ContextRead
}

func load(ctx context.Context, env *Env, id string) (*stored, error) {
	s, ok, err := env.Log.Transcript(ctx, id)
	if err != nil {
		return nil, err
	}
	if !ok || s.RepoID != env.RepoID {
		return nil, errTranscriptNotFound(id)
	}
	evs, err := env.Log.TranscriptEvents(ctx, id)
	if err != nil {
		return nil, err
	}
	reads, err := env.Log.ContextReads(ctx, id)
	if err != nil {
		return nil, err
	}
	return &stored{sum: s, events: evs, reads: reads}, nil
}

// fileNow is a file as it is at HEAD: the commit that last changed it and its blob ("" when it is gone).
type fileNow struct{ rev, blob string }

// current looks up each read file at HEAD: one ls-tree for the blobs and one log per distinct path.
func current(ctx context.Context, env *Env, reads []activity.ContextRead) map[string]fileNow {
	var paths []string
	seen := map[string]bool{}
	for i := range reads {
		if p := reads[i].Path; !seen[p] && reads[i].Resolution != transcripts.ResolutionUnknown {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	out := map[string]fileNow{}
	if len(paths) == 0 {
		return out
	}
	_, blobs, err := transcripts.Git{Dir: env.Root}.Current(ctx, paths)
	if err != nil {
		return out
	}
	g := gitReader{dir: env.Root}
	for _, p := range paths {
		out[p] = fileNow{rev: g.lastChange(ctx, p), blob: blobs[p]}
	}
	return out
}

// outOfDate is true when the file the agent read is different now (changed or gone); false when the version it
// read is unknown.
func outOfDate(r *activity.ContextRead, now map[string]fileNow) bool {
	f, ok := now[r.Path]
	return ok && r.ContentOID != "" && f.blob != r.ContentOID
}

func clipText(s string, n int) (string, bool) {
	if len(s) <= n {
		return s, false
	}
	cut := n
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut], true
}

func timeOf(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return time.UnixMilli(ms).UTC()
}

// Review is one transcript turn by turn: each read with the version the agent saw and whether the file has changed
// since, and how much the agent had read at each turn that read something (sessions.review).
func Review(ctx context.Context, env *Env, id string) (*gen.SessionsReviewResult, error) {
	st, err := load(ctx, env, id)
	if err != nil {
		return nil, err
	}
	s := &st.sum
	now := current(ctx, env, st.reads)
	type callKey struct {
		idx  int
		path string
	}
	byCall := map[callKey]*activity.ContextRead{}
	for i := range st.reads {
		byCall[callKey{st.reads[i].EventIdx, st.reads[i].Path}] = &st.reads[i]
	}
	res := &gen.SessionsReviewResult{
		Header: gen.TranscriptHeader{
			TranscriptID: s.ID, RepoID: s.RepoID, Agent: s.Agent, SessionID: s.SessionID, Branch: s.Branch,
			StartedAt: fromMS(s.StartedAt, s.ImportedAt), EndedAt: fromMS(s.EndedAt, s.ImportedAt), Turns: int64(len(st.events)),
			Adapter: s.Adapter, SourcePath: s.SourcePath, KeptCopy: s.KeptCopy, Redactions: int64(s.Redactions),
			ReadsKnown: len(st.reads) > 0,
		},
		Turns: make([]gen.TranscriptTurn, 0, len(st.events)), ContextAt: []gen.TranscriptContextAt{},
		Meta: meta(env, len(st.events)),
	}
	docs := map[string]bool{}
	tokens := 0
	for i := range st.events {
		e := &st.events[i]
		t := gen.TranscriptTurn{N: int64(e.Idx), Role: e.Role, At: timeOf(e.At), Tools: []gen.TranscriptToolCall{}}
		t.Text, t.Truncated = clipText(e.Text, turnTextMax)
		read := false
		for _, pr := range e.Paths {
			tc := gen.TranscriptToolCall{Name: e.Tool, Path: pr.Path, LineStart: int64(pr.LineStart), LineEnd: int64(pr.LineEnd)}
			if r, ok := byCall[callKey{e.Idx, pr.Path}]; ok {
				tc.Rev, tc.CurrentRev, tc.OutOfDate = r.RevisionCommitOID, now[r.Path].rev, outOfDate(r, now)
				if r.LineStart > 0 && tc.LineStart == 0 {
					tc.LineStart, tc.LineEnd = int64(r.LineStart), int64(r.LineEnd)
				}
				if !docs[r.Path] || r.TokensEst > 0 {
					read = true
				}
				docs[r.Path] = true
				tokens += r.TokensEst
			}
			t.Tools = append(t.Tools, tc)
		}
		if e.Tool != "" && len(e.Paths) == 0 {
			t.Tools = append(t.Tools, gen.TranscriptToolCall{Name: e.Tool})
		}
		if read {
			res.ContextAt = append(res.ContextAt, gen.TranscriptContextAt{Turn: int64(e.Idx), DocsRead: int64(len(docs)), ApproxTokens: int64(tokens)})
		}
		res.Turns = append(res.Turns, t)
	}
	return res, nil
}
