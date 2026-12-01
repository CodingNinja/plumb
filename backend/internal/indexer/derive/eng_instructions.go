package derive

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"plumb.app/backend/internal/adapters/agentinstr"
	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instructions"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() { Register(instructionsEngine{}) }

// instructionsEngine is the L1 instruction engine (APP_DESIGN §10.8, engines/instructions): it writes the directive
// rows of the dirty instruction files (with their origin from blame), the per-agent per-directory instruction
// stacks of the snapshot, and the INSTRUCTS edges the agent-instructions adapter records. Stacks and edges are
// recomputed for the whole snapshot (instruction files are few); directives only for the dirty documents.
type instructionsEngine struct{}

// Spec implements Engine.
func (instructionsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "instructions", Pack: engine.PackCore, Version: 2, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.status", "contents.byte_size",
			"links.kind", "links.raw", "links.target_path",
			"link_resolutions.status", "link_resolutions.target_doc_id", "link_resolutions.target_file_path",
			"snapshots.tip_commit_id", "commits.agent_kind", "commits.trailers", "commits.author_time",
		},
		Writes: []engine.Column{
			"directives.content_id", "directives.doc_id", "directives.directive_key", "directives.text",
			"directives.line", "directives.modality", "directives.subject", "directives.subject_tokens",
			"directives.scope_glob", "directives.agents", "directives.is_absolute", "directives.origin",
			"directives.origin_commit_oid", "directives.origin_time", "directives.rule_id",
			"instruction_stacks.snapshot_id", "instruction_stacks.agent", "instruction_stacks.directory",
			"instruction_stacks.stack", "instruction_stacks.tokens_est",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.start_line",
			"evidence.end_line", "evidence.excerpt", "evidence.detail", "evidence.layer", "evidence.rule_id",
		},
		Rules: []engine.RuleID{instructions.RuleStack},
	}
}

// instrFile is one instruction file of the snapshot with what the adapter extracted from it.
type instrFile struct {
	rec *store.SnapshotDocumentRecord
	out adapter.Output
}

// Run implements Engine.
func (instructionsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Graph == nil || env.Extractor == nil ||
		env.IndexDB == nil {
		return fmt.Errorf("%w: instructions needs the Documents, Contents, Links, Graph stores, the Extractor and the index database", ErrInput)
	}
	conv, err := agentinstr.Load()
	if err != nil {
		return err
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("instructions: documents: %w", err)
	}
	byPath := make(map[string]*store.SnapshotDocumentRecord, len(docs))
	for i := range docs {
		byPath[docs[i].Path.String()] = &docs[i]
	}
	var instr []instrFile
	for i := range docs {
		d := &docs[i]
		if len(conv.Discover(d.Path)) == 0 {
			continue
		}
		out, avail, err := docOutput(ctx, env, d)
		if err != nil {
			return fmt.Errorf("instructions: extract %s: %w", d.Path, err)
		}
		if avail != repo.Present {
			continue
		}
		instr = append(instr, instrFile{rec: d, out: out})
	}

	files, err := buildInstrFiles(ctx, env, conv, instr, byPath)
	if err != nil {
		return err
	}
	tools := make([]instructions.Tool, len(conv.Tools))
	for i, t := range conv.Tools {
		tools[i] = instructions.Tool{ID: t.ID, Stack: t.Stack}
	}
	stacks := instructions.Stacks(tools, files)

	dirs, err := recindex.NewDirectives(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("instructions: %w", err)
	}
	origins := newInstrOrigins(ctx, env)
	err = dirs.Update(ctx, func(tx store.DirectiveTx) error {
		for i := range instr {
			f := &instr[i]
			if !env.Dirty.HasDoc(f.rec.Doc) {
				continue
			}
			recs := origins.directives(f)
			if err := tx.ReplaceDocDirectives(f.rec.Content, f.rec.Doc, slices.Values(recs)); err != nil {
				return err
			}
		}
		return tx.ReplaceStacks(env.Key, stackRecords(stacks))
	})
	if err != nil {
		return fmt.Errorf("instructions: write: %w", err)
	}

	rule := instructions.RuleStack.String()
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(env.Key, rule, engine.L1, slices.Values(instructsEdges(instr)))
	})
}

// buildInstrFiles turns the extracted instruction files, and every document they import (transitively), into
// pure inputs.
func buildInstrFiles(ctx context.Context, env *Env, conv agentinstr.Conventions, instr []instrFile, byPath map[string]*store.SnapshotDocumentRecord) ([]instructions.File, error) {
	var files []instructions.File
	seen := map[core.DocUID]bool{}
	var queue []*store.SnapshotDocumentRecord
	add := func(d *store.SnapshotDocumentRecord, members []instructions.Membership) error {
		if seen[d.Doc] {
			return nil
		}
		seen[d.Doc] = true
		c, err := env.Contents.Content(ctx, d.Content)
		if err != nil {
			return fmt.Errorf("instructions: content of %s: %w", d.Path, err)
		}
		imps, err := docImports(ctx, env, d, byPath)
		if err != nil {
			return err
		}
		files = append(files, instructions.File{
			Doc: d.Doc.String(), Path: d.Path.String(), Bytes: c.ByteSize, Members: members, Imports: imps,
		})
		for _, im := range imps {
			if im.TargetPath != "" {
				queue = append(queue, byPath[im.TargetPath])
			}
		}
		return nil
	}
	for i := range instr {
		f := &instr[i]
		if err := add(f.rec, memberships(conv, f)); err != nil {
			return nil, err
		}
	}
	for len(queue) > 0 {
		d := queue[0]
		queue = queue[1:]
		if err := add(d, nil); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// memberships lists the tools whose automatic stacks the file belongs to. Command and subagent files are loaded
// on demand, not as part of a stack.
func memberships(conv agentinstr.Conventions, f *instrFile) []instructions.Membership {
	scope := ""
	for _, fact := range f.out.Facts {
		if fact.Key == agentinstr.FactScope {
			scope = fact.Value
		}
	}
	var out []instructions.Membership
	for _, m := range conv.Discover(f.rec.Path) {
		if m.Entry.Role != "instructions" && m.Entry.Role != "rule" {
			continue
		}
		out = append(out, instructions.Membership{
			Tool: m.Tool.ID, Layer: m.Layer(f.rec.Path), Globs: instructions.SplitGlobs(scope), Imports: m.Entry.Imports,
		})
	}
	return out
}

// docImports reads the @imports of a document and how link_resolutions resolved them.
func docImports(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, byPath map[string]*store.SnapshotDocumentRecord) ([]instructions.Import, error) {
	links, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return env.Contents.Links(ctx, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("instructions: links of %s: %w", d.Path, err)
	}
	var imports []store.LinkRecord
	for _, l := range links {
		if l.Kind == "import" {
			imports = append(imports, l)
		}
	}
	if len(imports) == 0 {
		return nil, nil
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return env.Links.ResolutionsFor(ctx, env.Key, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("instructions: resolutions of %s: %w", d.Path, err)
	}
	byOrdinal := make(map[int]*store.LinkResolution, len(res))
	for i := range res {
		byOrdinal[res[i].Link.Ordinal] = &res[i]
	}
	out := make([]instructions.Import, 0, len(imports))
	for _, l := range imports {
		im := instructions.Import{Raw: strings.TrimPrefix(l.Raw, "@")}
		if r := byOrdinal[l.Key.Ordinal]; r != nil && (r.Status == store.LinkOK || r.Status == store.LinkOKNotCheckedOut) && !r.TargetFile.IsZero() {
			im.Resolved = true
			if t := byPath[r.TargetFile.String()]; t != nil {
				im.TargetDoc, im.TargetPath = t.Doc.String(), r.TargetFile.String()
			}
		}
		out = append(out, im)
	}
	return out, nil
}

func stackRecords(stacks []instructions.Stack) func(yield func(store.StackRecord) bool) {
	return func(yield func(store.StackRecord) bool) {
		for _, s := range stacks {
			rec := store.StackRecord{Agent: s.Agent, Directory: s.Directory, TokensEst: s.TokensEst}
			for _, e := range s.Entries {
				doc, err := core.ParseDocUID(e.Doc)
				if err != nil {
					continue
				}
				rec.Entries = append(rec.Entries, store.StackEntry{
					Doc: doc, Path: e.Path, TokensEst: e.TokensEst, Imports: e.Imports, BrokenImports: e.BrokenImports,
				})
			}
			if !yield(rec) {
				return
			}
		}
	}
}

// instructsEdges are the adapter's INSTRUCTS records of every instruction file, as relationships.
func instructsEdges(instr []instrFile) []store.EdgeRecord {
	var out []store.EdgeRecord
	for i := range instr {
		f := &instr[i]
		for _, e := range f.out.Edges {
			if e.Type != adapter.EdgeInstructs || e.Dst.Kind != adapter.NodeFile {
				continue
			}
			out = append(out, store.EdgeRecord{
				Rule: instructions.RuleStack.String(), Layer: engine.L1,
				Edge: engine.Edge{
					Src: engine.Node{Kind: engine.NodeDoc, ID: f.rec.Doc.String()}, Type: engine.EdgeInstructs,
					Dst:  engine.Node{Kind: engine.NodeFile, ID: e.Dst.ID},
					Tier: engine.Structural, Confidence: e.Confidence,
					Evidence: &engine.Evidence{
						Kind: engine.EvidenceLocation, Path: f.rec.Path.String(), ContentOID: f.rec.Content.String(),
						StartLine: 1, EndLine: 1, Excerpt: e.Dst.ID,
					},
				},
			})
		}
	}
	slices.SortFunc(out, func(a, b store.EdgeRecord) int {
		return strings.Compare(a.Edge.Src.ID+"\x00"+a.Edge.Dst.ID, b.Edge.Src.ID+"\x00"+b.Edge.Dst.ID)
	})
	return slices.CompactFunc(out, func(a, b store.EdgeRecord) bool { return a.Edge.Src == b.Edge.Src && a.Edge.Dst == b.Edge.Dst })
}

// instrOrigins finds the origin of directives by blaming their lines at the snapshot tip.
type instrOrigins struct {
	ctx     context.Context
	env     *Env
	tip     core.ObjectID
	tipDone bool
	commits map[core.ObjectID]*store.StoredCommit
}

func newInstrOrigins(ctx context.Context, env *Env) *instrOrigins {
	return &instrOrigins{ctx: ctx, env: env, commits: map[core.ObjectID]*store.StoredCommit{}}
}

// snapshotTip reads the tip commit of the snapshot once; zero when unknown.
func (o *instrOrigins) snapshotTip() core.ObjectID {
	if o.tipDone {
		return o.tip
	}
	o.tipDone = true
	if o.env.Index == nil {
		return o.tip
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return o.env.Index.Snapshots(o.ctx, p) })
	if err != nil {
		return o.tip
	}
	for _, s := range snaps {
		if s.Key == o.env.Key {
			o.tip = s.Tip
		}
	}
	return o.tip
}

// lineCommits blames the file once (one blame per file, never per line or commit) and maps lines to commits.
// Nil when blame is unavailable: no Blamer, an uncommitted file, or a blob that is not local.
func (o *instrOrigins) lineCommits(f *instrFile, lo, hi int) map[int]core.ObjectID {
	tip := o.snapshotTip()
	if o.env.Blamer == nil || tip.IsZero() || f.rec.Status != store.FileClean || lo < 1 {
		return nil
	}
	lines := map[int]core.ObjectID{}
	for bl, err := range o.env.Blamer.Blame(o.ctx, tip, f.rec.Path, repo.LineRange{Start: lo, End: hi}) {
		if err != nil {
			if !errors.Is(err, context.Canceled) {
				o.env.Logger.DebugContext(o.ctx, "instructions: blame unavailable", "path", f.rec.Path.String(), "err", err)
			}
			return nil
		}
		lines[bl.Line] = bl.Commit
	}
	return lines
}

func (o *instrOrigins) commit(oid core.ObjectID) *store.StoredCommit {
	if c, ok := o.commits[oid]; ok {
		return c
	}
	var c *store.StoredCommit
	if o.env.Index != nil {
		if sc, err := o.env.Index.Commit(o.ctx, oid); err == nil {
			c = &sc
		}
	}
	o.commits[oid] = c
	return c
}

// directives builds the directive rows of one file.
func (o *instrOrigins) directives(f *instrFile) []store.DirectiveRecord {
	ds := f.out.Directives
	if len(ds) == 0 {
		return nil
	}
	lo, hi := ds[0].Range.StartLine, ds[0].Range.StartLine
	for _, d := range ds {
		lo, hi = min(lo, d.Range.StartLine), max(hi, d.Range.StartLine)
	}
	blamed := o.lineCommits(f, lo, hi)
	doc := f.rec.Doc.String()
	out := make([]store.DirectiveRecord, 0, len(ds))
	for _, d := range ds {
		tokens := make([]string, len(d.SubjectTokens))
		for i, t := range d.SubjectTokens {
			tokens[i] = t.Value
		}
		agents := d.Agents
		if len(agents) == 0 {
			agents = []string{store.AnyAgent}
		}
		rec := store.DirectiveRecord{
			Key: instructions.DirectiveKey(doc, d.NormalisedText), Text: d.Text, Line: d.Range.StartLine,
			Modality: string(d.Modality), Subject: d.Subject, SubjectTokens: tokens, ScopeGlob: d.ScopeGlob,
			Agents: agents, IsAbsolute: d.IsAbsolute, RuleID: d.RuleID, Origin: instructions.OriginUnknown,
		}
		if oid := blamed[d.Range.StartLine]; !oid.IsZero() {
			if c := o.commit(oid); c != nil {
				rec.Origin = instructions.Origin(instructions.Commit{
					AgentKind: c.Commit.AgentKind, CoAuthors: coAuthors(c.Commit.Trailers),
				}, true)
				rec.OriginCommit, rec.OriginTime = oid, c.Commit.AuthoredAt
			}
		}
		out = append(out, rec)
	}
	return out
}

// coAuthors returns the values of the Co-Authored-By trailers, whatever the case of the key.
func coAuthors(trailers map[string][]string) []string {
	var out []string
	for k, v := range trailers {
		if strings.EqualFold(k, "Co-Authored-By") {
			out = append(out, v...)
		}
	}
	slices.Sort(out)
	return out
}
