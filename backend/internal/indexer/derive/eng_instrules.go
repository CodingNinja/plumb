package derive

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"path"
	"slices"
	"strings"
	"time"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/engines/lifecycle"
	"plumb.app/backend/internal/markdown/directives"
	"plumb.app/backend/internal/markdown/doc"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(instrulesEngine{})
	RegisterRules(instrules.Rules)
}

const (
	instrulesAgentIntent    = "agent_instructions"
	instrulesDecisionIntent = "decision"
	instrulesSuperseded     = "superseded"
)

// instrulesEngine is the L2 instruction-rules producer (APP_DESIGN §10.8, engines/instrules): it builds the
// directives of the agent instruction files (re-extracted through Env.Extractor, origin by blame), their bad
// references (link resolutions), their text and the accepted decisions, and emits the candidates of
// instructions.dead_reference, points_to_superseded, conflict, duplicate_drift, absolute_unscoped,
// agent_written_unreviewed and stale_vs_decision. Rules compare files with each other, so it always derives the
// whole snapshot; it writes nothing but candidates.
type instrulesEngine struct{}

// Spec implements Engine.
func (instrulesEngine) Spec() engine.Spec {
	rules := []engine.RuleID{
		instrules.RuleDeadReference, instrules.RulePointsToSuperseded, instrules.RuleConflict,
		instrules.RuleDuplicateDrift, instrules.RuleAbsoluteUnscoped, instrules.RuleAgentWrittenUnreviewed,
		instrules.RuleStaleVsDecision, instrules.RuleNotBuiltYet,
	}
	writes := make([]engine.Column, 0, len(rules))
	for _, r := range rules {
		writes = append(writes, engine.CandidatesColumn(r))
	}
	return engine.Spec{
		Name: "instrules", Pack: engine.PackCore, Version: 5, Layer: engine.L2,
		Reads: withGoneReads(
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.lifecycle_base", "snapshot_documents.last_changed_commit_id",
			"links.target_path", "links.line", "links.raw", "links.is_external",
			"link_resolutions.status", "link_resolutions.target_doc_id", "link_resolutions.renamed_to",
			"commits.oid", "commits.committer_time", "commits.agent_kind",
			"snapshots.tip_commit_id",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.layer", "relationships.rule_id",
		),
		Writes:      writes,
		Rules:       rules,
		SharedReads: []engine.RuleID{lifecycle.RuleSupersedes},
	}
}

// instrulesBuild is the input of one run.
type instrulesBuild struct {
	ctx     context.Context
	env     *Env
	docs    []store.SnapshotDocumentRecord
	byUID   map[string]*store.SnapshotDocumentRecord
	tip     core.ObjectID
	commits map[core.ObjectID]*store.StoredCommit
	// history is what the run's one history walk says is gone (gone.go).
	history *integrity.Tree
	// decisionBlames counts the decision documents blamed for a missing decided date (at most MaxDecisionBlames).
	decisionBlames int
}

// Run implements Engine.
func (instrulesEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: instrules is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Index == nil || env.Graph == nil ||
		env.Extractor == nil || env.Candidates == nil {
		return fmt.Errorf("%w: instrules needs the Documents, Contents, Links, Index, Graph, Extractor and Candidates", ErrInput)
	}
	b := &instrulesBuild{ctx: ctx, env: env, byUID: map[string]*store.SnapshotDocumentRecord{}, commits: map[core.ObjectID]*store.StoredCommit{}}
	var err error
	if b.docs, err = pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	}); err != nil {
		return fmt.Errorf("instrules: documents: %w", err)
	}
	for i := range b.docs {
		b.byUID[b.docs[i].Doc.String()] = &b.docs[i]
	}
	if b.history, err = goneHistory(ctx, env); err != nil {
		return fmt.Errorf("instrules: %w", err)
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return fmt.Errorf("instrules: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == env.Key {
			b.tip = snaps[i].Tip
		}
	}
	var in instrules.Input
	successors, err := b.successors()
	if err != nil {
		return err
	}
	for i := range b.docs {
		d := &b.docs[i]
		switch d.Intent {
		case instrulesAgentIntent:
			if err := b.agentFile(d, successors, &in); err != nil {
				return err
			}
		case instrulesDecisionIntent:
			if err := b.decisions(d, &in); err != nil {
				return err
			}
		}
	}
	cands, st, err := instrules.Evaluate(in)
	if err != nil {
		return err
	}
	if st.SkippedConflicts+st.SkippedLines > 0 || st.Capped {
		env.Logger.DebugContext(ctx, "instrules: bounded", "skipped_conflicts", st.SkippedConflicts,
			"skipped_lines", st.SkippedLines, "capped", st.Capped)
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("instrules: emit: %w", err)
		}
	}
	return nil
}

// successors maps a superseded document uid to the path of the document that supersedes it (the supersedes@1 edges
// point from the newer to the older).
func (b *instrulesBuild) successors() (map[string]string, error) {
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return b.env.Graph.Edges(b.ctx, b.env.Key, store.EdgeFilter{
			Types: []engine.EdgeType{engine.EdgeSupersedes}, Layers: []engine.Layer{engine.L1},
			Rules: []string{lifecycle.RuleSupersedes.String()},
		}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("instrules: supersedes edges: %w", err)
	}
	out := map[string]string{}
	for i := range edges {
		e := &edges[i].Edge
		if src := b.byUID[e.Src.ID]; src != nil {
			if cur, ok := out[e.Dst.ID]; !ok || src.Path.String() < cur {
				out[e.Dst.ID] = src.Path.String()
			}
		}
	}
	return out, nil
}

// agentScope returns the scope glob of an instruction file: the directory of a nested CLAUDE.md, AGENTS.md or
// GEMINI.md, and the whole repository for every other convention (root files, .cursor/rules, .github).
func agentScope(p string) string {
	dir := path.Dir(p)
	if dir == "." || strings.HasPrefix(p, ".") {
		return ""
	}
	switch strings.ToLower(path.Base(p)) {
	case "claude.md", "claude.local.md", "agents.md", "gemini.md":
		return dir + "/**"
	}
	return ""
}

func (b *instrulesBuild) commit(oid core.ObjectID) (*store.StoredCommit, error) {
	if oid.IsZero() {
		return nil, nil
	}
	if c, ok := b.commits[oid]; ok {
		return c, nil
	}
	c, err := b.env.Index.Commit(b.ctx, oid)
	switch {
	case errors.Is(err, store.ErrNotFound):
		b.commits[oid] = nil
		return nil, nil
	case err != nil:
		return nil, fmt.Errorf("instrules: commit %s: %w", oid, err)
	}
	b.commits[oid] = &c
	return &c, nil
}

// blame returns the commit that last wrote each line of the file (index = line - 1), or nil without a blamer, a
// tip or a readable blame.
func (b *instrulesBuild) blame(p core.RepoPath) []core.ObjectID {
	if b.env.Blamer == nil || b.tip.IsZero() {
		return nil
	}
	var out []core.ObjectID
	for l, err := range b.env.Blamer.Blame(b.ctx, b.tip, p, repo.LineRange{}) {
		if err != nil {
			b.env.Logger.DebugContext(b.ctx, "instrules: blame unavailable", "path", p.String(), "err", err)
			return nil
		}
		for len(out) < l.Line {
			out = append(out, core.ObjectID{})
		}
		out[l.Line-1] = l.Commit
	}
	return out
}

func (b *instrulesBuild) agentFile(d *store.SnapshotDocumentRecord, successors map[string]string, in *instrules.Input) error {
	out, avail, err := docOutput(b.ctx, b.env, d)
	if err != nil {
		return fmt.Errorf("instrules: %s: extract: %w", d.Path, err)
	}
	if avail != repo.Present {
		return nil
	}
	uid, p := d.Doc.String(), d.Path.String()
	if raw, avail, err := docRead(b.ctx, b.env, d); err == nil && avail == repo.Present {
		in.Files = append(in.Files, instrules.File{
			Doc: uid, Path: p, ContentOID: d.Content.String(),
			Lines: strings.Split(string(bytes.TrimRight(raw, "\n")), "\n"),
		})
	}
	var blamed []core.ObjectID
	if len(out.Directives) > 0 {
		blamed = b.blame(d.Path)
	}
	fileTime, err := b.commitTime(d.LastChanged)
	if err != nil {
		return err
	}
	for i := range out.Directives {
		dir := &out.Directives[i]
		x := instrules.Directive{
			Doc: uid, Path: p, ContentOID: d.Content.String(), Line: dir.Range.StartLine,
			Key: directives.Key(d.Doc, dir.Text), Text: dir.Text, Modality: string(dir.Modality), Subject: dir.Subject,
			Tokens: tokens(dir.SubjectTokens), ScopeGlob: agentScope(p), IsAbsolute: dir.IsAbsolute,
			Origin: instrules.OriginUnknown, Time: fileTime,
		}
		if x.Line >= 1 && x.Line <= len(blamed) && !blamed[x.Line-1].IsZero() {
			c, err := b.commit(blamed[x.Line-1])
			if err != nil {
				return err
			}
			if c != nil {
				x.Origin, x.OriginCommit, x.Time = instrules.OriginHuman, c.Commit.OID.String(), c.Commit.CommittedAt
				if c.Commit.AgentKind != "" {
					x.Origin = instrules.OriginAgent
				}
			}
		}
		in.Directives = append(in.Directives, x)
	}
	return b.refs(d, successors, in)
}

// newestLineTime is the newest commit time among the blamed lines start..end (1-based, at most maxBlameLines lines),
// or zero when none is known.
func (b *instrulesBuild) newestLineTime(blamed []core.ObjectID, start, end int) time.Time {
	var newest time.Time
	start = max(start, 1)
	end = min(max(start, end), start+maxBlameLines-1, len(blamed))
	for l := start; l <= end; l++ {
		if blamed[l-1].IsZero() {
			continue
		}
		if t, err := b.commitTime(blamed[l-1]); err == nil && t.After(newest) {
			newest = t
		}
	}
	return newest
}

func (b *instrulesBuild) commitTime(oid core.ObjectID) (time.Time, error) {
	c, err := b.commit(oid)
	if err != nil || c == nil {
		return time.Time{}, err
	}
	return c.Commit.CommittedAt, nil
}

func tokens(ts []doc.SubjectToken) []instrules.Token {
	out := make([]instrules.Token, 0, len(ts))
	for _, t := range ts {
		out = append(out, instrules.Token{Kind: string(t.Kind), Value: t.Value, Category: directives.Category(t)})
	}
	return out
}

// refs adds the missing and superseded references of one agent file from its link resolutions.
func (b *instrulesBuild) refs(d *store.SnapshotDocumentRecord, successors map[string]string, in *instrules.Input) error {
	links, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return b.env.Contents.Links(b.ctx, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("instrules: %s: links: %w", d.Path, err)
	}
	if len(links) == 0 {
		return nil
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return b.env.Links.ResolutionsFor(b.ctx, b.env.Key, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("instrules: %s: resolutions: %w", d.Path, err)
	}
	byOrd := make(map[int]*store.LinkRecord, len(links))
	for i := range links {
		byOrd[links[i].Key.Ordinal] = &links[i]
	}
	for i := range res {
		l := byOrd[res[i].Link.Ordinal]
		if l == nil || l.IsExternal {
			continue
		}
		ref := instrules.Ref{
			Doc: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Line: l.Line,
			Target: cmpOr(strings.TrimPrefix(l.TargetPath, "/"), l.Raw), Excerpt: l.Raw,
		}
		switch res[i].Status {
		case store.LinkMissingFile:
			ref.Kind, ref.RenamedTo = instrules.RefMissing, res[i].RenamedTo.String()
			// Deleted, not Gone: a bare `PLAN.md` that history deleted is exactly what dead_reference is for. History's
			// rename target is not copied into RenamedTo, which would skip the sentence checks of claimMissing.
			gl := goneLink(l, &res[i])
			if b.history.KeptOutOfGit(cmpOr(gl.TargetFile, gl.Written)) {
				// In the working copy, or covered by an ignore rule: a file each copy keeps for itself is neither a
				// dead reference nor something "not built yet".
				continue
			}
			_, ref.Gone = integrity.Deleted(&gl, b.history)
		case store.LinkOK:
			t := b.byUID[res[i].TargetDoc.String()]
			if t == nil || t.LifecycleBase != instrulesSuperseded {
				continue
			}
			ref.Kind, ref.Target, ref.Successor = instrules.RefSuperseded, t.Path.String(), successors[t.Doc.String()]
		default:
			continue
		}
		in.Refs = append(in.Refs, ref)
	}
	return nil
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// decisions adds the accepted decisions of one decision document (ADRs) that name the members they chose. Agent
// and AI registrations never count (agents cannot change truth); the ledger's accepted registrations are the
// decisions engine's (m5-17) and join through its stores later.
func (b *instrulesBuild) decisions(d *store.SnapshotDocumentRecord, in *instrules.Input) error {
	out, avail, err := docOutput(b.ctx, b.env, d)
	if err != nil {
		return fmt.Errorf("instrules: %s: extract: %w", d.Path, err)
	}
	if avail != repo.Present {
		return nil
	}
	var blamed []core.ObjectID
	blamedDone := false
	for i := range out.Decisions {
		dec := &out.Decisions[i]
		if dec.Status != adapter.DecisionAccepted ||
			dec.SourceKind == adapter.DecisionFromAgent || dec.SourceKind == adapter.DecisionFromAIExtracted {
			continue
		}
		decided := dec.DecidedAt
		if decided.IsZero() {
			// An ADR without a date line was decided when its lines were last written (blame), as the decisions
			// engine dates it.
			if !blamedDone && b.decisionBlames < MaxDecisionBlames {
				blamedDone = true
				b.decisionBlames++
				blamed = b.blame(d.Path)
			}
			decided = b.newestLineTime(blamed, dec.SourceRange.StartLine, dec.SourceRange.EndLine)
		}
		if decided.IsZero() {
			continue
		}
		var chosen []instrules.Token
		for _, o := range dec.Options {
			if o.Outcome == adapter.OptionChosen {
				ts := tokens(o.SubjectTokens)
				if len(ts) == 0 {
					ts = titleTokens(o.Title)
				}
				chosen = append(chosen, ts...)
			}
		}
		if len(chosen) == 0 {
			continue
		}
		slices.SortFunc(chosen, func(x, y instrules.Token) int { return strings.Compare(x.Value, y.Value) })
		in.Decisions = append(in.Decisions, instrules.Decision{
			Key: dec.Key, Path: d.Path.String(), Line: dec.SourceRange.StartLine, DecidedAt: decided,
			Title: dec.Title, Chosen: chosen,
		})
	}
	return nil
}

// titleTokens finds the lexicon members an option title names ("Postgres", "One SQLite file per fleet") when the
// adapter gave the option no subject tokens (the ADR adapter leaves them empty): each word is looked up as a
// package manager and as a framework or database by its canonical spelling.
func titleTokens(title string) []instrules.Token {
	var out []instrules.Token
	seen := map[string]bool{}
	for w := range strings.FieldsFuncSeq(title, func(r rune) bool {
		return !(r == '.' || r == '-' || r >= '0' && r <= '9' || r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z')
	}) {
		w = strings.TrimRight(w, ".")
		for _, k := range []doc.SubjectTokenKind{doc.SubjectPackageManager, doc.SubjectFramework} {
			t := doc.SubjectToken{Kind: k, Value: w}
			if c := directives.Category(t); c != "" && !seen[w] {
				seen[w] = true
				out = append(out, instrules.Token{Kind: string(k), Value: w, Category: c})
			}
		}
	}
	return out
}
