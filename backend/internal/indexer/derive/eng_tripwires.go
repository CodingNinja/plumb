package derive

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"

	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/imports"
	"plumb.app/backend/internal/engines/ledgerview"
	"plumb.app/backend/internal/engines/tripwires"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(tripwiresEngine{})
	RegisterRules(tripwires.Rules)
}

// tripwiresEngine is the L2 producer of decision.tripwire_hit@1 (APP_DESIGN §10.10, engines/tripwires) and of the
// suggested watches (decisions/dw-01-watches.md). Once per snapshot it
//   - derives the suggested watches of every accepted decision from its rejected and deferred options
//     (tripwires.Suggest), drops each keyword the snapshot's documents use everywhere (more of them than
//     tripwires.CommonWordLimit allows; gf-04), and stores the rest in decision_watches (the human ledger is never
//     written here), so the app never lists a watch that cannot be useful;
//   - makes the effective set: suggested watches, minus those a person switched off, plus those a person added
//     (ledger decision_tripwires rows are only overrides and additions);
//   - matches the watches that are on against the snapshot's documents (bytes through Env.Extractor, RepoSource
//     only), never in the decision's own document, at most tripwires.MaxHitsPerDecision per decision.
//
// Code (m89-09 a): the code imports of the snapshot (the imports@1 edges) are checked as dependencies (an outside
// package a file imports) and import lines (a file that imports another file of the snapshot, the line naming the
// imported file too), and a path watch also matches the snapshot's code files. The decision's own document stays
// skipped, and code is never a "discussion" text, so suggested watches count there.
//
// Manifest dependency facts, added import lines and proposal texts are checked by the query APIs through tripwires.Check,
// because they are not snapshot-derived data (see decisions/m5-19-tripwires.md). The work is one pass over the
// decisions (their options loaded a page at a time) and one over the documents; with no watch on it reads no
// document bytes.
type tripwiresEngine struct {
	// judge decides by meaning whether a changed line contradicts a decision (fq-05). The running app's judge is
	// judge.Contradictions, the on-device model through the AI router (fq-10); while it has no answer a hit shows as
	// waiting to be checked. nil (the registered engine): a keyword hit alone is never a finding, so keyword watches
	// make none. Package, import and path hits need no judge.
	judge tripwires.Judge
}

// NewTripwiresEngine is the tripwires engine with a judge for keyword hits (nil: the registered engine's behaviour).
// The daemon passes it to the pipeline through CatalogueWith; a test does the same with its own judge.
func NewTripwiresEngine(j tripwires.Judge) Engine { return tripwiresEngine{judge: j} }

// Spec implements Engine.
func (tripwiresEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "tripwires", Pack: engine.PackCore, Version: 8, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"decisions.key", "decisions.status", "decisions.source_path",
			"decision_options.title", "decision_options.outcome", "decision_options.subject_tokens",
			"ledger.decision_tripwires", "snapshot_files.path",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.rule_id", "evidence.start_line", "evidence.excerpt",
			"decisions.decided_time", "decisions.decided_commit_oid", "decisions.source_doc_id",
			"documents.origin_commit_id", "commits.committer_time", "commit_files.path", "commit_files.blob_oid",
			"commit_files.old_blob_oid", "commit_files.status", "refs.name",
		},
		SharedReads: []engine.RuleID{imports.Rule},
		Writes: []engine.Column{
			"decision_watches.snapshot_id", "decision_watches.decision_key", "decision_watches.watch_id",
			"decision_watches.ordinal", "decision_watches.kind", "decision_watches.pattern", "decision_watches.text",
			engine.CandidatesColumn(tripwires.RuleTripwireHit),
		},
		Rules: []engine.RuleID{tripwires.RuleTripwireHit},
	}
}

// Run implements Engine.
func (e tripwiresEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil {
		return fmt.Errorf("%w: tripwires is an L2 engine and needs the L2 context and ledger", ErrInput)
	}
	if env.Documents == nil || env.Extractor == nil || env.Candidates == nil {
		return fmt.Errorf("%w: tripwires needs the Documents store, the Extractor and the Candidates", ErrInput)
	}
	repoID := env.RepoID.String()
	var suggested map[string][]tripwires.SuggestedWatch
	var sourcePath map[string]string
	decisionDocs := map[string]bool{}
	decisions := map[string]tripwires.Decision{}
	var docs *docTexts
	if env.IndexDB != nil { // without the index database there are no decisions to derive suggestions from
		var err error
		if suggested, sourcePath, err = suggestWatches(ctx, env, repoID, decisionDocs, decisions); err != nil {
			return err
		}
		if hasSuggestedKeyword(suggested) { // gf-04: the documents decide which keywords are too common to watch
			if docs, err = loadDocTexts(ctx, env); err != nil {
				return err
			}
			dropCommonKeywords(suggested, docs.bodies())
		}
		if err := storeWatches(ctx, env, repoID, suggested); err != nil {
			return err
		}
	}
	tws := effectiveTripwires(suggested, sourcePath, env.L2.Ledger.Human().Rows().DecisionTripwires, decisions)
	if len(tws) == 0 {
		return nil
	}
	if docs == nil {
		var err error
		if docs, err = loadDocTexts(ctx, env); err != nil {
			return err
		}
	}
	src := &tripwires.Sources{Paths: docs.paths}
	for i := range docs.texts {
		d := &docs.texts[i]
		src.Texts = append(src.Texts, tripwires.Text{
			Source: tripwires.SourceDoc, Path: d.path, ContentOID: d.content, Body: d.body,
			Discussion: discussion(d.intent, d.path, decisionDocs),
		})
	}
	if err := codeSources(ctx, env, src, hasKeyword(tws)); err != nil {
		return err
	}
	hits, err := sinceDecision(ctx, env, tripwires.Check(tws, src), src.Texts) // dg-02: only text added after the decision
	if err != nil {
		return err
	}
	if hits, err = tripwires.Judged(ctx, hits, decisions, e.judge); err != nil {
		return fmt.Errorf("tripwires: judge: %w", err)
	}
	hits = capPerDecision(hits)
	cands, err := tripwires.Candidates(hits)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("tripwires: emit: %w", err)
		}
	}
	return nil
}

// suggestWatches derives the suggested watches of every accepted decision visible in the snapshot and returns them by
// decision key, with the source path of each decision. storeWatches writes the ones that are kept.
func suggestWatches(ctx context.Context, env *Env, repoID string, decisionDocs map[string]bool, decisions map[string]tripwires.Decision) (map[string][]tripwires.SuggestedWatch, map[string]string, error) {
	ds, err := recindex.NewDecisions(env.IndexDB, repoID)
	if err != nil {
		return nil, nil, fmt.Errorf("tripwires: decisions: %w", err)
	}
	byKey := map[string][]tripwires.SuggestedWatch{}
	paths := map[string]string{}
	var docPaths map[string]bool // the snapshot's documents, read when a decision links to one
	page := store.Page{Limit: store.MaxLimit}
	for {
		recs, next, err := ds.VisibleWithOptions(ctx, env.Key, store.DecisionFilter{}, page)
		if err != nil {
			return nil, nil, fmt.Errorf("tripwires: decisions: %w", err)
		}
		for i := range recs {
			r := &recs[i]
			if r.SourcePath != "" {
				decisionDocs[r.SourcePath] = true // every decision record, whatever its status, discusses decisions
			}
			if _, done := decisions[r.Key]; !done {
				decisions[r.Key] = tripwires.Decision{Key: r.Key, Title: r.Title, Sentences: decisionSentences(r)}
			}
			if _, done := paths[r.Key]; done || r.Status != store.DecisionAccepted {
				continue // the first row of a key is the one decisions.get shows
			}
			paths[r.Key] = r.SourcePath
			opts := make([]tripwires.Option, 0, len(r.Options))
			for _, o := range r.Options {
				opts = append(opts, tripwires.Option{Title: o.Title, Outcome: string(o.Outcome), SubjectTokens: o.SubjectTokens})
			}
			// dp-02: a word the decision itself uses is no watch; a document it links to is.
			ws := tripwires.DropUsedKeywords(tripwires.Derive(repoID, r.Key, opts), r.Decision, r.Consequences)
			if linked := tripwires.LinkedDocs(r.SourcePath, r.Context, r.Consequences, r.Decision, r.Rationale, optionTexts(r)); len(linked) > 0 {
				if docPaths == nil {
					if docPaths, err = snapshotDocPaths(ctx, env); err != nil {
						return nil, nil, err
					}
				}
				linked = slices.DeleteFunc(linked, func(p string) bool { return !docPaths[p] })
				ws = append(tripwires.DocWatches(repoID, r.Key, linked), ws...)
				if len(ws) > tripwires.MaxSuggestedPerDecision {
					ws = ws[:tripwires.MaxSuggestedPerDecision]
				}
				for i := range ws {
					ws[i].Ordinal = i
				}
			}
			if len(ws) == 0 {
				continue
			}
			byKey[r.Key] = ws
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	return byKey, paths, nil
}

// storeWatches replaces the snapshot's decision_watches rows with the suggested watches that are kept.
func storeWatches(ctx context.Context, env *Env, repoID string, byKey map[string][]tripwires.SuggestedWatch) error {
	keys := slices.Sorted(maps.Keys(byKey))
	var rows []store.DecisionWatchRecord
	for _, k := range keys {
		for _, w := range byKey[k] {
			rows = append(rows, store.DecisionWatchRecord{
				DecisionKey: k, ID: w.ID, Kind: w.Kind, Pattern: w.Pattern, Text: w.Text, Ordinal: w.Ordinal,
			})
		}
	}
	views, err := recindex.NewViews(env.IndexDB, repoID)
	if err != nil {
		return fmt.Errorf("tripwires: views: %w", err)
	}
	if err := views.Update(ctx, func(tx store.ViewTx) error {
		return tx.ReplaceDecisionWatches(env.Key, slices.Values(rows))
	}); err != nil {
		return fmt.Errorf("tripwires: write watches: %w", err)
	}
	return nil
}

// hasSuggestedKeyword reports whether any suggested watch is a keyword watch.
func hasSuggestedKeyword(byKey map[string][]tripwires.SuggestedWatch) bool {
	for _, ws := range byKey {
		if slices.ContainsFunc(ws, func(w tripwires.SuggestedWatch) bool { return w.Kind == tripwires.KindKeyword }) {
			return true
		}
	}
	return false
}

// dropCommonKeywords removes, in place, every suggested keyword watch whose word is in more of the snapshot's
// documents than tripwires.CommonWordLimit allows (gf-04, rule 4b of the greenfield report): a word the repository
// uses everywhere cannot tell anyone that a decision is being reopened. A decision left with no watch is removed.
// The kept watches are numbered again in their order.
func dropCommonKeywords(byKey map[string][]tripwires.SuggestedWatch, bodies []string) {
	var words []string
	for _, ws := range byKey {
		for _, w := range ws {
			if w.Kind == tripwires.KindKeyword {
				words = append(words, w.Pattern)
			}
		}
	}
	counts := tripwires.TextsWithWord(words, bodies)
	limit := tripwires.CommonWordLimit(len(bodies))
	for k, ws := range byKey {
		kept := ws[:0]
		for _, w := range ws {
			if w.Kind == tripwires.KindKeyword && counts[strings.ToLower(w.Pattern)] > limit {
				continue
			}
			w.Ordinal = len(kept)
			kept = append(kept, w)
		}
		if len(kept) == 0 {
			delete(byKey, k)
		} else {
			byKey[k] = kept
		}
	}
}

// docTexts are the snapshot's documents as the engine reads them: every path, and the text of each one present.
type docTexts struct {
	paths []string
	texts []docText
}

type docText struct {
	path, content, intent, body string
}

func (d *docTexts) bodies() []string {
	out := make([]string, len(d.texts))
	for i := range d.texts {
		out[i] = d.texts[i].body
	}
	return out
}

// loadDocTexts reads the snapshot's documents and their bytes (through Env.Extractor, RepoSource only).
func loadDocTexts(ctx context.Context, env *Env) (*docTexts, error) {
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("tripwires: documents: %w", err)
	}
	out := &docTexts{}
	for i := range snap {
		d := &snap[i]
		out.paths = append(out.paths, d.Path.String())
		raw, ok := docBytes(ctx, env, d) // an uncommitted document is read from the copy's own file
		if !ok {
			continue
		}
		out.texts = append(out.texts, docText{path: d.Path.String(), content: d.Content.String(), intent: d.Intent, body: string(raw)})
	}
	return out, nil
}

// effectiveTripwires makes the watches that are on, from the suggested ones and the person's ledger rows: per
// decision, tripwires.Effective; a ledger row of a decision with no suggestion is a person's watch on its own.
func effectiveTripwires(suggested map[string][]tripwires.SuggestedWatch, sourcePath map[string]string,
	ledger []ledgerview.DecisionTripwire, decisions map[string]tripwires.Decision) []tripwires.Tripwire {
	over := map[string][]tripwires.Override{}
	for i := range ledger {
		t := &ledger[i]
		over[t.DecisionKey] = append(over[t.DecisionKey], tripwires.Override{
			ID: t.ID, DecisionKey: t.DecisionKey, Kind: t.Kind, Pattern: t.Pattern, Enabled: t.Enabled, At: t.At,
		})
	}
	var out []tripwires.Tripwire
	add := func(key string) {
		for _, w := range tripwires.Effective(suggested[key], over[key]) {
			if w.On {
				out = append(out, tripwires.Tripwire{
					ID: w.ID, DecisionKey: key, Kind: w.Kind, Pattern: w.Pattern, Enabled: true, ExceptPath: sourcePath[key],
					Suggested: w.Source == tripwires.WatchSuggested, Cites: tripwires.Cites(decisions[key].Title, key),
					DecisionTitle: decisions[key].Title,
				})
			}
		}
	}
	for key := range suggested {
		add(key)
	}
	for key := range over {
		if _, done := suggested[key]; !done {
			add(key)
		}
	}
	return out
}

// capPerDecision keeps the first tripwires.MaxHitsPerDecision hits of each decision, in the order Check gave them.
func capPerDecision(hits []tripwires.Hit) []tripwires.Hit {
	n := map[string]int{}
	out := hits[:0:0]
	for i := range hits {
		if n[hits[i].DecisionKey]++; n[hits[i].DecisionKey] <= tripwires.MaxHitsPerDecision {
			out = append(out, hits[i])
		}
	}
	return out
}

// discussionIntents are the document intents that talk about decisions and options, so a rejected option's word
// turns up in them by nature: decision records, design and proposal documents, plans, investigations, research.
var discussionIntents = map[string]bool{
	"decision": true, "design_proposal": true, "plan": true, "investigation": true, "research": true,
}

// discussionDirs are folder or file names that mark a document as an ADR, design, idea or proposal document when
// its intent did not say so.
var discussionDirs = []string{"adr", "adrs", "decision", "decisions", "design", "designs", "idea", "ideas",
	"proposal", "proposals", "rfc", "rfcs", "rationale"}

// discussion reports whether a document talks about decisions (rule A of decisions/dw-02-watches-ui.md): its intent
// says so, it is the record of some decision, or its path names an ADR, design, idea or proposal folder or file.
// Suggested watches do not count hits in such documents. Text added after the decision was recorded is not told
// apart (it is not cheaply available at derive time): this rule is the whole of the filter for now.
func discussion(intent, path string, decisionDocs map[string]bool) bool {
	if discussionIntents[intent] || decisionDocs[path] {
		return true
	}
	for part := range strings.SplitSeq(strings.ToLower(path), "/") {
		name, _, _ := strings.Cut(part, ".")
		for _, d := range discussionDirs {
			if name == d || strings.HasPrefix(name, d+"-") || strings.HasPrefix(name, d+"_") {
				return true
			}
		}
	}
	return false
}

// codeSources adds the snapshot's code to src (m89-09 a): every imports@1 edge (an outside package as a Dependency,
// another file of the snapshot as an ImportLine whose text also quotes the imported file's path, so an import watch
// on a path matches) and every file path that is not a document already listed. One read of the rule's edges and one
// of the snapshot's files; no file bytes. Without the Graph or Overlays store (a test env) there is no code to add.
func codeSources(ctx context.Context, env *Env, src *tripwires.Sources, symbols bool) error {
	if env.Graph != nil {
		edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
			return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{imports.Rule.String()}, Types: []engine.EdgeType{engine.EdgeDependsOn}}, p)
		})
		if err != nil {
			return fmt.Errorf("tripwires: code imports: %w", err)
		}
		for i := range edges {
			e := &edges[i].Edge
			if e.Src.Kind != engine.NodeFile {
				continue
			}
			line, text := 0, ""
			if e.Evidence != nil {
				line, text = e.Evidence.StartLine, e.Evidence.Excerpt
			}
			switch e.Dst.Kind {
			case engine.NodeDependency:
				src.Dependencies = append(src.Dependencies, tripwires.Dependency{Ecosystem: imports.LangOf(e.Src.ID), Name: e.Dst.ID, Path: e.Src.ID, Line: line})
			case engine.NodeFile:
				src.Imports = append(src.Imports, tripwires.ImportLine{Path: e.Src.ID, Line: line, Text: text + "  // \"" + e.Dst.ID + "\""})
			}
		}
	}
	var coded []store.SnapshotFile // files whose code symbols a keyword watch reads
	if env.Overlays != nil {
		listed := make(map[string]bool, len(src.Paths))
		for _, p := range src.Paths {
			listed[p] = true
		}
		for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
			if err != nil {
				return fmt.Errorf("tripwires: files: %w", err)
			}
			if symbols && f.Status != store.FileTombstone && !f.Content.IsZero() && f.Kind == store.FileSource && len(coded) < maxSymbolFiles {
				coded = append(coded, f)
			}
			if p := f.Path.String(); f.Status != store.FileTombstone && !listed[p] {
				src.Paths = append(src.Paths, p)
			}
		}
	}
	if symbols && env.Contents != nil {
		for i := range coded {
			syms, _, err := env.Contents.Symbols(ctx, coded[i].Content, store.Page{Limit: maxSymbolsPerFile})
			if errors.Is(err, store.ErrNotFound) {
				// No stored content (an empty file, or one not extracted): it has no symbols, and one such file
				// must not fail the engine and every engine after it.
				continue
			}
			if err != nil {
				return fmt.Errorf("tripwires: symbols: %w", err)
			}
			for j := range syms {
				src.Symbols = append(src.Symbols, tripwires.SymbolName{Path: coded[i].Path.String(), Line: syms[j].StartLine, Name: syms[j].Name, Qualified: syms[j].QualifiedName})
			}
		}
	}
	return nil
}

// Bounds of the keyword watches' symbol check (scale rule): only source files, a page of symbols per file.
const (
	maxSymbolFiles    = 50000
	maxSymbolsPerFile = 500
)

// hasKeyword reports whether any enabled watch is a keyword watch (only those read code symbol names).
func hasKeyword(tws []tripwires.Tripwire) bool {
	return slices.ContainsFunc(tws, func(t tripwires.Tripwire) bool { return t.Kind == tripwires.KindKeyword })
}

// decisionSentences are the decision's own sentences the judge may quote: its title and the sentences of what was
// decided, why and what follows.
func decisionSentences(r *store.DecisionRecord) []string {
	out := []string{strings.TrimSpace(r.Title)}
	for _, text := range []string{r.Decision, r.Rationale, r.Consequences} {
		for _, line := range strings.Split(text, "\n") {
			for _, part := range strings.SplitAfter(line, ". ") {
				if p := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(part), "-*> ")); p != "" {
					out = append(out, p)
				}
			}
		}
	}
	return slices.DeleteFunc(out, func(s string) bool { return s == "" })
}

// optionTexts joins the words of a decision's options, where a link to a document may also be.
func optionTexts(r *store.DecisionRecord) string {
	var b strings.Builder
	for _, o := range r.Options {
		b.WriteString(o.Title + "\n" + o.Pros + "\n" + o.Cons + "\n" + o.Reason + "\n")
	}
	return b.String()
}

// snapshotDocPaths is the set of the snapshot's document paths.
func snapshotDocPaths(ctx context.Context, env *Env) (map[string]bool, error) {
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("tripwires: documents: %w", err)
	}
	out := make(map[string]bool, len(snap))
	for i := range snap {
		out[snap[i].Path.String()] = true
	}
	return out, nil
}
