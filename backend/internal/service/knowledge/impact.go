package knowledge

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/indexer/query"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const (
	impactDefaultLimit = 30
	impactDefaultDepth = 2
	docsDefaultLimit   = 20
	// docsMaxTargets bounds docs_for_paths: one reverse-link run per target (S10).
	docsMaxTargets = 50
)

// impactStores are the stores the impact query reads, or notBuilt when this plumbd's index lacks one.
func impactStores(t *Target) (*query.ImpactStores, error) {
	g, ok := graphOf(t.Repo)
	if !ok {
		return nil, notBuilt("link graph")
	}
	sc, ok := scoresOf(t.Repo)
	if !ok {
		return nil, notBuilt("document scores")
	}
	return &query.ImpactStores{Graph: g, Docs: t.Repo.Readers().Documents, Scores: sc, Source: t.Repo.Source()}, nil
}

func impactOfChangesOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeImpactOfChangesParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	st, err := impactStores(&t)
	if err != nil {
		return nil, err
	}
	req := &query.ImpactRequest{Snapshot: t.Snapshot.Key, Paths: cleanPaths(p.Paths, t.WorktreeRoot)}
	if p.Range != "" {
		if req.RangeBase, req.RangeTip, err = resolveRange(ctx, &t, p.Range); err != nil {
			return nil, err
		}
		req.UseRange = true
	}
	if p.WorkingTree || (p.Range == "" && len(p.Paths) == 0) {
		req.WorkingTree = t.WorktreeRoot
	}
	changed, err := query.ChangedPaths(ctx, st.Source, req)
	if errors.Is(err, query.ErrTooManyChanges) {
		return nil, fmt.Errorf("%w: the change touches too many files to analyse; pass range or paths to narrow it", gen.ErrInvalidParams)
	}
	if err != nil {
		return nil, err
	}
	changed = dedupe(changed)
	run := &query.ImpactRequest{Snapshot: t.Snapshot.Key, Paths: changed, MaxDocHops: int(p.Depth), Limit: int(p.Limit)}
	if run.MaxDocHops == 0 {
		run.MaxDocHops = impactDefaultDepth
	}
	if run.Limit == 0 {
		run.Limit = impactDefaultLimit
	}
	out, err := query.ImpactOver(ctx, st, run)
	if err != nil {
		return nil, err
	}
	res := &gen.KnowledgeImpactResult{
		Index: Envelope(&t), Trust: gen.TrustNotice,
		Changed:  gen.KnowledgeChangedPaths{Source: []string{}, Docs: []string{}},
		Impacted: []gen.KnowledgeImpactedDoc{},
	}
	changedDoc := map[string]bool{}
	for _, n := range out.Seeds {
		if n.Kind == engine.NodeDoc {
			changedDoc[n.ID] = true
		}
	}
	docPaths := map[string]string{}
	for _, path := range changed {
		if !SafePath(path) {
			continue
		}
		if isDocAt(ctx, &t, path) {
			res.Changed.Docs = append(res.Changed.Docs, path)
		} else {
			res.Changed.Source = append(res.Changed.Source, path)
		}
	}
	items := out.Report.All()
	for i := range items {
		docPaths[items[i].Node.ID] = items[i].Doc.Path
	}
	minTier := tierOf(p.MinTier)
	for i := range items {
		it := &items[i]
		if it.Tier > minTier || !SafePath(it.Doc.Path) {
			continue
		}
		d := gen.KnowledgeImpactedDoc{
			Doc: docRef(ctx, &t, it.Node.ID, it.Doc.Path), Tier: gen.RelationshipTier(it.Tier.String()),
			Confidence: min(max(it.Score, 0), 1), Via: via(it.Path, docPaths), Excerpt: Clean(it.Excerpt),
			UpdatedInChange: changedDoc[it.Node.ID],
		}
		if it.Line > 0 {
			d.Lines = []int64{int64(it.Line)}
		}
		res.Impacted = append(res.Impacted, d)
	}
	res.Gate = impactGate(ctx, call, &t, p.SessionID)
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

func docsForPathsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeDocsForPathsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if len(p.Paths)+len(p.Symbols) == 0 {
		return nil, fmt.Errorf("%w: give paths or symbols", gen.ErrInvalidParams)
	}
	if len(p.Paths)+len(p.Symbols) > docsMaxTargets {
		return nil, fmt.Errorf("%w: at most %d paths and symbols in one call", gen.ErrInvalidParams, docsMaxTargets)
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	st, err := impactStores(&t)
	if err != nil {
		return nil, err
	}
	st.Source = nil // reverse links only: no diff, no status
	limit := int(p.Limit)
	if limit == 0 {
		limit = docsDefaultLimit
	}
	minTier := tierOf(p.MinTier)
	res := &gen.KnowledgeDocsForPathsResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Items: []gen.KnowledgePathDocs{}, Undocumented: []string{},
	}
	type target struct {
		name   string
		isPath bool
		req    query.ImpactRequest
	}
	var targets []target
	for _, path := range dedupe(cleanPaths(p.Paths, t.WorktreeRoot)) {
		targets = append(targets, target{path, true, query.ImpactRequest{Paths: []string{path}}})
	}
	for _, s := range dedupe(p.Symbols) {
		targets = append(targets, target{s, false, query.ImpactRequest{Nodes: []engine.Node{{Kind: engine.NodeSymbol, ID: s}}}})
	}
	for i := range targets {
		tg := &targets[i]
		tg.req.Snapshot, tg.req.MaxDocHops, tg.req.Limit = t.Snapshot.Key, -1, limit
		out, err := query.ImpactOver(ctx, st, &tg.req)
		if err != nil {
			return nil, err
		}
		item := gen.KnowledgePathDocs{Target: Clean(tg.name), Docs: []gen.KnowledgePathDoc{}}
		for _, it := range out.Report.All() {
			if it.Tier > minTier || !SafePath(it.Doc.Path) || it.Doc.Path == tg.name {
				continue
			}
			if p.Line > 0 && tg.isPath && !mentionsLine(it.Excerpt, int(p.Line)) {
				continue // the caller named a line: only documents that point at that line
			}
			d := gen.KnowledgePathDoc{
				Doc: docRef(ctx, &t, it.Node.ID, it.Doc.Path), Tier: gen.RelationshipTier(it.Tier.String()),
				Confidence: min(max(it.Score, 0), 1), Mentions: []gen.KnowledgeMention{},
			}
			if it.Line > 0 {
				d.Mentions = append(d.Mentions, gen.KnowledgeMention{Line: int64(it.Line), Text: Clean(it.Excerpt)})
			}
			item.Docs = append(item.Docs, d)
		}
		if len(item.Docs) == 0 {
			res.Undocumented = append(res.Undocumented, item.Target)
			continue
		}
		res.Items = append(res.Items, item)
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// lineMention matches how a document points at a line of a file: "file.go:42", "file.go:40-50", "#L42", "#L40-L50"
// or "line 42".
var lineMention = regexp.MustCompile(`(?i)(?::|#L|\bline\s+)(\d+)(?:\s*[-–]\s*L?(\d+))?`)

// mentionsLine reports whether the excerpt points at the line (or at a range that holds it).
func mentionsLine(excerpt string, line int) bool {
	for _, m := range lineMention.FindAllStringSubmatch(excerpt, -1) {
		from, _ := strconv.Atoi(m[1])
		to := from
		if m[2] != "" {
			to, _ = strconv.Atoi(m[2])
		}
		if from <= line && line <= to {
			return true
		}
	}
	return false
}

// tierOf is the weakest tier a min_tier admits; absent means structural (§12.2.1).
func tierOf(t gen.RelationshipTier) engine.Tier {
	switch t {
	case gen.RelationshipTierDirect:
		return engine.Direct
	case gen.RelationshipTierSemantic:
		return engine.Semantic
	}
	return engine.Structural
}

// cleanPaths makes each path repository-relative: an absolute path inside the worktree loses its root; others are
// kept as given (the snapshot simply has no such file).
func cleanPaths(paths []string, root string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		if filepath.IsAbs(p) {
			if rel, err := filepath.Rel(root, p); err == nil && !strings.HasPrefix(rel, "..") {
				p = filepath.ToSlash(rel)
			}
		}
		out = append(out, strings.TrimPrefix(p, "./"))
	}
	return out
}

func dedupe(ss []string) []string {
	seen := make(map[string]bool, len(ss))
	out := ss[:0:0]
	for _, s := range ss {
		if s != "" && !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func isDocAt(ctx context.Context, t *Target, path string) bool {
	rp, err := core.ParseRepoPath(path)
	if err != nil {
		return false
	}
	_, err = t.Repo.Readers().Documents.DocumentAt(ctx, t.Snapshot.Key, rp)
	return err == nil
}

// docRef is the reference of the document with that id at path: its title from the stored content, else the file
// name.
func docRef(ctx context.Context, t *Target, id, path string) gen.KnowledgeDocRef {
	ref := gen.KnowledgeDocRef{DocID: id, Path: path, Title: filepath.Base(path)}
	rd := t.Repo.Readers()
	rp, err := core.ParseRepoPath(path)
	if err != nil {
		return ref
	}
	rec, err := rd.Documents.DocumentAt(ctx, t.Snapshot.Key, rp)
	if err != nil || rec.Content.IsZero() {
		return ref
	}
	if c, err := rd.Contents.Content(ctx, rec.Content); err == nil && Clean(c.Title) != "" {
		ref.Title = Clean(c.Title)
	}
	return ref
}

// via renders an impact path as readable hops: doc path -type-> target, document ids shown as their paths.
func via(path []engine.Edge, docPaths map[string]string) string {
	name := func(n engine.Node) string {
		if p, ok := docPaths[n.ID]; ok && n.Kind == engine.NodeDoc {
			return p
		}
		if SafePath(n.ID) || n.Kind == engine.NodeSymbol {
			return Clean(n.ID)
		}
		return string(n.Kind)
	}
	var b strings.Builder
	for i, e := range path {
		if i == 0 {
			b.WriteString(name(e.Src))
		}
		b.WriteString(" -" + string(e.Type) + "-> " + name(e.Dst))
	}
	return b.String()
}

// resolveRange turns base..tip into commits: a full commit id, HEAD (the worktree's head), or a branch, tag or
// remote name. Nothing is fetched and git is not run: the refs are read from the repository source.
func resolveRange(ctx context.Context, t *Target, r string) (core.ObjectID, core.ObjectID, error) {
	base, tip, ok := strings.Cut(r, "..")
	if !ok || strings.HasPrefix(tip, ".") || base == "" || tip == "" {
		return core.ObjectID{}, core.ObjectID{}, fmt.Errorf("%w: range %q is not base..tip (for example main..HEAD)", gen.ErrInvalidParams, r)
	}
	b, err := resolveRev(ctx, t, base)
	if err != nil {
		return core.ObjectID{}, core.ObjectID{}, err
	}
	tp, err := resolveRev(ctx, t, tip)
	if err != nil {
		return core.ObjectID{}, core.ObjectID{}, err
	}
	return b, tp, nil
}

func resolveRev(ctx context.Context, t *Target, rev string) (core.ObjectID, error) {
	if oid, err := core.ParseObjectID(rev); err == nil {
		return oid, nil
	}
	src := t.Repo.Source()
	if rev == "HEAD" {
		wts, err := src.Worktrees(ctx)
		if err != nil {
			return core.ObjectID{}, err
		}
		for i := range wts {
			if sameRoot(forms(t.WorktreeRoot), wts[i].Path) && !wts[i].Head.IsZero() {
				return wts[i].Head, nil
			}
		}
		if !t.Snapshot.Tip.IsZero() {
			return t.Snapshot.Tip, nil
		}
	}
	want := []string{rev, "refs/heads/" + rev, "refs/tags/" + rev, "refs/remotes/" + rev}
	found := map[string]core.ObjectID{}
	for ref, err := range src.Refs(ctx) {
		if err != nil {
			return core.ObjectID{}, err
		}
		for _, w := range want {
			if ref.Name == w {
				found[w] = ref.OID
			}
		}
	}
	for _, w := range want {
		if oid, ok := found[w]; ok {
			return oid, nil
		}
	}
	return core.ObjectID{}, fmt.Errorf("%w: %q is not a commit id, HEAD, or a branch, tag or remote name of this repository", gen.ErrInvalidParams, rev)
}
