package derive

import (
	"context"
	"fmt"
	"path"
	"slices"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/imports"
	"plumb.app/backend/internal/store"
)

func init() { Register(importsEngine{}) }

// importsEngine is the L1 code imports engine (rule imports@1, m89-09 b): it reads the import statements of the
// snapshot's Go, Swift, TypeScript/JavaScript and Python files (engines/imports) and writes them as DEPENDS_ON edges,
// file -> file for an import of another file of the snapshot and file -> dependency for an outside package. The
// system map turns the file -> file edges into "A's code uses B"; decision watches read both.
type importsEngine struct{}

// Spec implements Engine.
func (importsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "imports", Pack: engine.PackCore, Version: 1, Layer: engine.L1,
		Reads: []engine.Column{"snapshot_files.path", "snapshot_files.content_oid", "snapshot_files.file_kind"},
		Writes: []engine.Column{
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid",
			"evidence.start_line", "evidence.end_line", "evidence.excerpt", "evidence.layer", "evidence.rule_id",
		},
		Rules: []engine.RuleID{imports.Rule},
	}
}

// Run implements Engine. A full run parses every source file of the snapshot once; a dirty run parses only the dirty
// files and replaces only their outbound rows (a deleted file loses its rows). A dirty go.mod, Package.swift or
// __init__.py changes how other files resolve, so it makes the run full. Cost: one read of each parsed file's bytes,
// linear in their size (files over imports.MaxFileBytes are skipped). Not measured on a large repository.
func (importsEngine) Run(ctx context.Context, env *Env) error {
	if env.Overlays == nil || env.Graph == nil || env.Extractor == nil {
		return fmt.Errorf("%w: imports needs the Overlays and Graph stores and the Extractor", ErrInput)
	}
	type src struct {
		path core.RepoPath
		oid  core.ContentOID
		lang string
	}
	var all []string
	var sources []src
	mods := map[string]store.SnapshotFile{}
	for f, err := range env.Overlays.EffectiveFiles(ctx, env.Key) {
		if err != nil {
			return fmt.Errorf("imports: files: %w", err)
		}
		if f.Status == store.FileTombstone {
			continue
		}
		p := f.Path.String()
		all = append(all, p)
		if path.Base(p) == "go.mod" && !f.Content.IsZero() {
			mods[path.Dir(p)] = f
		}
		if l := imports.LangOf(p); l != "" && !f.Content.IsZero() && (f.Size == nil || *f.Size <= imports.MaxFileBytes) {
			sources = append(sources, src{path: f.Path, oid: f.Content, lang: l})
		}
	}
	full := env.Dirty.Full()
	if !full {
		for _, p := range env.Dirty.Files() {
			if b := path.Base(p.String()); b == "go.mod" || b == "Package.swift" || b == "__init__.py" {
				full = true
				break
			}
		}
	}
	modules := make(map[string]string, len(mods))
	for dir, f := range mods {
		b, avail, err := env.Extractor.Bytes(ctx, f.Content, f.Path)
		if err != nil {
			return fmt.Errorf("imports: %s: %w", f.Path, err)
		}
		if avail == repo.Present {
			modules[dir] = imports.GoModule(b)
		}
	}
	r := imports.NewResolver(all, modules)
	var files []imports.File
	for i := range sources {
		s := &sources[i]
		if !full && !env.Dirty.HasFile(s.path) {
			continue
		}
		b, avail, err := env.Extractor.Bytes(ctx, s.oid, s.path)
		if err != nil {
			return fmt.Errorf("imports: %s: %w", s.path, err)
		}
		if avail != repo.Present || len(b) > imports.MaxFileBytes {
			continue
		}
		files = append(files, imports.File{Path: s.path.String(), Lang: s.lang, Src: b})
	}
	edges := r.Edges(files)
	oids := make(map[string]string, len(files))
	for i := range sources {
		oids[sources[i].path.String()] = sources[i].oid.String()
	}
	for i := range edges {
		edges[i].Evidence.ContentOID = oids[edges[i].Src.ID]
	}
	recs := make([]store.EdgeRecord, len(edges))
	for i := range edges {
		recs[i] = store.EdgeRecord{Edge: edges[i], Rule: imports.Rule.String(), Layer: engine.L1}
	}
	rule := imports.Rule.String()
	return env.Graph.Update(ctx, func(tx store.GraphTx) error {
		if full {
			return tx.ReplaceRuleRows(env.Key, rule, engine.L1, slices.Values(recs))
		}
		var srcs []engine.Node
		for _, p := range env.Dirty.Files() {
			srcs = append(srcs, engine.Node{Kind: engine.NodeFile, ID: p.String()})
		}
		return tx.ReplaceRuleRowsFrom(env.Key, rule, engine.L1, srcs, slices.Values(recs))
	})
}
