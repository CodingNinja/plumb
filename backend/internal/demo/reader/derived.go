package reader

import (
	"context"
	"fmt"
	"hash/fnv"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/engines/probable"
	"plumb.app/backend/internal/protocol/gen"
)

// connections

func connectionKind(kind string) gen.ConnectionKind {
	if kind == world.LinkKindMention {
		return gen.ConnectionKindMention
	}
	return gen.ConnectionKindLink
}

// edges lists the connections of d in the direction dir ("in", "out" or "both"): the world's link rows, the
// references of the converted document, and the supersedes relation.
func (a *Area) edges(d *world.Doc, dir string) []gen.Connection {
	var out []gen.Connection
	seen := map[string]bool{}
	add := func(c gen.Connection) {
		key := fmt.Sprintf("%s|%s|%s|%s|%s|%s", c.Direction, c.Kind, docKey(c.Doc), c.Path, c.Symbol, c.URL)
		if !seen[key] {
			seen[key] = true
			out = append(out, c)
		}
	}
	if dir != "in" {
		for i := range a.w.Links {
			l := &a.w.Links[i]
			if l.FromDoc != d.ID {
				continue
			}
			c := gen.Connection{Direction: gen.EdgeDirectionOut, Kind: connectionKind(l.Kind), Tier: gen.RelationshipTierDirect, Basis: gen.BasisObserved, Status: statusOf(l.Status), Label: l.Text}
			switch {
			case l.ToDoc != "":
				if t, ok := a.w.Doc(l.ToDoc); ok {
					r := docRef(t)
					c.Doc, c.TargetKind, c.Path = &r, gen.TargetKindDocument, t.Path
				}
			case l.Status == world.LinkExternal:
				c.TargetKind, c.URL = gen.TargetKindURL, l.Target
			case l.Kind == world.LinkKindMention && !strings.ContainsAny(l.Target, "/."):
				c.TargetKind, c.Symbol = gen.TargetKindSymbol, l.Target
			default:
				c.TargetKind, c.Path = gen.TargetKindFile, firstNonEmpty(l.Resolved, l.Target)
			}
			add(c)
		}
		if d.Source != "" && !d.SourceOnly {
			if dt, err := a.treeOf(d); err == nil {
				for _, h := range references(dt.tree.Blocks) {
					c := gen.Connection{Direction: gen.EdgeDirectionOut, Kind: gen.ConnectionKindLink, Tier: gen.RelationshipTierDirect, Basis: gen.BasisObserved, Status: h.res.Status, Label: h.label, Path: h.res.Path}
					if h.mention != "" {
						c.Kind = gen.ConnectionKindMention
					}
					switch {
					case h.res.DocUID != "":
						if t, ok := a.w.Doc(h.res.DocUID); ok {
							r := docRef(t)
							c.Doc, c.TargetKind, c.Path = &r, gen.TargetKindDocument, t.Path
						}
					case h.res.Symbol != "":
						c.TargetKind, c.Symbol, c.Path = gen.TargetKindSymbol, h.res.Symbol, ""
					case h.res.Path != "":
						c.TargetKind = gen.TargetKindFile
					default:
						continue
					}
					add(c)
				}
			}
		}
		if d.Authority.SupersedBy != "" {
			if t, ok := a.w.Doc(d.Authority.SupersedBy); ok {
				r := docRef(t)
				add(gen.Connection{
					Direction: gen.EdgeDirectionOut, Kind: gen.ConnectionKindSupersedes, Tier: gen.RelationshipTierStructural, Basis: overlayBasis(d.Authority.Basis),
					TargetKind: gen.TargetKindDocument, Doc: &r, Path: t.Path, Status: gen.LinkStatusOk, Label: "superseded by " + t.Title,
				})
			}
		}
	}
	if dir != "out" {
		for i := range a.w.Links {
			l := &a.w.Links[i]
			if l.ToDoc != d.ID || l.FromDoc == d.ID {
				continue
			}
			if from, ok := a.w.Doc(l.FromDoc); ok {
				r := docRef(from)
				add(gen.Connection{
					Direction: gen.EdgeDirectionIn, Kind: connectionKind(l.Kind), Tier: gen.RelationshipTierDirect, Basis: gen.BasisObserved,
					TargetKind: gen.TargetKindDocument, Doc: &r, Path: from.Path, Status: statusOf(l.Status), Label: l.Text,
				})
			}
		}
		for i := range a.w.Docs {
			o := &a.w.Docs[i]
			if o.RepoID == d.RepoID && o.Authority.SupersedBy == d.ID {
				r := docRef(o)
				add(gen.Connection{
					Direction: gen.EdgeDirectionIn, Kind: gen.ConnectionKindSupersedes, Tier: gen.RelationshipTierStructural, Basis: overlayBasis(o.Authority.Basis),
					TargetKind: gen.TargetKindDocument, Doc: &r, Path: o.Path, Status: gen.LinkStatusOk, Label: "supersedes " + o.Title,
				})
			}
		}
	}
	slices.SortStableFunc(out, func(x, y gen.Connection) int {
		if x.Direction != y.Direction {
			return strings.Compare(string(y.Direction), string(x.Direction)) // out first
		}
		if x.Kind != y.Kind {
			return strings.Compare(string(x.Kind), string(y.Kind))
		}
		return strings.Compare(x.Path+x.Symbol+x.URL, y.Path+y.Symbol+y.URL)
	})
	return out
}

func docKey(r *gen.DocRef) string {
	if r == nil {
		return ""
	}
	return r.DocUID
}

func firstNonEmpty(xs ...string) string {
	for _, x := range xs {
		if x != "" {
			return x
		}
	}
	return ""
}

// DocumentsConnections implements gen.ReaderHandlers.
func (a *Area) DocumentsConnections(_ context.Context, _ *gen.Principal, p *gen.DocumentsConnectionsParams) (*gen.ConnectionsResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, connectionsDefault, connsMax)
	if err != nil {
		return nil, err
	}
	all := a.edges(d, string(p.Direction))
	if start > len(all) {
		return nil, invalid("cursor is beyond the end of the connections")
	}
	end := min(start+n, len(all))
	return &gen.ConnectionsResult{Edges: nonNil(all[start:end]), NextCursor: nextCursor(start, end-start, len(all)), Meta: m}, nil
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// history

// docChanges are the rows of d's history, newest first.
func (a *Area) docChanges(d *world.Doc) []world.DocChange {
	var rows []world.DocChange
	for i := range a.w.History.Changes {
		if a.w.History.Changes[i].DocID == d.ID {
			rows = append(rows, a.w.History.Changes[i])
		}
	}
	at := func(c *world.DocChange) int64 {
		if cm, ok := a.commit(c.Commit); ok {
			return cm.At.UnixNano()
		}
		return 0
	}
	slices.SortStableFunc(rows, func(x, y world.DocChange) int {
		ax, ay := at(&x), at(&y)
		switch {
		case ax > ay:
			return -1
		case ax < ay:
			return 1
		}
		return 0
	})
	return rows
}

func (a *Area) commit(hash string) (*world.Commit, bool) {
	for i := range a.w.History.Commits {
		if a.w.History.Commits[i].Hash == hash {
			return &a.w.History.Commits[i], true
		}
	}
	return nil, false
}

// DocumentsHistory implements gen.ReaderHandlers.
func (a *Area) DocumentsHistory(_ context.Context, _ *gen.Principal, p *gen.DocumentsHistoryParams) (*gen.HistoryResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, historyDefault, historyMax)
	if err != nil {
		return nil, err
	}
	rows := a.docChanges(d)
	if start > len(rows) {
		return nil, invalid("cursor is beyond the end of the history")
	}
	end := min(start+n, len(rows))
	total := 0
	if t, err := a.textOf(d); err == nil {
		total = newLineIndex(t).lines()
	}
	res := &gen.HistoryResult{Commits: []gen.HistoryCommit{}, NextCursor: nextCursor(start, end-start, len(rows)), Meta: m}
	for _, r := range rows[start:end] {
		cm, ok := a.commit(r.Commit)
		if !ok {
			continue
		}
		hc := gen.HistoryCommit{Commit: cm.Hash, Short: shortHash(cm.Hash), At: cm.At.UTC(), Actor: actorInfo(&cm.Actor), Agent: cm.Actor.Agent, Summary: cm.Subject, FromPath: r.From}
		for i := range a.w.Sessions {
			if slices.Contains(a.w.Sessions[i].Commits, cm.Hash) {
				hc.SessionID = a.w.Sessions[i].ID
				break
			}
		}
		h := fnv.New32a()
		_, _ = h.Write([]byte(cm.Hash + d.ID))
		x := int64(h.Sum32())
		switch r.Change {
		case "A":
			hc.Change, hc.LinesAdded = gen.CommitChangeAdded, int64(max(total, 1+int(x%40)))
		case "D":
			hc.Change, hc.LinesRemoved = gen.CommitChangeDeleted, 1+x%40
		case "R":
			hc.Change, hc.LinesAdded, hc.LinesRemoved = gen.CommitChangeRenamed, x%4, x%3
		default:
			hc.Change, hc.LinesAdded, hc.LinesRemoved = gen.CommitChangeModified, 1+x%24, (x/7)%12
		}
		res.Commits = append(res.Commits, hc)
	}
	return res, nil
}

// implementation

type implKey struct{ path, symbol string }

// implementationItems lists the files and symbols d discusses that exist, ranked by how often the document
// mentions them, optionally only for the section the heading anchor names.
func (a *Area) implementationItems(d *world.Doc, anchor string) []gen.ImplementationItem {
	type tally struct {
		n      int
		blocks []string
	}
	counts := map[implKey]*tally{}
	var order []implKey
	allowed := func(string) bool { return true }
	var refs []*refHit
	if d.Source != "" && !d.SourceOnly {
		if dt, err := a.treeOf(d); err == nil {
			refs = references(dt.tree.Blocks)
			if anchor != "" {
				allowed = a.sectionFilter(dt, anchor)
			}
		}
	} else {
		for i := range a.w.Links {
			l := &a.w.Links[i]
			if l.FromDoc == d.ID && l.Kind == world.LinkKindMention && l.Status == world.LinkOK {
				r := gen.LinkResolution{Status: gen.LinkStatusOk, Path: l.Resolved, DocUID: l.ToDoc}
				mk := gen.MentionKindPath
				if !strings.ContainsAny(l.Target, "/.") {
					mk, r.Path, r.Symbol = gen.MentionKindSymbol, "", l.Target
				}
				refs = append(refs, &refHit{res: r, mention: mk, label: l.Target})
			}
		}
	}
	for _, h := range refs {
		if h.res.Status != gen.LinkStatusOk || !allowed(h.blockID) {
			continue
		}
		var k implKey
		switch {
		case h.mention == gen.MentionKindPath && h.res.DocUID == "" && h.res.Path != "":
			k = implKey{path: h.res.Path}
		case h.mention == gen.MentionKindSymbol && h.res.Symbol != "":
			f := symbolFile(h.res.Symbol)
			if f == "" {
				continue
			}
			k = implKey{path: f, symbol: h.res.Symbol}
		default:
			continue
		}
		t := counts[k]
		if t == nil {
			t = &tally{}
			counts[k] = t
			order = append(order, k)
		}
		t.n++
		if h.blockID != "" && !slices.Contains(t.blocks, h.blockID) {
			t.blocks = append(t.blocks, h.blockID)
		}
	}
	slices.SortStableFunc(order, func(x, y implKey) int {
		if counts[x].n != counts[y].n {
			return counts[y].n - counts[x].n
		}
		return strings.Compare(x.path+x.symbol, y.path+y.symbol)
	})
	items := []gen.ImplementationItem{}
	for i, k := range order {
		it := gen.ImplementationItem{
			Rank: int64(i + 1), TargetKind: gen.TargetKindFile, Path: k.path, Symbol: k.symbol, Tier: gen.RelationshipTierDirect, Basis: gen.BasisObserved,
			ChangedHunks: []gen.DiffHunk{}, BlockIds: counts[k].blocks,
			Derivation: &gen.Derivation{Basis: gen.BasisObserved, RuleID: "reference.mention", RuleVersion: 1, Inputs: []string{d.Path}},
		}
		if k.symbol != "" {
			it.TargetKind = gen.TargetKindSymbol
		}
		if text := a.fileText(d.RepoID, k.path); text != nil {
			li := newLineIndex(text)
			first, last := 1, min(li.lines(), 8)
			if k.symbol != "" {
				n := symbolLine(text, k.symbol)
				first, last = max(n-1, 1), min(n+4, li.lines())
			}
			peek := &gen.CodeLines{Path: k.path, StartLine: int64(first), Lines: []string{}, Language: language(k.path)}
			for l := first; l <= last; l++ {
				peek.Lines = append(peek.Lines, string(text[li.starts[l-1]:li.lineEnd(li.starts[l-1])]))
			}
			it.Peek = peek
		}
		if commit, hit := a.changed[d.RepoID+"\x00"+k.path]; hit {
			if h, ok := a.hunk(d.RepoID, k.path, commit); ok {
				it.ChangedHunks = append(it.ChangedHunks, h)
			}
		}
		items = append(items, it)
	}
	return items
}

// sectionFilter returns a predicate on block ids: true for blocks in the section whose heading anchor is anchor.
func (a *Area) sectionFilter(dt *docTree, anchor string) func(string) bool {
	var prefix []string
	for _, an := range dt.tree.Anchors {
		if an.Slug == anchor {
			walkBlocks(dt.tree.Blocks, func(b *gen.RenderBlock) {
				if b.ID == an.BlockID {
					prefix = b.SectionPath
				}
			})
		}
	}
	ids := map[string]bool{}
	walkBlocks(dt.tree.Blocks, func(b *gen.RenderBlock) {
		if len(prefix) > 0 && len(b.SectionPath) >= len(prefix) && slices.Equal(b.SectionPath[:len(prefix)], prefix) {
			ids[b.ID] = true
		}
	})
	return func(id string) bool { return ids[id] }
}

// DocumentsImplementation implements gen.ReaderHandlers.
func (a *Area) DocumentsImplementation(_ context.Context, _ *gen.Principal, p *gen.DocumentsImplementationParams) (*gen.ImplementationResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, implementationDefault, implesMax)
	if err != nil {
		return nil, err
	}
	if p.Anchor != "" {
		if set, ok := a.anchorsOf(d.RepoID, d.Path); ok && !set[p.Anchor] {
			return nil, invalid("the document has no section " + p.Anchor)
		}
	}
	all := a.implementationItems(d, p.Anchor)
	if start > len(all) {
		return nil, invalid("cursor is beyond the end of the implementation")
	}
	end := min(start+n, len(all))
	return &gen.ImplementationResult{Anchor: p.Anchor, Items: all[start:end], NextCursor: nextCursor(start, end-start, len(all)), Meta: m}, nil
}

// section diff

type section struct {
	path    []string
	heading string
	raw     string // the heading line and the body
	body    string
}

var atxRe = regexp.MustCompile(`^(#{1,6})[ \t]+(.*?)(?:[ \t]+#+)?[ \t]*$`)

// splitSections cuts text at its headings (outside code fences).
func splitSections(text string) []section {
	var secs []section
	var cur *section
	var stack []struct {
		level int
		text  string
	}
	fence := false
	flush := func() {
		if cur != nil {
			secs = append(secs, *cur)
		}
	}
	cur = &section{}
	for _, line := range strings.SplitAfter(text, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			fence = !fence
		}
		if m := atxRe.FindStringSubmatch(strings.TrimRight(line, "\r\n")); m != nil && !fence {
			flush()
			level := len(m[1])
			title := customIDRe.ReplaceAllString(m[2], "")
			for len(stack) > 0 && stack[len(stack)-1].level >= level {
				stack = stack[:len(stack)-1]
			}
			stack = append(stack, struct {
				level int
				text  string
			}{level, title})
			path := make([]string, len(stack))
			for i := range stack {
				path[i] = stack[i].text
			}
			cur = &section{path: path, heading: title, raw: line}
			continue
		}
		cur.raw += line
		cur.body += line
	}
	flush()
	out := secs[:0]
	for _, s := range secs {
		if s.raw != "" {
			out = append(out, s)
		}
	}
	return out
}

var digitsRe = regexp.MustCompile(`\d+`)

// synthBase is the demo's stand-in for the text of a document at an earlier commit: the world keeps the history
// of a document but not its old texts, so the earlier text is derived from the current one, deterministically from
// the commit: one section is missing (it reads as added), one has an earlier wording (changed), and one section
// that has since been deleted is present (removed).
func synthBase(text, commit string) string {
	secs := splitSections(text)
	if len(secs) == 0 {
		return text
	}
	h := fnv.New32a()
	_, _ = h.Write([]byte(commit))
	x := h.Sum32()
	if len(secs) >= 3 && x%2 == 0 {
		secs = secs[:len(secs)-1]
	}
	i := int(x/3) % len(secs)
	secs[i] = earlier(secs[i])
	var b strings.Builder
	for _, s := range secs {
		b.WriteString(s.raw)
	}
	if len(secs) >= 2 && x%3 != 0 {
		b.WriteString("\n## Retired notes\n\nThis section was removed after that commit.\n")
	}
	return b.String()
}

func earlier(s section) section {
	if loc := digitsRe.FindStringIndex(s.body); loc != nil {
		old := s.body[:loc[0]] + "1" + s.body[loc[1]:]
		s.raw = strings.Replace(s.raw, s.body, old, 1)
		s.body = old
		return s
	}
	lines := strings.SplitAfter(strings.TrimRight(s.body, "\n"), "\n")
	if len(lines) > 1 {
		old := strings.Join(lines[:len(lines)-1], "") + "\n"
		s.raw = strings.Replace(s.raw, s.body, old, 1)
		s.body = old
	}
	return s
}

// DocumentsSectionDiff implements gen.ReaderHandlers.
func (a *Area) DocumentsSectionDiff(_ context.Context, _ *gen.Principal, p *gen.DocumentsSectionDiffParams) (*gen.SectionDiff, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	repo, err := a.live(d)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, sectionsDefault, sectionsMax)
	if err != nil {
		return nil, err
	}
	text, err := a.textOf(d)
	if err != nil {
		return nil, err
	}
	res := &gen.SectionDiff{DocUID: d.ID, Base: p.Base, HeadCommit: repo.HeadCommit, Sections: []gen.SectionChange{}, Meta: m}
	var baseText, baseCommit string
	haveBase := false
	if p.Base == gen.DiffBaseVerified {
		if l := a.lockOf(d); l != nil {
			baseCommit, haveBase = l.commit, true
			if l.byUser && l.text != nil {
				baseText = string(l.text)
			} else {
				baseText = synthBase(string(text), l.commit)
			}
		} else {
			res.FellBack = true
		}
	}
	if !haveBase {
		if rows := a.docChanges(d); len(rows) >= 2 {
			baseCommit, haveBase = rows[1].Commit, true
			baseText = synthBase(string(text), baseCommit)
		}
	}
	if !haveBase {
		return res, nil
	}
	res.BaseCommit = baseCommit
	all := a.diffSections(d, baseText, string(text))
	if start > len(all) {
		return nil, invalid("cursor is beyond the end of the changes")
	}
	end := min(start+n, len(all))
	res.Sections, res.NextCursor = nonNil(all[start:end]), nextCursor(start, end-start, len(all))
	return res, nil
}

func (a *Area) diffSections(d *world.Doc, oldText, newText string) []gen.SectionChange {
	oldS, newS := splitSections(oldText), splitSections(newText)
	keyOf := func(secs []section) []string {
		seen := map[string]int{}
		keys := make([]string, len(secs))
		for i, s := range secs {
			k := strings.Join(s.path, "\x00")
			keys[i] = fmt.Sprintf("%s#%d", k, seen[k])
			seen[k]++
		}
		return keys
	}
	oldK, newK := keyOf(oldS), keyOf(newS)
	oldBy := map[string]int{}
	for i, k := range oldK {
		oldBy[k] = i
	}
	ids := map[string][]string{}
	if d.Source != "" && !d.SourceOnly {
		if dt, err := a.treeOf(d); err == nil {
			for i := range dt.tree.Blocks {
				k := strings.Join(dt.tree.Blocks[i].SectionPath, "\x00")
				ids[k] = append(ids[k], dt.tree.Blocks[i].ID)
			}
		}
	}
	title := func(s *section) string {
		if s.heading == "" {
			return d.Title
		}
		return s.heading
	}
	var out []gen.SectionChange
	used := map[int]bool{}
	for i := range newS {
		s := &newS[i]
		blocks := nonNil(ids[strings.Join(s.path, "\x00")])
		j, ok := oldBy[newK[i]]
		switch {
		case !ok:
			out = append(out, gen.SectionChange{Change: gen.SectionChangeKindAdded, SectionPath: nonNil(s.path), Heading: title(s), Text: s.body, BlockIds: blocks})
		default:
			used[j] = true
			if strings.TrimSpace(oldS[j].body) != strings.TrimSpace(s.body) {
				out = append(out, gen.SectionChange{Change: gen.SectionChangeKindChanged, SectionPath: nonNil(s.path), Heading: title(s), Text: s.body, OldText: oldS[j].body, BlockIds: blocks})
			}
		}
	}
	for j := range oldS {
		if !used[j] {
			s := &oldS[j]
			out = append(out, gen.SectionChange{Change: gen.SectionChangeKindRemoved, SectionPath: nonNil(s.path), Heading: title(s), OldText: s.body, BlockIds: []string{}})
		}
	}
	return out
}

// LinksSuggest is links.suggest in the demo world (b2-41): the world holds documents, not a file tree, so it ranks
// the repository's document paths with the same ranker the daemon uses.
func (a *Area) LinksSuggest(_ context.Context, _ *gen.Principal, p *gen.LinksSuggestParams) (*gen.LinkSuggestions, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	d, err := a.docOf(&p.Scope, p.DocUID)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(d.RepoID)
	if err != nil {
		return nil, err
	}
	var paths []string
	for i := range a.w.Docs {
		if a.w.Docs[i].RepoID == d.RepoID {
			paths = append(paths, a.w.Docs[i].Path)
		}
	}
	target, _, _ := strings.Cut(p.Target, "#")
	cands := probable.NewIndex(paths).Suggest(&probable.Query{DocPath: d.Path, Target: target, Context: p.Context})
	res := &gen.LinkSuggestions{Target: target, Alternatives: []gen.LinkSuggestion{}, Meta: m}
	for i := range cands {
		c := &cands[i]
		s := gen.LinkSuggestion{Path: c.Path, Confidence: c.Confidence, ReasonKind: gen.LinkSuggestionReason(c.Reason), Reason: c.Text}
		if doc, ok := a.w.DocByPath(d.RepoID, c.Path); ok {
			s.DocUID = doc.ID
		}
		if i == 0 {
			res.Probable, res.HighConfidence = &s, s.Confidence >= probable.HighConfidence
			continue
		}
		res.Alternatives = append(res.Alternatives, s)
	}
	return res, nil
}
