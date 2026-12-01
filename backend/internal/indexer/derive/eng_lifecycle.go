package derive

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"path"
	"slices"
	"strconv"
	"strings"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/lifecycle"
	"plumb.app/backend/internal/indexer/frontmatter"
	"plumb.app/backend/internal/store"
)

func init() {
	Register(lifecycleEngine{})
	Register(lifecycleFindingsEngine{})
}

// adrAdapterID is the adapter whose documents carry ADR decision records and their SUPERSEDES edges.
const adrAdapterID = "adr"

// lifecycleEngine is the L1 lifecycle engine (engines/lifecycle, rule lifecycle.supersedes@1): it writes each
// document's stance, lifecycle_base and basis, the direct SUPERSEDES edges and the plans' completion. It runs after
// the intent engine and passes the intent columns the row holds through, as the intent engine does for its own
// counterparts. The run is always whole-snapshot: a supersession is written in one document and changes another,
// and the work is one pass over frontmatter and the few links that carry a supersession sentence
// (decisions/m4-18-lifecycle-rules.md).
type lifecycleEngine struct{}

// Spec implements Engine.
func (lifecycleEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "lifecycle", Pack: engine.PackCore, Version: 4, Layer: engine.L1,
		Reads: []engine.Column{
			"snapshots.kind", "snapshots.tip_commit_id", "commits.oid", "commits.committer_time",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.intent",
			"snapshot_documents.intent_confidence", "snapshot_documents.intent_basis",
			"contents.adapter_id", "contents.frontmatter", "contents.structure_features", "contents.doc_language",
			"contents.tasks_total", "contents.tasks_checked",
			"links.kind", "links.raw", "links.line", "links.context_supersedes", "link_resolutions.status",
			"link_resolutions.target_doc_id",
		},
		Writes: []engine.Column{
			"snapshot_documents.stance", "snapshot_documents.lifecycle_base", "snapshot_documents.lifecycle_base_basis",
			"doc_scores.completion",
			"relationships.src_kind", "relationships.src_id", "relationships.type", "relationships.dst_kind",
			"relationships.dst_id", "relationships.tier", "relationships.confidence", "relationships.rule_id",
			"relationships.evidence_id", "relationships.layer",
			"evidence.kind", "evidence.snapshot_id", "evidence.path", "evidence.content_oid", "evidence.start_line",
			"evidence.end_line", "evidence.excerpt", "evidence.detail", "evidence.layer", "evidence.rule_id",
		},
		Rules: []engine.RuleID{lifecycle.RuleSupersedes},
	}
}

// Run implements Engine.
func (lifecycleEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Links == nil || env.Index == nil || env.Graph == nil ||
		env.Scores == nil || env.Extractor == nil {
		return fmt.Errorf("%w: lifecycle needs the Index, Documents, Contents, Links, Graph, Scores and Extractor", ErrInput)
	}
	b, err := newLifecycleBuild(ctx, env)
	if err != nil {
		return err
	}
	rels, adrOnly, err := b.relations()
	if err != nil {
		return err
	}
	edges := lifecycle.Edges(rels)
	recs := make([]store.EdgeRecord, 0, len(edges))
	for i := range edges {
		recs = append(recs, store.EdgeRecord{Edge: edges[i], Rule: lifecycle.RuleSupersedes.String(), Layer: engine.L1})
	}
	superseded := supersededBy(rels, adrOnly, b.byUID)

	class := make([]store.DocClassification, 0, len(b.docs))
	comp := make([]store.CompletionScore, 0, len(b.docs))
	for i := range b.docs {
		d := &b.docs[i]
		in, c, err := b.input(d)
		if err != nil {
			return err
		}
		in.Superseded = superseded[d.Doc.String()]
		stance := lifecycle.Stance(&in)
		base := lifecycle.Base(&in, stance.Value)
		class = append(class, store.DocClassification{
			Doc: d.Doc, Intent: orDefault(d.Intent, store.DefaultIntent), IntentConfidence: d.IntentConfidence,
			IntentBasis: orDefault(d.IntentBasis, store.DefaultIntentBasis),
			Stance:      stance.Value, LifecycleBase: base.Value, LifecycleBaseBasis: base.Basis,
		})
		cs := store.CompletionScore{Doc: d.Doc}
		if v, ok := lifecycle.Completion(c.TasksTotal, c.TasksChecked); ok && in.Intent == "plan" {
			cs.Completion = &v
		}
		comp = append(comp, cs)
	}
	if err := env.Graph.Update(ctx, func(tx store.GraphTx) error {
		return tx.ReplaceRuleRows(env.Key, lifecycle.RuleSupersedes.String(), engine.L1, slices.Values(recs))
	}); err != nil {
		return fmt.Errorf("lifecycle: edges: %w", err)
	}
	if err := env.Scores.Update(ctx, func(tx store.ScoreTx) error {
		if err := tx.SetL1Classification(env.Key, slices.Values(class)); err != nil {
			return err
		}
		return tx.SetCompletion(env.Key, slices.Values(comp))
	}); err != nil {
		return fmt.Errorf("lifecycle: write: %w", err)
	}
	return nil
}

// lifecycleBuild is one run's view of the snapshot: its documents, the path index and the commit times.
type lifecycleBuild struct {
	ctx  context.Context
	env  *Env
	docs []store.SnapshotDocumentRecord
	// byUID and byPath index docs; byBase indexes by file name without extension, "" marking a name two documents
	// share.
	byUID  map[string]*store.SnapshotDocumentRecord
	byPath map[string]*store.SnapshotDocumentRecord
	byBase map[string]*store.SnapshotDocumentRecord
	// contents caches the content rows; fm their parsed frontmatter.
	contents map[core.ContentOID]*store.ContentRecord
	fm       map[core.ContentOID]map[string]any
	commits  map[core.ObjectID]*store.StoredCommit
	tip      core.ObjectID
}

func newLifecycleBuild(ctx context.Context, env *Env) (*lifecycleBuild, error) {
	b := &lifecycleBuild{
		ctx: ctx, env: env, byUID: map[string]*store.SnapshotDocumentRecord{},
		byPath: map[string]*store.SnapshotDocumentRecord{}, byBase: map[string]*store.SnapshotDocumentRecord{},
		contents: map[core.ContentOID]*store.ContentRecord{}, fm: map[core.ContentOID]map[string]any{},
		commits: map[core.ObjectID]*store.StoredCommit{},
	}
	var err error
	if b.docs, err = pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	}); err != nil {
		return nil, fmt.Errorf("lifecycle: documents: %w", err)
	}
	for i := range b.docs {
		d := &b.docs[i]
		b.byUID[d.Doc.String()] = d
		b.byPath[d.Path.String()] = d
		base := strings.ToLower(strings.TrimSuffix(d.Path.Base(), path.Ext(d.Path.Base())))
		if _, dup := b.byBase[base]; dup {
			b.byBase[base] = nil
		} else {
			b.byBase[base] = d
		}
	}
	snaps, err := pageAll(func(p store.Page) ([]store.Snapshot, store.Cursor, error) { return env.Index.Snapshots(ctx, p) })
	if err != nil {
		return nil, fmt.Errorf("lifecycle: snapshots: %w", err)
	}
	for i := range snaps {
		if snaps[i].Key == env.Key {
			b.tip = snaps[i].Tip
		}
	}
	return b, nil
}

func (b *lifecycleBuild) content(oid core.ContentOID) (*store.ContentRecord, error) {
	if c, ok := b.contents[oid]; ok {
		return c, nil
	}
	rec, err := b.env.Contents.Content(b.ctx, oid)
	if err != nil {
		return nil, fmt.Errorf("lifecycle: content %s: %w", oid, err)
	}
	b.contents[oid] = &rec
	return &rec, nil
}

// frontmatter returns the parsed frontmatter object of a content; a frontmatter that is not a JSON object counts as
// none (the parse error is the adapter's to report).
func (b *lifecycleBuild) frontmatter(c *store.ContentRecord) map[string]any {
	if m, ok := b.fm[c.OID]; ok {
		return m
	}
	m := frontmatter.Map(c.Frontmatter)
	b.fm[c.OID] = m
	return m
}

// commit returns a stored commit, or nil when the index does not hold it.
func (b *lifecycleBuild) commit(oid core.ObjectID) (*store.StoredCommit, error) {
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
		return nil, fmt.Errorf("lifecycle: commit %s: %w", oid, err)
	}
	b.commits[oid] = &c
	return &c, nil
}

// plan returns the task counts and commit times of d (the times only for a plan, the one intent that needs them).
func (b *lifecycleBuild) plan(d *store.SnapshotDocumentRecord, c *store.ContentRecord) (lifecycle.Plan, error) {
	p := lifecycle.Plan{TasksTotal: c.TasksTotal, TasksChecked: c.TasksChecked}
	if d.Intent != "plan" || c.TasksTotal == 0 {
		return p, nil
	}
	last, err := b.commit(d.LastChanged)
	if err != nil {
		return p, err
	}
	tip, err := b.commit(b.tip)
	if err != nil {
		return p, err
	}
	if last != nil && tip != nil {
		p.LastChangedAt, p.TipAt, p.HasTimes = last.Commit.CommittedAt.Unix(), tip.Commit.CommittedAt.Unix(), true
	}
	return p, nil
}

// input builds the pure engine's input for d (without the supersession).
func (b *lifecycleBuild) input(d *store.SnapshotDocumentRecord) (lifecycle.Input, *store.ContentRecord, error) {
	c, err := b.content(d.Content)
	if err != nil {
		return lifecycle.Input{}, nil, err
	}
	plan, err := b.plan(d, c)
	if err != nil {
		return lifecycle.Input{}, nil, err
	}
	in := lifecycle.Input{
		Path: d.Path.String(), Intent: d.Intent, Language: c.Language, Frontmatter: b.frontmatter(c), Plan: plan,
		Features: make(map[string]float64, len(c.StructureFeatures)),
	}
	for _, f := range c.StructureFeatures {
		in.Features[f.Name] = f.Value
	}
	return in, c, nil
}

// resolve finds the document a frontmatter reference names: relative to the referring document's directory, then
// from the repository root, each also with ".md" appended, then a file name (without extension) that exactly one
// document has. The result is nil when nothing matches.
func (b *lifecycleBuild) resolve(from, ref string) *store.SnapshotDocumentRecord {
	if ref == "" || strings.Contains(ref, "://") {
		return nil
	}
	var cands []string
	if rooted, ok := strings.CutPrefix(ref, "/"); ok {
		cands = append(cands, path.Clean(rooted))
	} else {
		cands = append(cands, path.Join(path.Dir(from), ref), path.Clean(ref))
	}
	for _, c := range slices.Clone(cands) {
		cands = append(cands, c+".md")
	}
	for _, c := range cands {
		if d, ok := b.byPath[c]; ok {
			return d
		}
	}
	if !strings.Contains(ref, "/") {
		return b.byBase[strings.ToLower(strings.TrimSuffix(ref, path.Ext(ref)))]
	}
	return nil
}

// relations collects the explicit supersession statements of the snapshot: frontmatter, ADR records and link
// sentences. adrOnly are the documents an ADR says another ADR superseded although the superseding document is not in
// the snapshot.
func (b *lifecycleBuild) relations() (rels []lifecycle.Relation, adrOnly map[string]bool, err error) {
	adrOnly = map[string]bool{}
	adr, err := b.adrRelations(adrOnly)
	if err != nil {
		return nil, nil, err
	}
	rels = append(rels, adr...)
	for i := range b.docs {
		d := &b.docs[i]
		c, err := b.content(d.Content)
		if err != nil {
			return nil, nil, err
		}
		rels = append(rels, b.frontmatterRelations(d, c)...)
		linkRels, err := b.linkRelations(d)
		if err != nil {
			return nil, nil, err
		}
		rels = append(rels, linkRels...)
	}
	return rels, adrOnly, nil
}

func (b *lifecycleBuild) frontmatterRelations(d *store.SnapshotDocumentRecord, c *store.ContentRecord) []lifecycle.Relation {
	fm := b.frontmatter(c)
	if fm == nil {
		return nil
	}
	older, newer := lifecycle.FrontmatterTargets(fm)
	var out []lifecycle.Relation
	add := func(refs []lifecycle.Ref, supersedes bool) {
		for _, r := range refs {
			t := b.resolve(d.Path.String(), r.Value)
			if t == nil {
				continue
			}
			rel := lifecycle.Relation{
				Source: lifecycle.SourceFrontmatter, Path: d.Path.String(), ContentOID: d.Content.String(),
				Excerpt: r.Key + ": " + r.Value, Key: r.Key,
			}
			if supersedes {
				rel.Newer, rel.Older = d.Doc.String(), t.Doc.String()
			} else {
				rel.Newer, rel.Older = t.Doc.String(), d.Doc.String()
			}
			out = append(out, rel)
		}
	}
	add(older, true)
	add(newer, false)
	return out
}

// adrRelations reads the decision record and SUPERSEDES edges of every ADR document through the extractor and maps
// decision keys to documents (a key two documents claim maps to none).
func (b *lifecycleBuild) adrRelations(adrOnly map[string]bool) ([]lifecycle.Relation, error) {
	type adrDoc struct {
		d   *store.SnapshotDocumentRecord
		out adapter.Output
		key string
	}
	var adrs []adrDoc
	byKey := map[string]*store.SnapshotDocumentRecord{}
	for i := range b.docs {
		d := &b.docs[i]
		c, err := b.content(d.Content)
		if err != nil {
			return nil, err
		}
		if c.AdapterID != adrAdapterID {
			continue
		}
		out, avail, err := docOutput(b.ctx, b.env, d)
		if err != nil {
			return nil, fmt.Errorf("lifecycle: %s: adapter output: %w", d.Path, err)
		}
		if avail != repo.Present || len(out.Decisions) == 0 {
			continue
		}
		a := adrDoc{d: d, out: out, key: out.Decisions[0].Key}
		adrs = append(adrs, a)
		if _, dup := byKey[a.key]; dup {
			byKey[a.key] = nil
		} else {
			byKey[a.key] = d
		}
	}
	var rels []lifecycle.Relation
	for i := range adrs {
		a := &adrs[i]
		line := a.out.Decisions[0].SourceRange.StartLine
		for _, e := range a.out.Edges {
			if e.Type != adapter.EdgeSupersedes || e.Src.Kind != adapter.NodeDecision || e.Dst.Kind != adapter.NodeDecision {
				continue
			}
			src, dst := e.Src.ID, e.Dst.ID
			if src == adapter.SelfID {
				src = a.key
			}
			if dst == adapter.SelfID {
				dst = a.key
			}
			newer, older := byKey[src], byKey[dst]
			if older == nil {
				continue
			}
			if newer == nil {
				// The ADR says it was superseded by a record the snapshot does not hold: still superseded.
				if dst == a.key {
					adrOnly[a.d.Doc.String()] = true
				}
				continue
			}
			text := "supersedes " + dst
			if dst == a.key {
				text = "Status: superseded by " + src
			}
			rels = append(rels, lifecycle.Relation{
				Newer: newer.Doc.String(), Older: older.Doc.String(), Source: lifecycle.SourceADR,
				Path: a.d.Path.String(), ContentOID: a.d.Content.String(), Line: line, Excerpt: text, Key: src,
			})
		}
	}
	return rels, nil
}

// linkRelations reads the links of d whose sentence says one document replaces another, resolved to documents of
// the snapshot. What the sentence is about is read from its own words (lifecycle.Read): the document it is written
// in only when the sentence names no other subject, otherwise the two documents it links, otherwise nothing.
func (b *lifecycleBuild) linkRelations(d *store.SnapshotDocumentRecord) ([]lifecycle.Relation, error) {
	links, err := pageAll(func(p store.Page) ([]store.LinkRecord, store.Cursor, error) {
		return b.env.Contents.Links(b.ctx, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("lifecycle: links of %s: %w", d.Path, err)
	}
	marked := false
	for i := range links {
		marked = marked || (links[i].ContextSupersedes && !links[i].IsExternal)
	}
	if !marked {
		return nil, nil
	}
	res, err := pageAll(func(p store.Page) ([]store.LinkResolution, store.Cursor, error) {
		return b.env.Links.ResolutionsFor(b.ctx, b.env.Key, d.Content, p)
	})
	if err != nil {
		return nil, fmt.Errorf("lifecycle: resolutions of %s: %w", d.Path, err)
	}
	src, ok := docBytes(b.ctx, b.env, d)
	if !ok {
		return nil, nil
	}
	// The document each link resolves to, by the link's ordinal ("" for a link that is no document of the snapshot).
	docOf := map[int]string{}
	for i := range res {
		r := &res[i]
		if (r.Status == store.LinkOK || r.Status == store.LinkOKNotCheckedOut) && !r.TargetDoc.IsZero() && b.byUID[r.TargetDoc.String()] != nil {
			docOf[r.Link.Ordinal] = r.TargetDoc.String()
		}
	}
	text := newBlockText(src)
	self := lifecycle.Self{Number: leadingNumber(d.Path.String())}
	var out []lifecycle.Relation
	for i := range links {
		l := &links[i]
		target := docOf[l.Key.Ordinal]
		if !l.ContextSupersedes || l.IsExternal || target == "" || l.Line < 1 || l.Line > len(text.lines) {
			continue
		}
		lo, hi := text.block(l.Line)
		block := string(src[text.starts[lo-1]:text.end(hi)])
		// Every link of the block, so the reader can tell a link from the words around it; idx maps back to links.
		var spans []lifecycle.Span
		var idx []int
		me := -1
		for k := range links {
			if links[k].Line < lo || links[k].Line > hi {
				continue
			}
			sp, ok := spanIn(block, text.starts[lo-1], &links[k])
			if !ok {
				continue
			}
			if k == i {
				me = len(spans)
			}
			spans = append(spans, sp)
			idx = append(idx, k)
		}
		if me < 0 {
			continue
		}
		r := lifecycle.Read(block, spans, me, self, l.Line <= text.headEnd)
		rel := lifecycle.Relation{
			Source: lifecycle.SourceLink, Path: d.Path.String(), ContentOID: d.Content.String(), Line: l.Line,
			Excerpt: strings.TrimSpace(string(text.lines[l.Line-1])), Key: l.Raw,
		}
		other := ""
		if r.Other >= 0 && r.Other < len(idx) {
			other = docOf[links[idx[r.Other]].Key.Ordinal]
		}
		switch r.Direction {
		case lifecycle.ThisSupersedesTarget:
			rel.Newer, rel.Older = d.Doc.String(), target
		case lifecycle.TargetSupersedesThis:
			rel.Newer, rel.Older = target, d.Doc.String()
		case lifecycle.LinkSupersedesOther:
			rel.Newer, rel.Older = target, other
		case lifecycle.OtherSupersedesLink:
			rel.Newer, rel.Older = other, target
		default:
			continue
		}
		if rel.Newer == "" || rel.Older == "" || rel.Newer == rel.Older {
			continue
		}
		out = append(out, rel)
	}
	return out, nil
}

// blockText is a document's lines with what linkRelations needs to cut a block out of it.
type blockText struct {
	src    []byte
	lines  [][]byte
	starts []int // byte offset of each line
	// headEnd is the last line of the document's head: everything before its second heading (at most headLines
	// lines when it has fewer than two headings).
	headEnd int
}

// headLines bounds the head of a document that has fewer than two headings.
const headLines = 20

func newBlockText(src []byte) *blockText {
	t := &blockText{src: src, lines: bytes.Split(src, []byte("\n")), headEnd: headLines}
	off := 0
	headings, fenced := 0, false
	for i, ln := range t.lines {
		t.starts = append(t.starts, off)
		off += len(ln) + 1
		s := bytes.TrimSpace(ln)
		if bytes.HasPrefix(s, []byte("```")) || bytes.HasPrefix(s, []byte("~~~")) {
			fenced = !fenced
		}
		if !fenced && bytes.HasPrefix(s, []byte("#")) {
			if headings++; headings == 2 {
				t.headEnd = i // the line before this heading, 1-based
			}
		}
	}
	return t
}

func (t *blockText) end(line int) int { return min(len(t.src), t.starts[line-1]+len(t.lines[line-1])) }

// startsBlock reports whether a line opens a block of its own: a list item, heading, quote or table row.
func startsBlock(ln []byte) bool {
	s := bytes.TrimLeft(ln, " \t")
	if len(s) == 0 {
		return false
	}
	switch s[0] {
	case '#', '>', '|':
		return true
	case '-', '*', '+':
		return len(s) > 1 && s[1] == ' '
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(s) && (s[i] == '.' || s[i] == ')') && s[i+1] == ' '
}

// block returns the first and last line (1-based) of the paragraph, list item or table row that holds line: the
// lines around it up to a blank line or the start of another block. A table row is always a block by itself.
func (t *blockText) block(line int) (lo, hi int) {
	lo, hi = line, line
	blank := func(n int) bool { return len(bytes.TrimSpace(t.lines[n-1])) == 0 }
	row := func(n int) bool { return bytes.HasPrefix(bytes.TrimLeft(t.lines[n-1], " \t"), []byte("|")) }
	if row(line) {
		return lo, hi
	}
	for lo > 1 && !startsBlock(t.lines[lo-1]) && !blank(lo-1) && !row(lo-1) {
		lo--
	}
	for hi < len(t.lines) && !blank(hi+1) && !startsBlock(t.lines[hi]) {
		hi++
	}
	return lo, hi
}

// spanIn returns the byte range of link l inside block, which starts at byte blockStart of the document: its stored
// range when that holds the link's raw text, else the first place the raw text is written.
func spanIn(block string, blockStart int, l *store.LinkRecord) (lifecycle.Span, bool) {
	if s, e := l.StartByte-blockStart, l.EndByte-blockStart; s >= 0 && e > s && e <= len(block) && (l.Raw == "" || strings.Contains(block[s:e], l.Raw) || strings.Contains(l.Raw, block[s:e])) {
		return lifecycle.Span{Start: s, End: e}, true
	}
	if l.Raw != "" {
		if s := strings.Index(block, l.Raw); s >= 0 {
			return lifecycle.Span{Start: s, End: s + len(l.Raw)}, true
		}
	}
	// Last, the destination as written: "[any text](target)".
	if l.TargetPath != "" {
		if at := strings.Index(block, "]("+l.TargetPath); at >= 0 {
			s := strings.LastIndexByte(block[:at], '[')
			e := strings.IndexByte(block[at:], ')')
			if s >= 0 && e >= 0 {
				return lifecycle.Span{Start: s, End: at + e + 1}, true
			}
		}
	}
	return lifecycle.Span{}, false
}

// leadingNumber is the number a file name starts with ("0010" for docs/decisions/0010-mvp-first.md), or "".
func leadingNumber(p string) string {
	base := p[strings.LastIndexByte(p, '/')+1:]
	i := 0
	for i < len(base) && base[i] >= '0' && base[i] <= '9' {
		i++
	}
	return base[:i]
}

// supersededBy returns, for every document some relation (or an unresolved ADR status) says was superseded, the
// Supersession the pure engine reads: the preferred source, then the superseding document's path.
func supersededBy(rels []lifecycle.Relation, adrOnly map[string]bool, byUID map[string]*store.SnapshotDocumentRecord) map[string]*lifecycle.Supersession {
	out := map[string]*lifecycle.Supersession{}
	best := map[string]*lifecycle.Relation{}
	rank := func(s lifecycle.Source) int {
		return slices.Index([]lifecycle.Source{lifecycle.SourceFrontmatter, lifecycle.SourceADR, lifecycle.SourceLink}, s)
	}
	for i := range rels {
		r := &rels[i]
		if r.Newer == "" || r.Older == "" || r.Newer == r.Older || byUID[r.Newer] == nil {
			continue
		}
		old, ok := best[r.Older]
		if !ok || cmp.Or(cmp.Compare(rank(r.Source), rank(old.Source)), strings.Compare(byUID[r.Newer].Path.String(), byUID[old.Newer].Path.String())) < 0 {
			best[r.Older] = r
		}
	}
	for older, r := range best {
		out[older] = &lifecycle.Supersession{By: byUID[r.Newer].Path.String(), Source: r.Source}
	}
	for doc := range adrOnly {
		if _, ok := out[doc]; !ok {
			out[doc] = &lifecycle.Supersession{Source: lifecycle.SourceADR}
		}
	}
	return out
}

// lifecycleFindingsEngine is the L2 finding producer of the lifecycle package (rule
// lifecycle.plan_probably_completed@1): it emits one info candidate per plan the L1 engine completed by the
// completion rule, with the task counts and the last-change commit as evidence. Its name has no dot: engine names
// are lower-case identifiers.
type lifecycleFindingsEngine struct{}

// Spec implements Engine.
func (lifecycleFindingsEngine) Spec() engine.Spec {
	return engine.Spec{
		Name: "lifecycle_findings", Pack: engine.PackCore, Version: 1, Layer: engine.L2,
		Reads: []engine.Column{
			"snapshots.kind", "snapshots.tip_commit_id", "commits.oid", "commits.subject", "commits.committer_time",
			"snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
			"snapshot_documents.last_changed_commit_id", "snapshot_documents.intent",
			"snapshot_documents.lifecycle_base", "snapshot_documents.lifecycle_base_basis",
			"contents.tasks_total", "contents.tasks_checked",
		},
		Writes: []engine.Column{engine.CandidatesColumn(lifecycle.RulePlanCompleted)},
		Rules:  []engine.RuleID{lifecycle.RulePlanCompleted},
	}
}

// Run implements Engine.
func (lifecycleFindingsEngine) Run(ctx context.Context, env *Env) error {
	if env.Documents == nil || env.Contents == nil || env.Index == nil || env.Scores == nil || env.Candidates == nil {
		return fmt.Errorf("%w: lifecycle_findings needs the Index, Documents, Contents, Scores and Candidates", ErrInput)
	}
	b, err := newLifecycleBuild(ctx, env)
	if err != nil {
		return err
	}
	// The L1 engine's own output, read back through the score store (the snapshot_documents columns it wrote).
	class, err := pageAll(func(p store.Page) ([]store.DocClassification, store.Cursor, error) {
		return env.Scores.Classifications(ctx, env.Key, p)
	})
	if err != nil {
		return fmt.Errorf("lifecycle_findings: classifications: %w", err)
	}
	completed := map[core.DocUID]bool{}
	for i := range class {
		completed[class[i].Doc] = class[i].LifecycleBase == lifecycle.Completed && class[i].LifecycleBaseBasis == lifecycle.BasisPlanCompletion
	}
	for i := range b.docs {
		d := &b.docs[i]
		if !completed[d.Doc] {
			continue
		}
		c, err := b.content(d.Content)
		if err != nil {
			return err
		}
		plan, err := b.plan(d, c)
		if err != nil {
			return err
		}
		cand, err := planCompletedCandidate(b, d, plan)
		if err != nil {
			return err
		}
		if err := env.Candidates.Emit(cand); err != nil {
			return fmt.Errorf("lifecycle_findings: emit: %w", err)
		}
	}
	return nil
}

func planCompletedCandidate(b *lifecycleBuild, d *store.SnapshotDocumentRecord, plan lifecycle.Plan) (engine.Candidate, error) {
	completion, _ := lifecycle.Completion(plan.TasksTotal, plan.TasksChecked)
	days := plan.DaysUnchanged()
	counts, err := json.Marshal(map[string]any{
		"tasks_total": plan.TasksTotal, "tasks_checked": plan.TasksChecked, "completion": completion,
	}, json.Deterministic(true))
	if err != nil {
		return engine.Candidate{}, err
	}
	when, err := json.Marshal(map[string]any{
		"committed_at": plan.LastChangedAt, "tip_committed_at": plan.TipAt, "days_unchanged": days,
	}, json.Deterministic(true))
	if err != nil {
		return engine.Candidate{}, err
	}
	subject := ""
	if last, err := b.commit(d.LastChanged); err != nil {
		return engine.Candidate{}, err
	} else if last != nil {
		subject = last.Commit.Subject
	}
	values := map[string]string{
		"path": d.Path.String(), "checked": strconv.Itoa(plan.TasksChecked), "total": strconv.Itoa(plan.TasksTotal),
		"days": strconv.Itoa(days),
	}
	rule := lifecycle.Rules()[0]
	title, err := engine.RenderTemplate(rule.TitleTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	fix, err := engine.RenderTemplate(rule.FixPromptTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	summary, err := engine.RenderTemplate(rule.SummaryTemplate, values)
	if err != nil {
		return engine.Candidate{}, err
	}
	return engine.Candidate{
		Rule:    lifecycle.RulePlanCompleted,
		Subject: engine.Subject{Kind: engine.NodeDoc, ID: d.Doc.String(), Path: d.Path.String()},
		// The document uid, so the finding follows the document across renames.
		SubjectKey: d.Doc.String(), EvidenceKey: "plan_completed",
		Evidence: []engine.Evidence{
			{
				Kind: engine.EvidenceLocation, Path: d.Path.String(), ContentOID: d.Content.String(),
				Excerpt: fmt.Sprintf("%d of %d tasks checked", plan.TasksChecked, plan.TasksTotal), Detail: jsontext.Value(counts),
			},
			{
				Kind: engine.EvidenceCommitMessage, Path: d.Path.String(), CommitOID: d.LastChanged.String(),
				Excerpt: truncateRunes(subject, engine.MaxExcerpt), Detail: jsontext.Value(when),
			},
		},
		Severity: engine.Info, Basis: engine.Observed, Title: title,
		Explanation: engine.Explanation{Summary: summary, Suggestion: "Archive the plan or mark it completed."},
		FixPrompt:   fix,
	}, nil
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}
