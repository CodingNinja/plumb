package derive

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json/v2"
	"fmt"
	"iter"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/datadir"
	"plumb.app/backend/internal/engines/briefing"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/instrules"
	"plumb.app/backend/internal/engines/sanitize"
	"plumb.app/backend/internal/intelligence/judge"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(briefingEngine{})
}

// instructionRuleIDs are the rules whose candidates on an agent file count as its problems: only those that say the
// file is wrong. Rules that ask a person to review (absolute_unscoped, agent_written_unreviewed) and the not-built-yet
// note are not problems an agent should be told about.
var instructionRuleIDs = []engine.RuleID{
	instrules.RuleDeadReference, instrules.RulePointsToSuperseded, instrules.RuleConflict,
	instrules.RuleDuplicateDrift, instrules.RuleStaleVsDecision,
}

// briefingEngine is the L2 producer of the deterministic briefing (APP_DESIGN §11.8 stratum 0): it stores the JSON
// in briefings(stage deterministic) and, when the data directory is known, publishes the SessionStart text as
// run/briefing/<repo>@<snapshot>.txt through internal/datadir (S7 publish order: the file may be one generation ahead
// of the index if publish fails afterwards; the hook's 10-minute staleness rule covers it). It writes no finding and
// never writes a repository. After the file it also refreshes run/briefing/index.json (ag-03): every worktree root of
// the repository maps to the briefing of its own snapshot, else to the default snapshot's, which is what the hook reads.
type briefingEngine struct{}

// Spec implements Engine.
func (briefingEngine) Spec() engine.Spec {
	reads := []engine.Column{
		"snapshot_files.path", "snapshot_files.file_kind", "snapshot_files.language", "snapshot_files.byte_size",
		"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.intent",
		"snapshot_documents.lifecycle_base", "link_resolutions.target_doc_id",
		"subsystems.root_paths", "subsystems.status", "subsystems.source_files", "subsystems.source_lines", "subsystems.canonical_doc_id",
	}
	for _, id := range instructionRuleIDs {
		reads = append(reads, engine.CandidatesColumn(id))
	}
	return engine.Spec{
		Name: "briefing", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads:  reads,
		Writes: []engine.Column{"briefings.stage", "briefings.json", "briefings.built_at"},
	}
}

// Run implements Engine.
func (briefingEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: briefing is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Index == nil || env.Documents == nil || env.Links == nil || env.IndexDB == nil || env.Candidates == nil {
		return fmt.Errorf("%w: briefing needs the Index, Documents, Links, IndexDB and Candidates", ErrInput)
	}
	in, decisions, err := loadBriefingInput(ctx, env)
	if err != nil {
		return err
	}
	b := briefing.Brief(in)
	newestDecisionsFirst(&b, decisions)
	js, err := json.Marshal(&b, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("briefing: encode: %w", err)
	}
	views, err := recindex.NewViews(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("briefing: store: %w", err)
	}
	rec := store.BriefingRecord{Stage: store.BriefingDeterministic, JSON: js, BuiltAt: time.UnixMilli(env.L2.Context.AsOf).UTC()}
	if err := views.Update(ctx, func(tx store.ViewTx) error {
		return tx.ReplaceBriefings(env.Key, iter.Seq[store.BriefingRecord](func(yield func(store.BriefingRecord) bool) {
			yield(rec)
		}))
	}); err != nil {
		return fmt.Errorf("briefing: write: %w", err)
	}
	if env.Files == nil {
		return nil
	}
	// The fixed tools line counts against the 300 tokens the agent is promised (§12.7).
	text := withToolsHint(briefing.SessionStartWithin(&b, briefing.MaxTokens-briefing.Tokens(toolsHint+"\n")))
	base := env.Files.Layout().Base
	if _, err := datadir.WriteBriefing(base, env.RepoID.String(), snapshotToken(env.Key), text); err != nil {
		return fmt.Errorf("briefing: publish file: %w", err)
	}
	if err := publishIndex(ctx, env, base); err != nil {
		return fmt.Errorf("briefing: publish index: %w", err)
	}
	return nil
}

// publishIndex rewrites the repository's entries of run/briefing/index.json: {realpath of each worktree root -> the
// briefing file of the worktree's snapshot, else of the default snapshot}. A root with no briefing file yet is left
// out, so the hook stays silent there instead of reading a missing file.
func publishIndex(ctx context.Context, env *Env, base string) error {
	id := env.RepoID.String()
	fileFor := func(k store.SnapshotKey) string {
		name, err := datadir.BriefingFileName(id, snapshotToken(k))
		if err != nil || !datadir.HasBriefing(base, name) {
			return ""
		}
		return name
	}
	def := fileFor(env.Default)
	entries := map[string]string{}
	add := func(root, name string) {
		if root == "" || name == "" {
			return
		}
		if real, err := filepath.EvalSymlinks(root); err == nil {
			root = real
		}
		entries[root] = name
	}
	if rec, err := env.Index.Repository(ctx); err == nil {
		add(rec.Facts.WorktreeRoot, def)
	}
	wts, err := pageAll(func(p store.Page) ([]repo.Worktree, store.Cursor, error) { return env.Index.Worktrees(ctx, p) })
	if err != nil {
		return err
	}
	for i := range wts {
		if wts[i].Bare || wts[i].Prunable {
			continue
		}
		own := fileFor(store.SnapshotKey{Kind: store.SnapshotWorktree, Name: wts[i].Path})
		if own == "" {
			own = def
		}
		add(wts[i].Path, own)
	}
	return datadir.ReplaceRepoIndex(base, id, entries)
}

// snapshotToken is the plain file-name token of a snapshot: its kind and 12 hex digits of the sha256 of its name.
func snapshotToken(k store.SnapshotKey) string {
	h := sha256.Sum256([]byte(k.Name))
	return string(k.Kind) + "-" + hex.EncodeToString(h[:6])
}

// loadBriefingInput reads the snapshot into the briefing's input, leaving out fixture and vendored trees
// (briefingExcluded). decisions are the active decision documents with the time of their newest revision.
func loadBriefingInput(ctx context.Context, env *Env) (in *briefing.Input, decisions []decisionDoc, err error) {
	files, err := shownFiles(ctx, env)
	if err != nil {
		return nil, nil, fmt.Errorf("briefing: files: %w", err)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("briefing: documents: %w", err)
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return env.Links.Resolutions(ctx, env.Key, p)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("briefing: links: %w", err)
	}
	inLinks := map[string]int{}
	for i := range res {
		if !res[i].TargetDoc.IsZero() {
			inLinks[res[i].TargetDoc.String()]++
		}
	}
	problems := map[string]int{}
	for _, c := range env.Candidates.All() {
		if slices.Contains(instructionRuleIDs, c.Rule) {
			problems[c.SubjectKey]++
		}
	}
	in = &briefing.Input{Snapshot: snapshotToken(env.Key)}
	in.Findings = judgedFindings(ctx, env.Candidates.All())
	if rec, err := env.Index.Repository(ctx); err == nil {
		in.RepoName = filepath.Base(rec.Facts.WorktreeRoot)
	}
	in.Files = make([]briefing.File, 0, len(files))
	for i := range files {
		f := &files[i]
		if briefingExcluded(f.Path.String()) {
			continue
		}
		bf := briefing.File{Path: f.Path.String(), Kind: string(f.Kind), Language: f.Language}
		if f.Size != nil {
			bf.Bytes = *f.Size
		}
		in.Files = append(in.Files, bf)
	}
	paths := make(map[string]string, len(snap))
	for i := range snap {
		d := &snap[i]
		if briefingExcluded(d.Path.String()) {
			continue
		}
		uid := d.Doc.String()
		paths[uid] = d.Path.String()
		doc := briefing.Doc{
			Path: d.Path.String(), Intent: d.Intent, Lifecycle: d.LifecycleBase,
			InLinks: inLinks[uid], Problems: problems[uid],
		}
		if d.Intent == briefing.IntentDecision && d.LifecycleBase == briefing.LifecycleActive {
			decisions = append(decisions, decisionDoc{path: doc.Path, changed: lastChanged(ctx, env.Documents, d.Doc)})
		}
		in.Docs = append(in.Docs, doc)
	}
	subs, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return nil, nil, fmt.Errorf("briefing: subsystems: %w", err)
	}
	recs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return subs.Subsystems(ctx, env.Key, p)
	})
	if err != nil {
		return nil, nil, fmt.Errorf("briefing: subsystems: %w", err)
	}
	for i := range recs {
		r := &recs[i]
		if len(r.RootPaths) == 0 || briefingExcluded(r.RootPaths[0]) {
			continue
		}
		in.Systems = append(in.Systems, briefing.Subsystem{
			Root: r.RootPaths[0], SourceFiles: r.SourceFiles, SourceLines: r.SourceLines,
			CanonicalDoc: paths[r.CanonicalDoc], Planned: r.Status == store.SubsystemPlanned,
		})
	}
	return in, decisions, nil
}

// lastChanged is the committer time (Unix ms) of the document's newest revision, 0 when it has none or cannot be read.
func lastChanged(ctx context.Context, docs store.DocumentReader, uid core.DocUID) int64 {
	revs, _, err := docs.Revisions(ctx, uid, store.Page{Limit: 1})
	if err != nil || len(revs) == 0 {
		return 0
	}
	return revs[0].CommitTime.UnixMilli()
}

// excludedDirs are directory names whose files describe fixtures, vendored code or other worktrees, not the project
// itself: a briefing that lists them sends an agent to test data (ag-00 found it listing testdata/ and fixtures-demo/).
var excludedDirs = map[string]bool{
	"testdata": true, "fixtures": true, "fixtures-demo": true, "__fixtures__": true, "__snapshots__": true,
	".worktrees": true, "node_modules": true, "vendor": true, "third_party": true, "Pods": true, "DerivedData": true,
	".build": true,
}

// briefingExcluded reports whether a repository path lies in a tree the briefing leaves out.
func briefingExcluded(p string) bool {
	for dir := range strings.SplitSeq(p, "/") {
		if excludedDirs[dir] {
			return true
		}
	}
	return false
}

// decisionDoc is an active decision document and when its newest revision was committed (Unix ms, 0 when unknown).
type decisionDoc struct {
	path    string
	changed int64
}

// newestDecisionsFirst replaces the briefing's decision list (capped, in path order) with the newest decisions first:
// by commit time, then the later path, which numbered and dated names make the newer one. Paths the sanitiser refuses
// are counted as dropped, like every other list.
func newestDecisionsFirst(b *briefing.Briefing, ds []decisionDoc) {
	slices.SortFunc(ds, func(x, y decisionDoc) int {
		return cmp.Or(cmp.Compare(y.changed, x.changed), cmp.Compare(y.path, x.path))
	})
	b.Decisions = b.Decisions[:0:0]
	for _, d := range ds {
		if len(b.Decisions) == briefing.TopN {
			break
		}
		if sanitize.Valid(d.path) {
			b.Decisions = append(b.Decisions, d.path)
		}
	}
}

// toolsHint is the one fixed line after the header that points an agent at the Plumb tools instead of whole files.
const toolsHint = "Plumb tools (MCP server plumb): search, then get_document outline and section, instead of reading big files; " +
	"find_decisions or list_decision_docs before deciding."

// withToolsHint inserts toolsHint after the first line (the header) of the briefing text.
func withToolsHint(text string) string {
	head, rest, ok := strings.Cut(text, "\n")
	if !ok {
		return text + "\n" + toolsHint + "\n"
	}
	return head + "\n" + toolsHint + "\n" + rest
}

// judgedFindings sends the run's candidates through the judge stage and returns the items that may reach the
// Briefing: confirmed ones, and those of rules trusted at 90% precision on the measured answer key. With no model ready the
// rest wait, so an untrusted rule shows nothing here until a verdict exists.
func judgedFindings(ctx context.Context, cands []engine.Candidate) []judge.Item {
	jc := make([]judge.Candidate, 0, len(cands))
	for i := range cands {
		c := &cands[i]
		jc = append(jc, judge.Candidate{
			Fingerprint: c.SubjectKey + "|" + c.EvidenceKey, Rule: c.Rule.String(), Title: c.Title,
			Summary: c.Explanation.Summary, Severity: c.Severity, SubjectPath: c.Subject.Path, SubjectLine: c.Subject.Line,
			Passages: evidencePassages(c.Evidence),
		})
	}
	// The measured key (the last saved `plumb finding-key` run, built into plumbd) decides which rules are judge-only.
	st := &judge.Stage{Store: judge.NewMemStore(), Key: briefing.MeasuredKey()}
	rep, err := st.Run(ctx, jc)
	if err != nil {
		return nil
	}
	return rep.Briefing()
}

func evidencePassages(ev []engine.Evidence) []judge.Passage {
	var out []judge.Passage
	for _, e := range ev {
		if e.Excerpt == "" || len(out) >= judge.MaxPassages {
			continue
		}
		out = append(out, judge.Passage{Path: e.Path, StartLine: e.StartLine, EndLine: e.EndLine, Quote: e.Excerpt})
	}
	return out
}
