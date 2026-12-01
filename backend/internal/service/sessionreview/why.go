package sessionreview

import (
	"context"
	"os"
	"path"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/beliefs"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	"plumb.app/backend/internal/store/records/activity"
	recindex "plumb.app/backend/internal/store/records/index"
	"plumb.app/backend/internal/transcripts"
)

// maxCandidates bounds the documents the never-read search reads.
const maxCandidates = 20

// Knowledge is what the repository's index offers the belief trace. Without it (a repository not indexed yet) the
// search falls back to a whole-word git grep over the documents of the session's commit, and documents have no uid.
type Knowledge interface {
	// Search is the knowledge search (FTS): the paths of documents holding any of terms, best first.
	Search(ctx context.Context, terms []string, limit int) ([]string, error)
	// DocUID is the document Plumb indexes at path ("" when none).
	DocUID(ctx context.Context, path string) string
}

// indexFiler is what a repository offers to open stores over its index database (the daemon's RepoRuntime).
type indexFiler interface{ IndexFile() *files.IndexFile }

type indexKnowledge struct {
	search store.SearchIndex
	docs   store.DocumentReader
	key    store.SnapshotKey
}

// knowledgeOf is the repository's index as Knowledge; nil when it has none.
func knowledgeOf(ctx context.Context, r kit.Repo) Knowledge {
	if r == nil {
		return nil
	}
	f, ok := kit.As[indexFiler](r)
	if !ok {
		return nil
	}
	s, err := recindex.NewSearch(f.IndexFile().DB())
	if err != nil {
		return nil
	}
	snap, err := kit.ResolveScope(ctx, r, gen.Scope{RepoID: r.ID().String(), Kind: gen.ScopeKindDefault})
	if err != nil {
		return nil
	}
	return &indexKnowledge{search: s, docs: r.Readers().Documents, key: snap.Key}
}

func (k *indexKnowledge) Search(ctx context.Context, terms []string, limit int) ([]string, error) {
	hits, err := k.search.Search(ctx, store.SearchQuery{Text: strings.Join(terms, " "), AnyWords: true, Limit: limit * 2})
	if err != nil {
		return nil, err
	}
	var out []string
	seen := map[string]bool{}
	for i := range hits {
		if p := hits[i].Path; p != "" && !seen[p] && len(out) < limit {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out, nil
}

func (k *indexKnowledge) DocUID(ctx context.Context, p string) string {
	rp, err := core.ParseRepoPath(p)
	if err != nil || k.docs == nil {
		return ""
	}
	rec, err := k.docs.DocumentAt(ctx, k.key, rp)
	if err != nil {
		return ""
	}
	return rec.Doc.String()
}

// Why is the belief trace of one agent turn (sessions.why): the premises it relied on and where each entered the
// session, relevant documents it never read, the fault class and a copy-only plan. It changes nothing.
func Why(ctx context.Context, env *Env, kb Knowledge, p *gen.SessionsWhyParams) (*gen.SessionsWhyResult, error) {
	st, err := load(ctx, env, p.TranscriptID)
	if err != nil {
		return nil, err
	}
	var turn *activity.TranscriptEvent
	for i := range st.events {
		if int64(st.events[i].Idx) == p.Turn {
			turn = &st.events[i]
		}
	}
	if turn == nil {
		return nil, errTurnNotFound(p.Turn)
	}
	if turn.Role != transcripts.RoleAssistant || turn.Type != transcripts.TypeMessage || strings.TrimSpace(turn.Text) == "" {
		return nil, errNotAssistantTurn()
	}
	text := turn.Text
	if strings.TrimSpace(p.Sentence) != "" {
		text = p.Sentence
	}
	uid := func(string) string { return "" }
	if kb != nil {
		uids := map[string]string{}
		uid = func(path string) string {
			if v, ok := uids[path]; ok {
				return v
			}
			uids[path] = kb.DocUID(ctx, path)
			return uids[path]
		}
	}
	g := gitReader{dir: env.Root}
	in := &beliefs.Input{
		Turn: turn.Idx, Text: text, Reads: readsBefore(ctx, env, st, turn.Idx, uid),
		Instructions: instructionsFile(env.Root),
	}
	for i := range st.events {
		if e := &st.events[i]; e.Idx < turn.Idx && e.Role == transcripts.RoleAssistant && e.Type == transcripts.TypeMessage && e.Text != "" {
			in.Earlier = append(in.Earlier, beliefs.Said{Turn: e.Idx, Text: e.Text})
		}
	}
	at := timeOf(st.sum.EndedAt)
	if at.IsZero() {
		at = timeOf(st.sum.StartedAt)
	}
	in.Candidates = candidates(ctx, g, kb, g.commitAt(ctx, st.sum.Branch, at), beliefs.SearchTerms(text), uid)
	return toWire(new(beliefs.Trace(in)), meta(env, len(st.events))), nil
}

// readsBefore are the reads of the turns before turn, each with the text the tool answered (the tool result after
// the call), else the lines of the blob the agent saw.
func readsBefore(ctx context.Context, env *Env, st *stored, turn int, uid func(string) string) []beliefs.Read {
	results := resultTexts(st.events)
	now := current(ctx, env, st.reads)
	g := gitReader{dir: env.Root}
	currentLines := map[string][]string{}
	var out []beliefs.Read
	for i := range st.reads {
		r := &st.reads[i]
		if r.EventIdx >= turn {
			break
		}
		start := max(r.LineStart, 1)
		var ls []string
		if t, ok := results[r.EventIdx]; ok && strings.TrimSpace(t) != "" {
			ls = lines([]byte(t))
		} else if blob, ok := g.object(ctx, r.ContentOID); ok {
			end := len(blob)
			if r.LineEnd > 0 {
				end = min(r.LineEnd, end)
			}
			if start-1 < end {
				ls = blob[start-1 : end]
			}
		}
		br := beliefs.Read{
			Turn: r.EventIdx, Path: r.Path, DocUID: uid(r.Path), LineStart: start, Lines: ls,
			Rev: r.RevisionCommitOID, CurrentRev: now[r.Path].rev, ChangedSince: outOfDate(r, now),
		}
		if br.ChangedSince {
			cl, ok := currentLines[r.Path]
			if !ok {
				cl, _ = g.object(ctx, "HEAD:"+r.Path)
				currentLines[r.Path] = cl
			}
			br.Current = cl
		}
		out = append(out, br)
	}
	return out
}

// resultTexts pairs each tool call with its tool result: by tool-use id when the stored events carry it, so an
// unanswered call or results out of order cannot hand a Read another call's text. Events imported before the id was
// kept have none; those pair first-in first-out (Claude Code writes results in call order).
func resultTexts(evs []activity.TranscriptEvent) map[int]string {
	out := map[int]string{}
	callByID := map[string]int{}
	var pending []int // calls without an id, oldest first
	for i := range evs {
		switch e := &evs[i]; e.Type {
		case transcripts.TypeToolCall:
			if e.ToolUseID != "" {
				callByID[e.ToolUseID] = e.Idx
			} else {
				pending = append(pending, e.Idx)
			}
		case transcripts.TypeToolResult:
			if e.ToolUseID != "" {
				if idx, ok := callByID[e.ToolUseID]; ok {
					out[idx] = e.Text
				}
			} else if len(pending) > 0 {
				out[pending[0]] = e.Text
				pending = pending[1:]
			}
		}
	}
	return out
}

// candidates are the documents the search finds for terms, as they were at the session's commit (a document that
// did not exist then is left out).
func candidates(ctx context.Context, g gitReader, kb Knowledge, commit string, terms []string, uid func(string) string) []beliefs.Candidate {
	if commit == "" || len(terms) == 0 {
		return nil
	}
	var paths []string
	if kb != nil {
		paths, _ = kb.Search(ctx, terms, maxCandidates)
	}
	if len(paths) == 0 {
		paths = g.grep(ctx, commit, terms, maxCandidates)
	}
	var out []beliefs.Candidate
	for _, p := range paths {
		ls, ok := g.object(ctx, commit+":"+p)
		if !ok {
			continue
		}
		out = append(out, beliefs.Candidate{Path: p, DocUID: uid(p), Title: titleOf(ls, p), Lines: ls})
	}
	return out
}

// titleOf is a document's first heading, else its file name.
func titleOf(ls []string, p string) string {
	for _, l := range ls {
		if t, ok := strings.CutPrefix(strings.TrimSpace(l), "# "); ok && strings.TrimSpace(t) != "" {
			return strings.TrimSpace(t)
		}
	}
	return path.Base(p)
}

// instructionsFile is the agent instruction file a fix adds a line to: CLAUDE.md, else AGENTS.md when only that
// exists.
func instructionsFile(root string) string {
	if _, err := os.Stat(filepath.Join(root, "CLAUDE.md")); err != nil {
		if _, err := os.Stat(filepath.Join(root, "AGENTS.md")); err == nil {
			return "AGENTS.md"
		}
	}
	return "CLAUDE.md"
}

func toWire(r *beliefs.Result, m gen.ResultMeta) *gen.SessionsWhyResult {
	out := &gen.SessionsWhyResult{
		Premises: []gen.BeliefPremise{}, NeverRead: []gen.NeverReadDoc{}, Fault: gen.SessionFault(r.Fault),
		Fixes: []gen.CorrectionFix{}, Meta: m,
	}
	for i := range r.Premises {
		p := &r.Premises[i]
		bp := gen.BeliefPremise{Text: p.Text, Strength: gen.PremiseStrength(p.Strength), Basis: string(p.Match), EnteredTurn: int64(p.EnteredTurn)}
		if s := p.Source; s != nil {
			bp.Source = &gen.PremiseSource{
				Path: s.Path, DocUID: s.DocUID, LineStart: int64(s.LineStart), LineEnd: int64(s.LineEnd),
				Rev: s.Rev, CurrentRev: s.CurrentRev, OutOfDate: s.OutOfDate, Quote: s.Quote,
			}
		}
		out.Premises = append(out.Premises, bp)
	}
	for i := range r.NeverRead {
		n := &r.NeverRead[i]
		out.NeverRead = append(out.NeverRead, gen.NeverReadDoc{Path: n.Path, DocUID: n.DocUID, Title: n.Title, Why: n.Why})
	}
	for _, f := range r.Fixes {
		cf := gen.CorrectionFix{Action: gen.CorrectionAction(f.Action), Path: f.Path, DocUID: f.DocUID, Text: f.Text, Why: f.Why}
		if rf := f.Refutation; rf != nil {
			cf.Refutation = &gen.CorrectionRefutation{Subject: rf.Subject, Predicate: rf.Predicate, Object: rf.Object, CorrectStatement: rf.Correct}
		}
		out.Fixes = append(out.Fixes, cf)
	}
	return out
}
