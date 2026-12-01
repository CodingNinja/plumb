package main

import (
	"context"
	"fmt"
	"os"
	"path"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"plumb.app/backend/internal/demo/world"
)

// repoSpec says how one demo repo is built from the fixture.
type repoSpec struct {
	name     string
	dir      string // fixture directory; empty for a repo without documents
	design   string
	desc     string
	pick     func(p string) bool
	required []string // always part of the subset
	total    int      // subset: planned docs (indexing total)
	indexed  int      // subset: docs indexed so far
	findings bool
	ledger   bool // ledger seeds apply to this repo
}

// dep is a direct dependency of a doc: a file, or a symbol defined in a file.
type dep struct{ Path, Symbol string }

type docCtx struct {
	raw           *rawDoc
	p             *parsedDoc
	d             world.Doc
	inbound       []string
	outDocs       []string
	brokenLinks   int
	brokenAnchors int
	deps          []dep
	missing       []string
	authorityA    int
}

type repoCtx struct {
	spec    repoSpec
	id      string
	src     *source
	repo    world.Repo
	docs    []*docCtx
	byPath  map[string]*docCtx
	links   []world.Link
	commits []world.Commit
	changes []world.DocChange
	cl      clusters
}

type builder struct {
	ctx      context.Context
	fixtures *os.Root
	fx       *fixtureFiles
	asOf     time.Time
	sources  map[string]*source
	cl       clusters

	repos  []*repoCtx
	w      outWorld
	verifs map[string]*verification
}

// outWorld accumulates the collections written to disk.
type outWorld struct {
	repos         []world.Repo
	docs          []world.Doc
	links         []world.Link
	history       world.History
	findings      []world.Finding
	claims        []world.Claim
	sessions      []world.Session
	scopes        []world.Scope
	judgments     []world.Judgment
	items         []world.Item
	summaries     []world.TodaySummary
	notifications []world.Notification
	sources       map[string][]byte // path below world/docs -> raw markdown
}

func (b *builder) source(dir string) (*source, error) {
	if s, ok := b.sources[dir]; ok {
		return s, nil
	}
	s, err := loadSource(b.ctx, b.fixtures, dir)
	if err != nil {
		return nil, err
	}
	if dir == "telltale" {
		if err := addDemoDocs(s); err != nil {
			return nil, err
		}
	}
	b.sources[dir] = s
	return s, nil
}

func actorOf(c *commit) world.Actor {
	if c.Agent != "" {
		return world.Actor{Kind: "agent", Name: c.Author, Agent: c.Agent}
	}
	return world.Actor{Kind: "human", Name: c.Author}
}

func changeOf(c *commit) world.Change {
	return world.Change{Commit: c.Hash, At: c.At, Actor: actorOf(c), Subject: c.Subject}
}

// selectDocs picks and orders the raw docs of a repo.
func (b *builder) selectDocs(spec *repoSpec, src *source) []*rawDoc {
	var all []string
	for p := range src.docs {
		all = append(all, p)
	}
	sort.Strings(all)
	if spec.pick == nil && spec.total == 0 {
		out := make([]*rawDoc, 0, len(all))
		for _, p := range all {
			out = append(out, src.docs[p])
		}
		return out
	}
	chosen := map[string]bool{}
	for _, p := range spec.required {
		if _, ok := src.docs[p]; ok {
			chosen[p] = true
		}
	}
	limit := spec.total
	for _, p := range all {
		if limit > 0 && len(chosen) >= limit {
			break
		}
		if src.docs[p].Deleted || src.docs[p].Branch != src.defaultName {
			continue
		}
		if spec.pick != nil && spec.pick(p) {
			chosen[p] = true
		}
	}
	keys := sortedKeys(chosen)
	// Docs not yet indexed (first index in progress) are dropped from the tail, never from the required set.
	if spec.indexed > 0 && spec.indexed < len(keys) {
		req := map[string]bool{}
		for _, p := range spec.required {
			req[p] = true
		}
		var keep []string
		extra := spec.indexed - len(req)
		for _, p := range keys {
			if req[p] {
				keep = append(keep, p)
			} else if extra > 0 {
				keep = append(keep, p)
				extra--
			}
		}
		keys = keep
	}
	out := make([]*rawDoc, 0, len(keys))
	for _, p := range keys {
		out = append(out, src.docs[p])
	}
	return out
}

func (b *builder) buildRepo(spec *repoSpec) (*repoCtx, error) {
	rc := &repoCtx{spec: *spec, id: repoID(spec.name), byPath: map[string]*docCtx{}, cl: b.cl}
	rc.repo = world.Repo{
		ID: rc.id, Name: spec.name, Description: spec.desc, Design: spec.design, Access: world.AccessOK,
		IndexState: world.IndexReady, Branches: []world.Branch{}, Worktrees: []world.Worktree{}, Tags: []string{},
	}
	if spec.dir == "" {
		rc.repo.IndexState = world.IndexEmpty
		return rc, nil
	}
	src, err := b.source(spec.dir)
	if err != nil {
		return nil, err
	}
	rc.src = src
	rc.repo.DefaultBranch, rc.repo.HeadCommit = src.defaultName, src.head
	for _, raw := range b.selectDocs(spec, src) {
		dc := &docCtx{raw: raw, p: parseDoc(string(raw.Content))}
		rc.docs = append(rc.docs, dc)
		rc.byPath[raw.Path] = dc
	}
	if spec.total > 0 && spec.indexed > 0 {
		rc.repo.IndexState = world.IndexIndexing
		rc.repo.Indexing = &world.Progress{Done: len(rc.docs), Total: spec.total}
	}
	rc.resolveLinks()
	for _, dc := range rc.docs {
		rc.classify(b, dc)
	}
	rc.buildHistory()
	rc.fillRepo()
	return rc, nil
}

func (rc *repoCtx) docIDFor(p string) string {
	first := p
	if f, ok := rc.src.firstPath[p]; ok {
		first = f
	}
	return docID(rc.id, first)
}

// resolveLinks applies the APP_DESIGN 10.5 resolution to every link and mention of every doc.
func (rc *repoCtx) resolveLinks() {
	for _, dc := range rc.docs {
		from := dc.raw.Path
		fromID := rc.docIDFor(from)
		seen := map[string]bool{}
		emit := func(l world.Link) {
			l.RepoID, l.FromDoc, l.FromPath = rc.id, fromID, from
			l.ID = "l_" + hashHex(12, rc.id, from, strconv.Itoa(l.Line), l.Kind, l.Target)
			if seen[l.ID] {
				return
			}
			seen[l.ID] = true
			rc.links = append(rc.links, l)
		}
		for _, rl := range dc.p.Links {
			l := rc.resolveOne(from, rl)
			if l.ToDoc != "" {
				if t := rc.byPath[l.Resolved]; t != nil && l.Resolved != from {
					t.inbound = appendUnique(t.inbound, from)
					dc.outDocs = appendUnique(dc.outDocs, l.Resolved)
				}
			}
			switch l.Status {
			case world.LinkMissingFile, world.LinkCaseMismatch, world.LinkRenamed:
				if l.Kind == world.LinkKindLink {
					dc.brokenLinks++
				}
			case world.LinkMissingAnchor:
				dc.brokenAnchors++
			}
			emit(l)
		}
		for _, m := range dc.p.Mentions {
			l := rc.resolveMention(from, m)
			switch l.Status {
			case world.LinkOK:
				if m.Kind == "path" && !isDocPath(m.Text) {
					dc.deps = appendDep(dc.deps, dep{Path: l.Resolved})
				} else if m.Kind == "symbol" {
					dc.deps = appendDep(dc.deps, dep{Path: l.Resolved, Symbol: m.Text})
				}
			case world.LinkMissingFile, world.LinkMissingSymbol, world.LinkRenamed:
				dc.missing = appendUnique(dc.missing, m.Text)
			}
			emit(l)
		}
	}
}

func appendDep(s []dep, d dep) []dep {
	if slices.Contains(s, d) {
		return s
	}
	return append(s, d)
}

func appendUnique(s []string, v string) []string {
	if slices.Contains(s, v) {
		return s
	}
	return append(s, v)
}

func (rc *repoCtx) resolveOne(from string, rl rawLink) world.Link {
	l := world.Link{Line: rl.Line, Kind: rl.Kind, Text: rl.Text, Target: rl.Target}
	target := rl.Target
	switch {
	case strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:"):
		l.Status, l.Reason = world.LinkExternal, "external URL; never fetched without consent"
		return l
	case rl.Kind == world.LinkKindWikilink:
		rc.resolveWikilink(&l)
		return l
	}
	p, anchor, _ := strings.Cut(target, "#")
	if p == "" {
		l.Resolved, l.Anchor = from, anchor
		rc.checkAnchor(&l, rc.byPath[from])
		return l
	}
	cand, ok := resolveRelative(from, p)
	if !ok {
		l.Status, l.Reason = world.LinkOutsideRepo, "the target escapes the repository root"
		return l
	}
	l.Resolved, l.Anchor = cand, anchor
	files := rc.src.files
	switch {
	case files[cand] || rc.byPath[cand] != nil:
		if t := rc.byPath[cand]; t != nil {
			l.ToDoc = rc.docIDFor(cand)
		}
		rc.checkAnchor(&l, rc.byPath[cand])
		return l
	case rc.src.lowerFiles[strings.ToLower(cand)] != "":
		exact := rc.src.lowerFiles[strings.ToLower(cand)]
		l.Status, l.RenamedTo = world.LinkCaseMismatch, exact
		l.Reason = "works on APFS, broken on GitHub and Linux; the path is " + exact
		return l
	case rc.dirExists(cand):
		l.Status, l.Reason = world.LinkOK, "directory"
		return l
	}
	if to, ok := rc.src.renames[cand]; ok {
		l.Status, l.RenamedTo = world.LinkRenamed, to
		l.Reason = "now at " + to
		return l
	}
	l.Status, l.Reason = world.LinkMissingFile, "no such file in the snapshot"
	return l
}

func (rc *repoCtx) checkAnchor(l *world.Link, target *docCtx) {
	l.Status, l.Reason = world.LinkOK, "resolves to a file in the snapshot"
	if l.Anchor == "" || target == nil {
		return
	}
	if !target.p.Anchors[l.Anchor] {
		l.Status, l.Reason = world.LinkMissingAnchor, "the file exists but has no heading #"+l.Anchor
	}
}

func (rc *repoCtx) resolveWikilink(l *world.Link) {
	stem := strings.ToLower(strings.TrimSuffix(path.Base(l.Text), ".md"))
	var hits []string
	for _, dc := range rc.docs {
		if strings.ToLower(strings.TrimSuffix(path.Base(dc.raw.Path), path.Ext(dc.raw.Path))) == stem {
			hits = append(hits, dc.raw.Path)
		}
	}
	if len(hits) == 1 {
		l.Resolved, l.ToDoc, l.Status, l.Reason = hits[0], rc.docIDFor(hits[0]), world.LinkOK, "unique stem match"
		return
	}
	l.Status, l.Reason = world.LinkMissingFile, "no document has the stem "+stem
}

func (rc *repoCtx) dirExists(dir string) bool {
	prefix := strings.TrimSuffix(dir, "/") + "/"
	for f := range rc.src.files {
		if strings.HasPrefix(f, prefix) {
			return true
		}
	}
	return false
}

func (rc *repoCtx) resolveMention(from string, m mention) world.Link {
	l := world.Link{Line: m.Line, Kind: world.LinkKindMention, Text: m.Text, Target: m.Text}
	switch m.Kind {
	case "path":
		cand, ok := resolveRelative(from, m.Text)
		if !ok {
			cand = m.Text
		}
		if !rc.src.files[cand] && rc.src.files[m.Text] {
			cand = m.Text
		}
		l.Resolved = cand
		switch {
		case rc.src.files[cand] || rc.byPath[cand] != nil || rc.dirExists(cand):
			l.Status, l.Reason = world.LinkOK, "path exists in the snapshot"
			if t := rc.byPath[cand]; t != nil {
				l.ToDoc = rc.docIDFor(cand)
			}
		case rc.src.renames[cand] != "":
			l.Status, l.RenamedTo, l.Reason = world.LinkRenamed, rc.src.renames[cand], "now at "+rc.src.renames[cand]
		default:
			l.Status, l.Reason = world.LinkMissingFile, "the path is not in the snapshot (deleted or never existed)"
		}
	default:
		found := ""
		for _, p := range sortedKeys(rc.src.corpus) {
			if strings.Contains(rc.src.corpus[p], m.Text) {
				found = p
				break
			}
		}
		if found != "" {
			l.Resolved = found
			l.Status, l.Reason = world.LinkOK, "symbol found in "+found
		} else {
			l.Status, l.Reason = world.LinkMissingSymbol, "no source file defines this symbol any more"
		}
	}
	return l
}

// commitsOf returns the commits touching path, oldest first.
func (rc *repoCtx) commitsOf(p string) []*commit {
	var out []*commit
	for _, h := range rc.src.fileCommits[p] {
		out = append(out, rc.src.byHash[h])
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.Before(out[j].At) })
	return out
}

func (rc *repoCtx) buildHistory() {
	touched := map[string]bool{}
	nameOf := map[string]string{}
	for _, dc := range rc.docs {
		nameOf[dc.raw.Path] = rc.docIDFor(dc.raw.Path)
	}
	for _, dc := range rc.docs {
		id := nameOf[dc.raw.Path]
		for _, c := range rc.commitsOf(dc.raw.Path) {
			ch := "M"
			for _, f := range c.Changes {
				if f.Path == dc.raw.Path {
					ch = f.Status
				}
			}
			row := world.DocChange{RepoID: rc.id, DocID: id, Commit: c.Hash, Change: ch}
			if ch == "R" {
				for _, f := range c.Changes {
					if f.Path == dc.raw.Path {
						row.From = f.From
					}
				}
			}
			rc.changes = append(rc.changes, row)
			touched[c.Hash] = true
		}
	}
	all := rc.spec.pick == nil && rc.spec.total == 0
	for i := len(rc.src.commits) - 1; i >= 0; i-- {
		c := &rc.src.commits[i]
		if !all && !touched[c.Hash] {
			continue
		}
		docs, files := 0, len(c.Changes)
		for _, ch := range c.Changes {
			if isDocPath(ch.Path) {
				docs++
			}
		}
		rc.commits = append(rc.commits, world.Commit{
			Hash: c.Hash, RepoID: rc.id, At: c.At, Actor: actorOf(c), Subject: c.Subject,
			Branch: rc.src.commitBranch[c.Hash], Docs: docs, Files: files,
		})
	}
	sort.SliceStable(rc.changes, func(i, j int) bool {
		a, bb := rc.changes[i], rc.changes[j]
		if a.DocID != bb.DocID {
			return a.DocID < bb.DocID
		}
		return rc.src.byHash[a.Commit].At.After(rc.src.byHash[bb.Commit].At)
	})
}

// fillRepo sets the repo-level fields that come from git.
func (rc *repoCtx) fillRepo() {
	r := &rc.repo
	r.DocCount, r.CommitCount = len(rc.docs), len(rc.commits)
	branches, worktrees := rc.src.branches, rc.src.worktrees
	if rc.spec.design != fullDesign && rc.spec.design != "shallow" {
		branches, worktrees = branches[:1], nil // a subset repo has only its default branch
	}
	for _, br := range branches {
		r.Branches = append(r.Branches, world.Branch{
			Name: br.Name, Head: br.Head, Default: br.Name == rc.src.defaultName,
			Merged: br.Merged, Ahead: br.Ahead, NewDocs: len(br.NewDocs),
		})
	}
	for _, wt := range worktrees {
		dirty := []string{}
		for _, p := range wt.DirtyDocs {
			if rc.byPath[p] != nil {
				dirty = append(dirty, p)
			}
		}
		r.Worktrees = append(r.Worktrees, world.Worktree{Name: wt.Name, Branch: wt.Branch, Head: wt.Head, DirtyDocs: dirty})
	}
	if rc.spec.design == "shallow" {
		oldest := rc.src.commits[len(rc.src.commits)-1]
		r.Shallow = &world.Shallow{
			Depth: len(rc.src.commits), HistoryStarts: oldest.At,
			Message: fmt.Sprintf("History starts %s (shallow clone).", oldest.At.Format("2 Jan")) + " [How to fetch full history]",
		}
	}
}
