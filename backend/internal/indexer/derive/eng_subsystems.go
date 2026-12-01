package derive

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"iter"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/curation"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/refs"
	"plumb.app/backend/internal/engines/subsystems"
	"plumb.app/backend/internal/store"
	recindex "plumb.app/backend/internal/store/records/index"
)

func init() {
	Register(subsystemsEngine{})
	Register(subsystemCoverageEngine{})
}

// Column ownership of the subsystems row (decisions/m5-16-subsystems.md): the L1 engine "subsystems" writes every
// column but coverage (it stores "missing" there, the NOT NULL placeholder), the L2 engine "subsystem_coverage"
// owns coverage. The L2 engine also rewrites the L1 columns the human overrides change (title, roots, files,
// members) when overrides exist; the L1 dump therefore excludes the coverage column (m5-33) and compares the L1
// columns only on a run without overrides.

type subsystemsEngine struct{}

// Spec implements Engine.
func (subsystemsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "subsystems", Pack: engine.PackCore, Version: 3, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshot_files.path", "snapshot_files.content_oid", "snapshot_files.file_kind", "contents.line_count",
			"contents.title", "sections.heading", "facts.key", "facts.value", "facts.source_path",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.rule_id", "evidence.excerpt",
			// Declared and planned systems (report WP8): layout blocks of these intents, missing path mentions.
			"snapshot_documents.intent", "links.kind", "links.target_path", "link_resolutions.status",
		},
		SharedReads: []engine.RuleID{refs.RuleLinks},
		Writes: []engine.Column{
			"subsystems.key", "subsystems.title", "subsystems.title_basis", "subsystems.kind", "subsystems.status",
			"subsystems.root_paths", "subsystems.manifest_path", "subsystems.parent_key", "subsystems.source_files",
			"subsystems.source_lines", "subsystems.canonical_doc_id", "subsystems.derivation",
			"entity_members.owner_kind", "entity_members.owner_id", "entity_members.member_kind",
			"entity_members.member_id", "entity_members.weight", "entity_members.tier", "entity_members.reason",
		},
	}
}

// Run implements Engine. The subsystems are global to the snapshot, so a dirty run derives them all again.
func (subsystemsEngine) Run(ctx context.Context, env *Env) error {
	in, err := loadSubsystemInput(ctx, env)
	if err != nil {
		return err
	}
	res := subsystems.Derive(&in.Input)
	return writeSubsystems(ctx, env, &res, nil)
}

type subsystemInput struct {
	subsystems.Input
	docPaths map[string]string
}

func loadSubsystemInput(ctx context.Context, env *Env) (*subsystemInput, error) {
	if env.Index == nil || env.Contents == nil || env.Documents == nil || env.Graph == nil || env.IndexDB == nil {
		return nil, fmt.Errorf("%w: subsystems needs the Index, Contents, Documents, Graph and IndexDB", ErrInput)
	}
	in := &subsystemInput{docPaths: map[string]string{}}
	// The copy's whole tree, not only what differs from the default branch: a folder is "planned" when the copy has
	// no file under it (shownFiles).
	files, err := shownFiles(ctx, env)
	if err != nil {
		return nil, fmt.Errorf("subsystems: files: %w", err)
	}
	lines := map[core.ContentOID]int{}
	for i := range files {
		f := &files[i]
		if f.Status == store.FileTombstone {
			continue
		}
		in.Paths = append(in.Paths, f.Path.String())
		if f.Kind != store.FileSource {
			continue
		}
		n, seen := lines[f.Content]
		if !seen && f.Content != (core.ContentOID{}) {
			c, err := env.Contents.Content(ctx, f.Content)
			switch {
			case err == nil:
				n = c.LineCount
			case errors.Is(err, store.ErrNotFound):
			default:
				return nil, fmt.Errorf("subsystems: content of %s: %w", f.Path, err)
			}
			lines[f.Content] = n
		}
		in.Files = append(in.Files, subsystems.File{Path: f.Path.String(), Lines: n})
	}
	facts, err := pageAll(func(p store.Page) ([]store.FactRecord, store.Cursor, error) {
		return env.Contents.Facts(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("subsystems: facts: %w", err)
	}
	for i := range facts {
		if name, ok := strings.CutPrefix(facts[i].Key, "module_root:"); ok {
			in.Modules = append(in.Modules, subsystems.ModuleRoot{Name: name, Dir: facts[i].Value, Manifest: facts[i].SourcePath})
		}
	}
	docs, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("subsystems: documents: %w", err)
	}
	for i := range docs {
		d := &docs[i]
		id := d.Doc.String()
		in.Docs = append(in.Docs, subsystems.Doc{ID: id, Path: d.Path.String()})
		in.docPaths[id] = d.Path.String()
		toks, err := headingTokens(ctx, env, d.Content)
		if err != nil {
			return nil, fmt.Errorf("subsystems: %s: %w", d.Path, err)
		}
		for _, t := range toks {
			in.Refs = append(in.Refs, subsystems.Ref{Doc: id, Kind: subsystems.RefHeading, Target: t})
		}
		if err := declaredInput(ctx, env, d, &in.Input); err != nil {
			return nil, fmt.Errorf("subsystems: %s: %w", d.Path, err)
		}
	}
	edges, err := pageAll(func(p store.Page) ([]store.EdgeRecord, store.Cursor, error) {
		return env.Graph.Edges(ctx, env.Key, store.EdgeFilter{Rules: []string{refs.RuleLinks.String()}}, p)
	})
	if err != nil {
		return nil, fmt.Errorf("subsystems: edges: %w", err)
	}
	for i := range edges {
		e := &edges[i].Edge
		if e.Src.Kind != engine.NodeDoc {
			continue
		}
		switch e.Dst.Kind {
		case engine.NodeFile:
			kind := subsystems.RefPath
			if e.Evidence != nil && strings.Contains(e.Evidence.Excerpt, "](") {
				kind = subsystems.RefLink
			}
			in.Refs = append(in.Refs, subsystems.Ref{Doc: e.Src.ID, Kind: kind, Target: e.Dst.ID})
		case engine.NodeSymbol:
			if p, _, ok := strings.Cut(e.Dst.ID, "::"); ok {
				in.Refs = append(in.Refs, subsystems.Ref{Doc: e.Src.ID, Kind: subsystems.RefSymbol, Target: p})
			}
		}
	}
	return in, nil
}

// layoutIntents are the document intents whose fenced layout blocks name the parts of the project (report WP8, 8a).
var layoutIntents = map[string]bool{"architecture": true, "readme": true, "agent_instructions": true}

// declaredInput adds what document d says about folders: the entries of its layout blocks when it is an
// architecture, README or agent-instruction document (8a), and its path mentions with a slash that name no file of
// the snapshot (8b). An environment without the Extractor or the Links store (a unit-test fake) reads neither.
func declaredInput(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, in *subsystems.Input) error {
	if env.Extractor != nil && layoutIntents[d.Intent] {
		raw, avail, err := docRead(ctx, env, d)
		if err != nil {
			return fmt.Errorf("bytes: %w", err)
		}
		if avail == repo.Present {
			in.Layout = append(in.Layout, subsystems.ParseLayout(d.Path.String(), raw)...)
		}
	}
	if env.Links == nil {
		return nil
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return env.Links.ResolutionsFor(ctx, env.Key, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("resolutions: %w", err)
	}
	missing := map[int]bool{}
	for i := range res {
		if res[i].Status == store.LinkMissingFile {
			missing[res[i].Link.Ordinal] = true
		}
	}
	if len(missing) == 0 {
		return nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return env.Contents.Links(ctx, d.Content, p)
	})
	if err != nil {
		return fmt.Errorf("links: %w", err)
	}
	id := d.Doc.String()
	for i := range recs {
		r := &recs[i]
		if r.Kind != refs.KindPathMention || !missing[r.Key.Ordinal] || !strings.Contains(strings.Trim(r.TargetPath, "/"), "/") {
			continue
		}
		in.Missing = append(in.Missing, subsystems.Ref{Doc: id, Kind: subsystems.RefPath, Target: r.TargetPath})
	}
	return nil
}

// headingTokens returns the lower-cased title, headings and their words of one content, once each.
func headingTokens(ctx context.Context, env *Env, oid core.ContentOID) ([]string, error) {
	set := map[string]bool{}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s == "" {
			return
		}
		set[s] = true
		for w := range strings.FieldsFuncSeq(s, func(r rune) bool { return r == ' ' || r == '-' || r == '_' || r == '/' || r == ':' || r == '`' }) {
			set[w] = true
		}
	}
	if c, err := env.Contents.Content(ctx, oid); err == nil {
		add(c.Title)
	} else if !errors.Is(err, store.ErrNotFound) {
		return nil, err
	}
	secs, err := pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
		return env.Contents.Sections(ctx, oid, p)
	})
	if err != nil {
		return nil, err
	}
	for i := range secs {
		add(secs[i].Heading)
	}
	out := make([]string, 0, len(set))
	for t := range set {
		out = append(out, t)
	}
	slices.Sort(out)
	return out, nil
}

// subsystemStatus is the stored status of a derived one: implemented unless Derive said planned.
func subsystemStatus(s string) string {
	if s == subsystems.StatusPlanned {
		return store.SubsystemPlanned
	}
	return store.SubsystemImplemented
}

// writeSubsystems stores res; coverage[key] is the coverage of each subsystem, "missing" when nil.
func writeSubsystems(ctx context.Context, env *Env, res *subsystems.Result, coverage map[string]string) error {
	w, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("subsystems: store: %w", err)
	}
	recs := make([]store.SubsystemRecord, len(res.Subsystems))
	for i := range res.Subsystems {
		s := &res.Subsystems[i]
		cov := coverage[s.Key]
		if cov == "" {
			cov = store.CoverageMissing
		}
		recs[i] = store.SubsystemRecord{
			Key: s.Key, Title: s.Title, TitleBasis: s.TitleBasis, Kind: s.Kind, Status: subsystemStatus(s.Status),
			Coverage: cov, RootPaths: s.Roots, ManifestPath: s.Manifest, ParentKey: s.Parent,
			SourceFiles: s.Files, SourceLines: s.Lines, CanonicalDoc: s.Canonical, Derivation: store.Derivation{Rule: s.Rule, Reasons: s.Reasons},
		}
	}
	mems := make([]store.MemberRecord, len(res.Members))
	for i := range res.Members {
		m := &res.Members[i]
		mems[i] = store.MemberRecord{
			Owner: store.OwnerRef{Kind: store.OwnerSubsystem, Key: m.Subsystem}, MemberKind: store.MemberDoc,
			MemberID: m.Doc, Weight: m.Weight, Tier: m.Tier, Reason: m.Reason,
		}
	}
	return w.Update(ctx, func(tx store.SubsystemTx) error {
		return tx.ReplaceSubsystems(env.Key, slices.Values(recs), iter.Seq[store.MemberRecord](slices.Values(mems)))
	})
}

type subsystemCoverageEngine struct{}

// Spec implements Engine.
func (subsystemCoverageEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "subsystem_coverage", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: []engine.Column{
			"subsystems.key", "subsystems.derivation", "entity_members.member_id", "entity_members.tier",
			"doc_scores.freshness_band", "ledger.subsystem_overrides",
			"snapshot_files.path", "snapshot_files.file_kind", "snapshot_documents.doc_id", "snapshot_documents.path",
		},
		Writes: []engine.Column{"subsystems.coverage"},
	}
}

// Run implements Engine: it applies the human subsystem_overrides to the L1 subsystems, grades every subsystem's
// coverage from its member documents (direct member, freshness band not stale) and stores both. When overrides
// exist now or were applied by an earlier pass (an "override" reason in a stored derivation), the raw subsystems
// are derived again first, so removing an override restores the raw row. The corrections in .plumb/curation.json
// (L2Env.Curation: which system a document belongs to, a system's source of truth) are applied last, the same way:
// a person's answer beats the guess, and deleting the entry restores the guess on the next run (ac-06).
func (subsystemCoverageEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil || env.L2.Ledger == nil || env.Scores == nil {
		return fmt.Errorf("%w: subsystem_coverage is an L2 engine and needs the L2 context, ledger and Scores", ErrInput)
	}
	var ovs []subsystems.Override
	for _, o := range env.L2.Ledger.Human().Rows().SubsystemOverrides {
		ovs = append(ovs, subsystems.Override{ID: o.ID, Op: o.Op, Key: o.SubsystemKey, Value: o.Value, At: o.At})
	}
	cs := subsystemCorrections(env.L2.Curation)
	r, err := recindex.NewSubsystems(env.IndexDB, env.RepoID.String())
	if err != nil {
		return fmt.Errorf("subsystem_coverage: store: %w", err)
	}
	stored, err := readStoredSubsystems(ctx, env, r)
	if err != nil {
		return err
	}
	res := stored
	if len(ovs) > 0 || len(cs) > 0 || hasOverrideReason(&stored) || subsystems.HasCuration(&stored) {
		in, err := loadSubsystemInput(ctx, env)
		if err != nil {
			return err
		}
		raw := subsystems.Derive(&in.Input)
		res = subsystems.ApplyOverrides(&raw, ovs, in.Files, in.docPaths)
		var st subsystems.Curated
		if res, st = subsystems.ApplyCuration(&res, cs, in.Docs); st.Skipped > 0 && env.Logger != nil {
			env.Logger.DebugContext(ctx, "subsystem_coverage: corrections not in this snapshot left out", "skipped", st.Skipped)
		}
	}
	scores, err := pageAll(func(p store.Page) ([]store.DocScoreRecord, store.Cursor, error) {
		return env.Scores.DocScores(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("subsystem_coverage: doc scores: %w", err)
	}
	band := make(map[string]string, len(scores))
	for i := range scores {
		band[scores[i].Doc.String()] = string(scores[i].Band)
	}
	by := map[string][]subsystems.MemberDoc{}
	for _, m := range res.Members {
		by[m.Subsystem] = append(by[m.Subsystem], subsystems.MemberDoc{Tier: m.Tier, Band: band[m.Doc]})
	}
	cov := make(map[string]string, len(res.Subsystems))
	for _, s := range res.Subsystems {
		cov[s.Key] = subsystems.Coverage(by[s.Key])
	}
	return writeSubsystems(ctx, env, &res, cov)
}

// subsystemCorrections are the corrections file's entries this engine applies, in file order.
func subsystemCorrections(es []curation.Entry) []subsystems.Correction {
	var out []subsystems.Correction
	for _, e := range es {
		if e.Kind == curation.KindMembership || e.Kind == curation.KindSourceOfTruth {
			out = append(out, subsystems.Correction{Kind: e.Kind, Subject: e.Subject, Answer: e.Answer, Who: e.Who})
		}
	}
	return out
}

func hasOverrideReason(res *subsystems.Result) bool {
	for _, s := range res.Subsystems {
		for _, r := range s.Reasons {
			if strings.HasPrefix(r, subsystems.OverrideReasonPrefix) {
				return true
			}
		}
	}
	return false
}

// readStoredSubsystems reads the L1 subsystems and their member documents back.
func readStoredSubsystems(ctx context.Context, env *Env, r *recindex.Subsystems) (subsystems.Result, error) {
	var res subsystems.Result
	recs, err := pageAll(func(p store.Page) ([]store.SubsystemRecord, store.Cursor, error) {
		return r.Subsystems(ctx, env.Key, p)
	})
	if err != nil {
		return res, fmt.Errorf("subsystem_coverage: read: %w", err)
	}
	for i := range recs {
		s := &recs[i]
		res.Subsystems = append(res.Subsystems, subsystems.Subsystem{
			Key: s.Key, Title: s.Title, TitleBasis: s.TitleBasis, Kind: s.Kind, Roots: s.RootPaths,
			Manifest: s.ManifestPath, Parent: s.ParentKey, Files: s.SourceFiles, Lines: s.SourceLines,
			Rule: s.Derivation.Rule, Reasons: s.Derivation.Reasons, Status: s.Status, Canonical: s.CanonicalDoc,
		})
		owner := store.OwnerRef{Kind: store.OwnerSubsystem, Key: s.Key}
		ms, err := pageAll(func(p store.Page) ([]store.MemberRecord, store.Cursor, error) {
			return r.Members(ctx, env.Key, owner, p)
		})
		if err != nil {
			return res, fmt.Errorf("subsystem_coverage: members of %s: %w", s.Key, err)
		}
		for j := range ms {
			if ms[j].MemberKind == store.MemberDoc {
				res.Members = append(res.Members, subsystems.Member{
					Subsystem: s.Key, Doc: ms[j].MemberID, Weight: ms[j].Weight, Tier: ms[j].Tier, Reason: ms[j].Reason,
				})
			}
		}
	}
	slices.SortFunc(res.Members, func(a, b subsystems.Member) int {
		return cmp.Or(cmp.Compare(a.Subsystem, b.Subsystem), cmp.Compare(a.Doc, b.Doc))
	})
	return res, nil
}
