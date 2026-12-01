package derive

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/store"
)

func init() { Register(integrityEngine{}) }

// integrityEngine is the L2 integrity-findings producer (APP_DESIGN §10.5, engines/integrity): it turns the link
// resolutions of the snapshot into candidates of integrity.broken_link@1, broken_anchor@1, case_mismatch@1,
// link_to_renamed@1 and missing_reference@1. It is L2 only because findings are L2 (the severity of a missing
// reference reads the authority label); it writes nothing but candidates. It always derives the whole snapshot.
type integrityEngine struct{}

// authorityLabeler is what a score store offers for reading back snapshot_documents.authority_label. The stores of
// this milestone expose it on the derivetest fake only; a store without it gives every document no label (the
// severity then follows the intent alone). See decisions/m4-21-engine-integrity.md.
type authorityLabeler interface {
	AuthorityLabelOf(ctx context.Context, key store.SnapshotKey, doc core.DocUID) (store.AuthorityLabel, bool, error)
}

// Spec implements Engine.
func (integrityEngine) Spec() engine.Spec {
	rules := []engine.RuleID{
		integrity.RuleBrokenLink, integrity.RuleBrokenAnchor, integrity.RuleCaseMismatch,
		integrity.RuleLinkToRenamed, integrity.RuleMissingReference,
	}
	writes := make([]engine.Column, 0, len(rules))
	for _, r := range rules {
		writes = append(writes, engine.CandidatesColumn(r))
	}
	return engine.Spec{
		Name: "integrity", Pack: engine.PackCore, Version: 2, Layer: engine.L2,
		Reads: withGoneReads(
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.intent", "snapshot_documents.authority_label", "snapshot_files.path",
			"sections.anchor", "links.kind", "links.raw", "links.target_path", "links.target_anchor", "links.line",
			"links.start_byte", "links.end_byte", "link_resolutions.status", "link_resolutions.target_file_path",
			"link_resolutions.renamed_to",
		),
		Writes: writes,
		Rules:  rules,
	}
}

// Run implements Engine.
func (integrityEngine) Run(ctx context.Context, env *Env) error {
	if env.L2 == nil {
		return fmt.Errorf("%w: integrity is an L2 engine and needs the L2 context", ErrInput)
	}
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Overlays == nil || env.Candidates == nil {
		return fmt.Errorf("%w: integrity needs the Documents, Contents, Links, Overlays and Candidates", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("integrity: documents: %w", err)
	}
	tree := &integrity.Tree{Anchors: map[string][]string{}}
	for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
		if err != nil {
			return fmt.Errorf("integrity: files: %w", err)
		}
		if f.Status != store.FileTombstone {
			tree.Files = append(tree.Files, f.Path.String())
		}
	}
	labels, _ := env.Scores.(authorityLabeler)
	var docs []integrity.Doc
	anchors := map[core.ContentOID][]string{}
	for i := range snap {
		d := &snap[i]
		doc := integrity.Doc{ID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent}
		if labels != nil {
			l, ok, err := labels.AuthorityLabelOf(ctx, env.Key, d.Doc)
			if err != nil {
				return fmt.Errorf("integrity: authority label of %s: %w", d.Path, err)
			}
			if ok {
				doc.AuthorityLabel = string(l.Label)
			}
		}
		if doc.Intent != integrity.IntentAgentInstructions {
			if doc.Links, err = integrityLinks(ctx, env, d); err != nil {
				return err
			}
		}
		if _, ok := anchors[d.Content]; !ok {
			secs, err := pageAll(func(p store.Page) ([]store.SectionRecord, store.Cursor, error) {
				return env.Contents.Sections(ctx, d.Content, p)
			})
			if err != nil {
				return fmt.Errorf("integrity: %s: sections: %w", d.Path, err)
			}
			list := make([]string, 0, len(secs))
			for j := range secs {
				if secs[j].Anchor != "" {
					list = append(list, secs[j].Anchor)
				}
			}
			anchors[d.Content] = list
		}
		tree.Anchors[doc.Path] = anchors[d.Content]
		docs = append(docs, doc)
	}
	gone, err := goneHistory(ctx, env)
	if err != nil {
		return err
	}
	tree.DeletedPaths, tree.DeletedSymbols, tree.Disk = gone.DeletedPaths, gone.DeletedSymbols, gone.Disk
	cands, err := integrity.Findings(docs, tree)
	if err != nil {
		return err
	}
	for i := range cands {
		if err := env.Candidates.Emit(cands[i]); err != nil {
			return fmt.Errorf("integrity: emit: %w", err)
		}
	}
	return nil
}

// integrityLinks joins the links of d's content with their resolutions in the snapshot.
func integrityLinks(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) ([]integrity.Link, error) {
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return env.Links.ResolutionsFor(ctx, env.Key, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("integrity: resolutions of %s: %w", d.Path, err)
	}
	if len(res) == 0 {
		return nil, nil
	}
	recs, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return env.Contents.Links(ctx, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("integrity: links of %s: %w", d.Path, err)
	}
	byOrdinal := make(map[int]*store.LinkRecord, len(recs))
	for i := range recs {
		byOrdinal[recs[i].Key.Ordinal] = &recs[i]
	}
	out := make([]integrity.Link, 0, len(res))
	for i := range res {
		r := &res[i]
		rec, ok := byOrdinal[r.Link.Ordinal]
		if !ok {
			continue
		}
		l := goneLink(rec, r)
		if l.Kind == integrity.KindPathMention && l.Status == integrity.StatusMissingFile {
			l.Sentence = mentionSentence(ctx, env, d, rec)
		}
		out = append(out, l)
	}
	return out, nil
}

// integrityMaxChain bounds the first-parent history integrity reads for deleted paths (commits).
const integrityMaxChain = 10_000

// integrityHistory finds, for every path some document mentions and the snapshot lacks, the newest commit of the
// snapshot tip's first-parent history that deleted it (a D, or the old side of an R; for a directory, a file under
// it), from the index's commits and commit_files only, never git; and in the same walk, for every code symbol some
// document mentions and the snapshot lacks, the newest commit that removed its definition (eng_integrity_symbols.go).
// The walk stops once every wanted path and symbol has its commit.
func integrityHistory(ctx context.Context, env *Env, docs []integrity.Doc) (paths, symbols map[string]integrity.Deletion, err error) {
	wanted := map[string]struct{}{}
	for i := range docs {
		for j := range docs[i].Links {
			// Any link kind: a real Markdown link in an instruction file is looked up too (gone.go).
			if l := &docs[i].Links[j]; l.Status == integrity.StatusMissingFile && l.TargetFile != "" {
				wanted[strings.Trim(l.TargetFile, "/")] = struct{}{}
			}
		}
	}
	found := map[string]integrity.Deletion{}
	syms := newSymbolScan(env, docs)
	if (len(wanted) == 0 && syms.done()) || env.Index == nil {
		return found, syms.finish(core.ObjectID{}, false), nil
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, nil, fmt.Errorf("integrity: snapshots: %w", err)
	}
	var next core.ObjectID
	for i := range snaps {
		if snaps[i].Key == env.Key {
			next = snaps[i].Tip
		}
	}
	tip := next
	for n := 0; n < integrityMaxChain && !next.IsZero() && (len(found) < len(wanted) || !syms.done()); n++ {
		oid := next
		syms.reach(oid)
		if len(found) == len(wanted) && syms.done() {
			break
		}
		c, err := env.Index.Commit(ctx, oid)
		if errors.Is(err, store.ErrNotFound) {
			break // history the index has not walked (a shallow clone's boundary)
		}
		if err != nil {
			return nil, nil, fmt.Errorf("integrity: commit %s: %w", oid, err)
		}
		next = core.ObjectID{}
		if len(c.Commit.Parents) > 0 {
			next = c.Commit.Parents[0]
		}
		files, err := pageAll(func(p store.Page) ([]store.CommitFile, store.Cursor, error) {
			return env.Index.CommitFiles(ctx, oid, p)
		})
		if err != nil {
			return nil, nil, fmt.Errorf("integrity: files of %s: %w", oid, err)
		}
		if !syms.done() {
			if err := syms.commit(ctx, &c, files); err != nil {
				return nil, nil, fmt.Errorf("integrity: symbol history of %s: %w", oid, err)
			}
		}
		for j := range files {
			f := &files[j]
			var gone, to string
			switch f.Status {
			case 'D':
				gone = f.Path.String()
			case 'R':
				gone, to = f.OldPath.String(), f.Path.String()
			default:
				continue
			}
			// The file itself, then each directory above it; a directory is not renamed by one of its files.
			for p, exact := gone, true; p != ""; exact = false {
				if _, w := wanted[p]; w {
					if _, done := found[p]; !done {
						d := integrity.Deletion{Commit: oid.String(), At: c.Commit.CommittedAt.UnixMilli(), Date: c.Commit.CommittedAt.UTC().Format("2006-01-02")}
						if exact {
							d.RenamedTo = to
						}
						found[p] = d
					}
				}
				i := strings.LastIndexByte(p, '/')
				if i < 0 {
					break
				}
				p = p[:i]
			}
		}
	}
	return found, syms.finish(tip, true), nil
}
