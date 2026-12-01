package reader

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
)

// docTree is a converted document, cached per content oid.
type docTree struct {
	oid   string
	text  []byte
	li    *lineIndex
	tree  *Tree
	sizes []int // encoded size of each top-level block
	head  int   // encoded size of the anchors and the frontmatter
}

// textOf is the current text of a document: the committed file, plus the note an agent keeps rewriting at the end
// of the telltale document (demo.timer edits), or the blob_unavailable error when the world keeps no text.
func (a *Area) textOf(d *world.Doc) ([]byte, error) {
	src, err := a.w.Source(d.ID)
	if err != nil {
		if errors.Is(err, world.ErrNoSource) {
			return nil, appErr(gen.PlumbCodeBlobUnavailable, "error.blob_unavailable", "the text of "+d.Path+" is not available in the demo", map[string]string{"path": d.Path})
		}
		return nil, err
	}
	if d == a.telltale && a.edits > 0 {
		src = append(bytes.Clone(src), fmt.Sprintf("\n_Agent note: revised %d times during this session._\n", a.edits)...)
	}
	return src, nil
}

func (a *Area) resolverOf(repoID string) *Resolver {
	r := a.resolvers[repoID]
	if r == nil {
		r = NewResolver(a.w, repoID, codeFiles(), func(p string) (map[string]bool, bool) { return a.anchorsOf(repoID, p) })
		a.resolvers[repoID] = r
	}
	return r
}

var (
	headingLineRe = regexp.MustCompile(`^ {0,3}#{1,6}[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)
	customIDRe    = regexp.MustCompile(`\s*\{#([^}\s]+)\}\s*$`)
)

// anchorsOf lists the anchors of a document by scanning its headings, without converting it.
func (a *Area) anchorsOf(repoID, p string) (map[string]bool, bool) {
	key := repoID + "\x00" + p
	if set, ok := a.anchors[key]; ok {
		return set, set != nil
	}
	d, ok := a.w.DocByPath(repoID, p)
	if !ok || d.Source == "" {
		a.anchors[key] = nil
		return nil, false
	}
	src, err := a.w.Source(d.ID)
	if err != nil {
		a.anchors[key] = nil
		return nil, false
	}
	set := map[string]bool{}
	sl := newSlugger()
	fence := false
	for line := range strings.SplitSeq(string(src), "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
			continue
		}
		if fence {
			continue
		}
		m := headingLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		title := m[1]
		if c := customIDRe.FindStringSubmatch(title); c != nil {
			set[c[1]] = true
			title = customIDRe.ReplaceAllString(title, "")
		}
		set[sl.next(title)] = true
	}
	a.anchors[key] = set
	return set, true
}

// treeOf converts (or fetches) the document's render tree.
func (a *Area) treeOf(d *world.Doc) (*docTree, error) {
	text, err := a.textOf(d)
	if err != nil {
		return nil, err
	}
	oid := blobOID(text)
	key := d.ID + "\x00" + oid
	if t, ok := a.trees[key]; ok {
		return t, nil
	}
	tree, err := Convert(text, &Env{DocUID: d.ID, DocPath: d.Path, Resolver: a.resolverOf(d.RepoID)})
	if err != nil {
		return nil, err
	}
	t := &docTree{oid: oid, text: text, li: newLineIndex(text), tree: tree, sizes: make([]int, len(tree.Blocks))}
	for i := range tree.Blocks {
		b, err := json.Marshal(&tree.Blocks[i])
		if err != nil {
			return nil, err
		}
		t.sizes[i] = len(b) + 1
	}
	head, err := json.Marshal(struct {
		F *gen.RenderFrontmatter `json:"frontmatter,omitzero"`
		A []gen.RenderAnchor     `json:"anchors"`
	}{tree.Frontmatter, tree.Anchors})
	if err != nil {
		return nil, err
	}
	t.head = len(head)
	for k := range a.trees { // keep only the current content of each document
		if strings.HasPrefix(k, d.ID+"\x00") {
			delete(a.trees, k)
		}
	}
	a.trees[key] = t
	return t, nil
}

// DocumentsRender implements gen.ReaderHandlers.
func (a *Area) DocumentsRender(_ context.Context, _ *gen.Principal, p *gen.DocumentsRenderParams) (*gen.RenderPage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	if _, err := a.live(d); err != nil {
		return nil, err
	}
	if d.SourceOnly {
		return nil, invalid("the document is over 2 MB: read it in source mode (documents.source)")
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	dt, err := a.treeOf(d)
	if err != nil {
		return nil, err
	}
	if p.ContentOid != "" && p.ContentOid != dt.oid {
		return nil, appErr(gen.PlumbCodeStaleSnapshot, "error.stale_snapshot", "the document changed: render it again", map[string]string{"content_oid": dt.oid})
	}
	start, n, err := pageParams(p.Cursor, p.Limit, renderDefault, renderMax)
	if err != nil {
		return nil, err
	}
	blocks := dt.tree.Blocks
	if start > len(blocks) {
		return nil, invalid("cursor is beyond the end of the document")
	}
	page := &gen.RenderPage{
		DocUID: d.ID, ContentOid: dt.oid, RendererVersion: RendererVersion, Anchors: []gen.RenderAnchor{},
		TotalBlocks: int64(len(blocks)), Meta: m,
	}
	budget := pageBytes - 1024
	if start == 0 {
		page.Frontmatter, page.Anchors = dt.tree.Frontmatter, dt.tree.Anchors
		budget -= dt.head
	}
	end := start
	for end < len(blocks) && end-start < n && (end == start || budget >= dt.sizes[end]) {
		budget -= dt.sizes[end]
		end++
	}
	page.Blocks = blocks[start:end]
	if page.Blocks == nil {
		page.Blocks = []gen.RenderBlock{}
	}
	page.NextCursor = nextCursor(start, end-start, len(blocks))
	return page, nil
}

// DocumentsSource implements gen.ReaderHandlers.
func (a *Area) DocumentsSource(_ context.Context, _ *gen.Principal, p *gen.DocumentsSourceParams) (*gen.SourcePage, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	if _, err := a.live(d); err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	text, err := a.textOf(d)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, sourceDefault, sourceMax)
	if err != nil {
		return nil, err
	}
	li := newLineIndex(text)
	total := li.lines()
	if start > total {
		return nil, invalid("cursor is beyond the end of the document")
	}
	size := int64(len(text))
	if d.SourceOnly {
		size = d.Bytes
	}
	page := &gen.SourcePage{DocUID: d.ID, ContentOid: blobOID(text), Lines: []gen.SourceLine{}, TotalLines: int64(total), SizeBytes: size, Meta: m}
	end := min(start+n, total)
	for i := start; i < end; i++ {
		s := li.starts[i]
		page.Lines = append(page.Lines, gen.SourceLine{Number: int64(i + 1), StartOffset: int64(s), Text: string(text[s:li.lineEnd(s)])})
	}
	page.NextCursor = nextCursor(start, end-start, total)
	return page, nil
}

// tree walking

func blockChildren(b *gen.RenderBlock) [][]gen.RenderBlock {
	switch v := b.Data.(type) {
	case *gen.RenderBlockquote:
		return [][]gen.RenderBlock{v.Children}
	case *gen.RenderCallout:
		return [][]gen.RenderBlock{v.Children}
	case *gen.RenderDetails:
		return [][]gen.RenderBlock{v.Children}
	case *gen.RenderFootnoteDefinition:
		return [][]gen.RenderBlock{v.Children}
	case *gen.RenderList:
		out := make([][]gen.RenderBlock, len(v.Items))
		for i := range v.Items {
			out[i] = v.Items[i].Children
		}
		return out
	}
	return nil
}

// blockInlines are the inline runs a block holds directly.
func blockInlines(b *gen.RenderBlock) [][]gen.RenderInline {
	switch v := b.Data.(type) {
	case *gen.RenderHeading:
		return [][]gen.RenderInline{v.Inlines}
	case *gen.RenderParagraph:
		return [][]gen.RenderInline{v.Inlines}
	case *gen.RenderCallout:
		return [][]gen.RenderInline{v.Title}
	case *gen.RenderDetails:
		return [][]gen.RenderInline{v.Summary}
	case *gen.RenderTable:
		var out [][]gen.RenderInline
		for i := range v.Header {
			out = append(out, v.Header[i].Inlines)
		}
		for i := range v.Rows {
			for j := range v.Rows[i].Cells {
				out = append(out, v.Rows[i].Cells[j].Inlines)
			}
		}
		return out
	}
	return nil
}

func walkBlocks(bs []gen.RenderBlock, fn func(*gen.RenderBlock)) {
	for i := range bs {
		fn(&bs[i])
		for _, kids := range blockChildren(&bs[i]) {
			walkBlocks(kids, fn)
		}
	}
}

func inlineChildren(in *gen.RenderInline) []gen.RenderInline {
	switch v := in.Data.(type) {
	case *gen.RenderSpan:
		return v.Children
	case *gen.RenderLink:
		return v.Children
	case *gen.RenderHtmlInline:
		return v.Children
	}
	return nil
}

func walkInlines(ins []gen.RenderInline, fn func(*gen.RenderInline)) {
	for i := range ins {
		fn(&ins[i])
		walkInlines(inlineChildren(&ins[i]), fn)
	}
}

// leafAt is the innermost block that covers line.
func leafAt(bs []gen.RenderBlock, line int64) *gen.RenderBlock {
	for i := range bs {
		b := &bs[i]
		if b.Range.StartLine > line || b.Range.EndLine < line {
			continue
		}
		for _, kids := range blockChildren(b) {
			if inner := leafAt(kids, line); inner != nil {
				return inner
			}
		}
		return b
	}
	return nil
}

// lineRange is the range of line (1-based) of the document, clipped to the block that holds it.
func (t *docTree) lineRange(line int64, b *gen.RenderBlock) gen.SourceRange {
	ls := t.li.starts[line-1]
	s := max(t.li.firstNonSpace(ls), int(b.Range.StartOffset))
	e := min(t.li.lineEnd(ls), int(b.Range.EndOffset))
	return t.li.rng(s, max(e, s))
}

// claims and findings of a doc

func claimStatusOf(s string) gen.ClaimStatus {
	if s == world.ClaimAIUnchk {
		return gen.ClaimStatusAiUnchecked
	}
	return gen.ClaimStatus(s)
}

// claimStatus is what the reader shows for c: the world's status, reset to supported by a Verify, or refuted.
func (a *Area) claimStatus(c *world.Claim) gen.ClaimStatus {
	if s := a.claims[c.ID]; s != nil && s.refutation != nil {
		return gen.ClaimStatusRefuted
	}
	st := claimStatusOf(c.Status)
	if a.docs[c.DocID] != nil && a.docs[c.DocID].pinsReset {
		if st == gen.ClaimStatusEvidenceChanged || st == gen.ClaimStatusContradicted || st == gen.ClaimStatusUnsupported || st == gen.ClaimStatusCertaintyEscalation {
			return gen.ClaimStatusSupported
		}
	}
	return st
}

func (a *Area) claimsOf(docUID string) []*world.Claim {
	var out []*world.Claim
	for i := range a.w.Claims {
		if a.w.Claims[i].DocID == docUID {
			out = append(out, &a.w.Claims[i])
		}
	}
	return out
}

func (a *Area) openFindings(docUID string) []*world.Finding {
	var out []*world.Finding
	for i := range a.w.Findings {
		f := &a.w.Findings[i]
		if f.SubjectID == docUID && (f.State == world.StateSuspected || f.State == world.StateConfirmed) && !a.h.Judgments().Hidden(f.ID) {
			out = append(out, f)
		}
	}
	return out
}

func overlayBasis(s string) gen.Basis {
	if b := gen.Basis(s); b.Known() {
		return b
	}
	return gen.BasisInferred
}

func resolved(s gen.LinkStatus) bool {
	return s == gen.LinkStatusOk || s == gen.LinkStatusOkNotCheckedOut
}

// refHit is a living reference in the tree: a link, image, wikilink or mention with its resolution.
type refHit struct {
	blockID string
	rng     gen.SourceRange
	res     gen.LinkResolution
	label   string
	mention gen.MentionKind // set for inline code and mention inlines
	link    bool            // a link, image or wikilink written as such
}

// references lists the living references of a tree, in document order; external links are not references.
func references(blocks []gen.RenderBlock) []*refHit {
	var out []*refHit
	walkBlocks(blocks, func(b *gen.RenderBlock) {
		for _, run := range blockInlines(b) {
			walkInlines(run, func(in *gen.RenderInline) {
				h := &refHit{blockID: b.ID, rng: in.Range}
				switch v := in.Data.(type) {
				case *gen.RenderInlineCode:
					if v.Mention == nil {
						return
					}
					h.res, h.label, h.mention = v.Mention.Resolution, v.Text, v.Mention.MentionKind
				case *gen.RenderLink:
					h.res, h.label, h.link = v.Resolution, v.RawTarget, true
				case *gen.RenderImage:
					h.res, h.label, h.link = v.Resolution, v.RawSrc, true
				case *gen.RenderWikilink:
					h.res, h.label, h.link = v.Resolution, v.Text, true
				case *gen.RenderMention:
					h.res, h.label, h.mention = v.Resolution, v.Text, v.MentionKind
				default:
					return
				}
				if h.res.Status != gen.LinkStatusExternalUnchecked {
					out = append(out, h)
				}
			})
		}
	})
	return out
}

// overlaysOf builds every overlay of the document, sorted by position.
func (a *Area) overlaysOf(d *world.Doc, dt *docTree) []gen.ReaderOverlay {
	out := []gen.ReaderOverlay{}
	if len(dt.tree.Blocks) == 0 {
		return out
	}
	for _, c := range a.claimsOf(d.ID) {
		line := int64(max(c.Line, 1))
		if int(line) > dt.li.lines() {
			continue
		}
		b := leafAt(dt.tree.Blocks, line)
		if b == nil {
			continue
		}
		st := a.claimStatus(c)
		basis := overlayBasis(c.Basis)
		if st == gen.ClaimStatusRefuted {
			basis = gen.BasisJudged
		}
		out = append(out, gen.ReaderOverlay{OverlayKind: gen.OverlayKindClaim, BlockID: b.ID, Range: dt.lineRange(line, b), Basis: basis, ClaimID: c.ID, ClaimStatus: st, Label: c.Label})
	}
	for _, f := range a.openFindings(d.ID) {
		line := int64(max(f.SubjectLine, 1))
		if int(line) > dt.li.lines() {
			continue
		}
		b := leafAt(dt.tree.Blocks, line)
		if b == nil {
			continue
		}
		out = append(out, gen.ReaderOverlay{OverlayKind: gen.OverlayKindFinding, BlockID: b.ID, Range: dt.lineRange(line, b), Basis: overlayBasis(f.Basis), FindingID: f.ID, Severity: gen.Severity(f.Severity)})
	}
	for _, h := range references(dt.tree.Blocks) {
		r := h.res
		out = append(out, gen.ReaderOverlay{OverlayKind: gen.OverlayKindReference, BlockID: h.blockID, Range: h.rng, Basis: gen.BasisObserved, Resolution: &r, Resolved: resolved(r.Status), Label: h.label})
	}
	kindRank := map[gen.OverlayKind]int{gen.OverlayKindClaim: 0, gen.OverlayKindFinding: 1, gen.OverlayKindReference: 2}
	slices.SortStableFunc(out, func(x, y gen.ReaderOverlay) int {
		if x.Range.StartOffset != y.Range.StartOffset {
			return int(x.Range.StartOffset - y.Range.StartOffset)
		}
		return kindRank[x.OverlayKind] - kindRank[y.OverlayKind]
	})
	return out
}

// DocumentsOverlays implements gen.ReaderHandlers.
func (a *Area) DocumentsOverlays(_ context.Context, _ *gen.Principal, p *gen.DocumentsOverlaysParams) (*gen.DocumentOverlays, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	if _, err := a.live(d); err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, overlaysDefault, overlaysMax)
	if err != nil {
		return nil, err
	}
	res := &gen.DocumentOverlays{DocUID: d.ID, Overlays: []gen.ReaderOverlay{}, Meta: m}
	if d.SourceOnly || d.Empty {
		res.ContentOid = a.oidOrEmpty(d)
		return res, nil
	}
	dt, err := a.treeOf(d)
	if err != nil {
		return nil, err
	}
	all := a.overlaysOf(d, dt)
	if start > len(all) {
		return nil, invalid("cursor is beyond the end of the overlays")
	}
	end := min(start+n, len(all))
	res.ContentOid, res.Overlays, res.NextCursor = dt.oid, all[start:end], nextCursor(start, end-start, len(all))
	return res, nil
}

func (a *Area) oidOrEmpty(d *world.Doc) string {
	if text, err := a.textOf(d); err == nil {
		return blobOID(text)
	}
	return blobOID(nil)
}

// ClaimsGet implements gen.ReaderHandlers.
func (a *Area) ClaimsGet(_ context.Context, _ *gen.Principal, p *gen.ClaimsGetParams) (*gen.ClaimDetail, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.w.Claim(p.ClaimID)
	if !ok {
		return nil, notFound("claim", p.ClaimID)
	}
	d, _ := a.w.Doc(c.DocID)
	if _, err := a.live(d); err != nil {
		return nil, err
	}
	m, err := a.meta(c.RepoID)
	if err != nil {
		return nil, err
	}
	dt, err := a.treeOf(d)
	if err != nil {
		return nil, err
	}
	line := int64(max(c.Line, 1))
	if int(line) > dt.li.lines() {
		return nil, notFound("claim", p.ClaimID)
	}
	b := leafAt(dt.tree.Blocks, line)
	if b == nil {
		return nil, notFound("claim", p.ClaimID)
	}
	st := a.claimStatus(c)
	strength := gen.AssertionStrengthAsserted
	if c.Epistemic != "asserted" {
		strength = gen.AssertionStrengthHedged
	}
	res := &gen.ClaimDetail{
		ClaimID: c.ID, DocUID: d.ID, BlockID: b.ID, Range: dt.lineRange(line, b), Text: c.Text, Status: st, Strength: strength,
		SupportedBy: []gen.EvidenceRef{}, WhatChanged: []gen.ChangeFact{}, ChangedHunks: []gen.DiffHunk{},
		Actions: []gen.ClaimActionMapping{
			{Action: gen.ClaimActionStillTrue, Sets: gen.FindingJudgmentVerifiedCorrect},
			{Action: gen.ClaimActionWrongNow, Sets: gen.FindingJudgmentConfirmed},
			{Action: gen.ClaimActionDescribesPast, Sets: gen.FindingJudgmentHistorical},
		},
		RefutationPrefill: gen.RefutationPrefill{Subject: c.Subject, Predicate: c.Predicate, Object: c.Object},
		Meta:              m,
	}
	if strength == gen.AssertionStrengthHedged {
		res.Hedge = c.Epistemic
		if c.Label != "" {
			res.Hedge = c.Label
		}
	}
	changedBase := c.Status == world.ClaimChanged && (a.docs[d.ID] == nil || !a.docs[d.ID].pinsReset)
	for i := range c.Evidence {
		e := &c.Evidence[i]
		ref := evidenceRef(e)
		if commit, hit := a.changed[c.RepoID+"\x00"+e.Path]; hit && e.Path != "" {
			ref.ChangedSinceVerified = true
			res.WhatChanged = append(res.WhatChanged, gen.ChangeFact{Text: e.Path + " changed in " + shortHash(commit), Basis: gen.BasisObserved})
			if h, ok := a.hunk(c.RepoID, e.Path, commit); ok {
				res.ChangedHunks = append(res.ChangedHunks, h)
			}
		} else if changedBase && e.Kind == "file" {
			ref.ChangedSinceVerified = true
		}
		res.SupportedBy = append(res.SupportedBy, ref)
	}
	if changedBase {
		res.WhatChanged = append([]gen.ChangeFact{{Text: c.Reason, Basis: overlayBasis(c.Basis)}}, res.WhatChanged...)
	}
	if c.AI != nil {
		res.AiRead = &gen.HypothesisLine{
			Text: c.AI.Text, Model: c.AI.Model, PromptVersion: c.AI.PromptVersion, InputHash: c.AI.InputHash, GeneratedAt: c.AI.At.UTC(),
			OnDevice: strings.HasPrefix(c.AI.Model, "apple-foundation"), Evidence: res.SupportedBy,
		}
	}
	if len(c.FindingIDs) > 0 {
		res.FindingID = c.FindingIDs[0]
	}
	if c.Label != "" {
		res.EpistemicLabel = &gen.EpistemicLabel{RepoLabel: c.Label, MapsTo: strength}
	}
	if st == gen.ClaimStatusRefuted {
		res.Refutation = a.refutationOf(c)
	}
	if lock := a.lockOf(d); lock != nil {
		res.LastVerified = &gen.VerificationStamp{Commit: lock.commit, VerifiedAt: lock.at, By: lock.by}
	}
	return res, nil
}

func evidenceRef(e *world.Evidence) gen.EvidenceRef {
	kind := gen.EvidenceKindFact
	switch e.Kind {
	case "file":
		kind = gen.EvidenceKindFile
	case "doc":
		kind = gen.EvidenceKindDocument
	case "commit":
		kind = gen.EvidenceKindCommit
	case "ledger":
		kind = gen.EvidenceKindVerification
	}
	ref := gen.EvidenceRef{Kind: kind, Label: e.Text, Basis: overlayBasis(e.Basis), Path: e.Path, Commit: e.Commit}
	if e.Line > 0 {
		ref.LineStart, ref.LineEnd = int64(e.Line), int64(e.Line)
	}
	return ref
}

// refutationOf is the refutation of a claim: the one this session recorded, else the ledger's.
func (a *Area) refutationOf(c *world.Claim) *gen.RefutationInfo {
	if s := a.claims[c.ID]; s != nil && s.refutation != nil {
		r := s.refutation
		return &gen.RefutationInfo{Reason: r.reason, CorrectStatement: r.correct, By: r.by, At: r.at}
	}
	for i := range a.w.Judgments {
		j := &a.w.Judgments[i]
		if j.Kind == "refutation" && j.DocID == c.DocID {
			return &gen.RefutationInfo{Reason: j.Note, By: actorInfo(&j.Actor), At: j.At.UTC()}
		}
	}
	return &gen.RefutationInfo{Reason: c.Reason, By: gen.ActorInfo{Kind: gen.ActorKindSystem, Name: "the ledger"}, At: a.w.Manifest.AsOf}
}

// CodePeek implements gen.ReaderHandlers.
func (a *Area) CodePeek(_ context.Context, _ *gen.Principal, p *gen.CodePeekParams) (*gen.CodePeek, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	r, ok := a.w.Repo(p.Scope.RepoID)
	if !ok {
		return nil, notFound("repo", p.Scope.RepoID)
	}
	if r.Access == world.AccessLost {
		return nil, repoMissing(r)
	}
	m, err := a.meta(r.ID)
	if err != nil {
		return nil, err
	}
	if p.Path == "" && p.Symbol == "" {
		return nil, invalid("code.peek needs a path or a symbol")
	}
	file, text := p.Path, []byte(nil)
	if file != "" {
		text = a.fileText(r.ID, file)
	} else {
		for _, f := range codeFiles() {
			if t, _ := codeText(f); symbolLine(t, p.Symbol) > 0 {
				file, text = f, t
				break
			}
		}
	}
	if text == nil {
		return nil, appErr(gen.PlumbCodeBlobUnavailable, "error.blob_unavailable", "the text of "+file+" is not available in the demo", map[string]string{"path": file})
	}
	li := newLineIndex(text)
	total := li.lines()
	first, last := 1, min(total, 24)
	if p.LineRange != nil {
		if p.LineRange.Start < 1 || p.LineRange.End < p.LineRange.Start {
			return nil, invalid("line_range is empty")
		}
		first, last = int(p.LineRange.Start), min(int(p.LineRange.End), total)
	} else if p.Symbol != "" {
		n := symbolLine(text, p.Symbol)
		first, last = max(n-2, 1), min(n+5, total)
	}
	if first > total {
		return nil, invalid("line_range is past the end of " + file)
	}
	res := &gen.CodePeek{
		Path: file, Symbol: p.Symbol, ContentOid: blobOID(text), ChangedHunks: []gen.DiffHunk{}, Meta: m,
		Lines: gen.CodeLines{Path: file, StartLine: int64(first), Lines: []string{}, Language: language(file)},
	}
	for i := first; i <= last; i++ {
		res.Lines.Lines = append(res.Lines.Lines, string(text[li.starts[i-1]:li.lineEnd(li.starts[i-1])]))
	}
	if commit, hit := a.changed[r.ID+"\x00"+file]; hit {
		if h, ok := a.hunk(r.ID, file, commit); ok {
			res.ChangedHunks = append(res.ChangedHunks, h)
		}
	}
	return res, nil
}

// fileText is the text the demo keeps for a file of a repository: a document of the reader set or embedded code.
func (a *Area) fileText(repoID, p string) []byte {
	if d, ok := a.w.DocByPath(repoID, p); ok && d.Source != "" {
		if t, err := a.textOf(d); err == nil {
			return t
		}
		return nil
	}
	if t, ok := codeText(p); ok {
		return t
	}
	return nil
}

// hunk is the one-line change demo.changeFile makes to a file: a note appended after the last line.
func (a *Area) hunk(repoID, file, commit string) (gen.DiffHunk, bool) {
	text := a.fileText(repoID, file)
	if text == nil {
		return gen.DiffHunk{}, false
	}
	n := int64(newLineIndex(text).lines())
	return gen.DiffHunk{OldStart: n, OldLines: 1, NewStart: n, NewLines: 2, Lines: []gen.DiffLine{
		{Op: gen.DiffOpContext, Text: lastLine(text)},
		{Op: gen.DiffOpAdded, Text: "// changed in demo commit " + shortHash(commit)},
	}}, true
}

func lastLine(text []byte) string {
	t := strings.TrimRight(string(text), "\n")
	if _, last, found := strings.CutLast(t, "\n"); found {
		return last
	}
	return t
}
