package reader

import (
	"context"
	"fmt"
	"path"
	"regexp"
	"slices"
	"strings"

	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// Paging limits (S10) of the browse ops.
const (
	documentsDefault, documentsMax int64 = 50, 200
	timelineDefault, timelineMax   int64 = 50, 200
)

// registerBrowse serves the topics documents.list and repo.changes. Both are keyed by repository; documents.list follows
// the demo's document edits with document.listed.v1 (writes.go); repo.changes emits its snapshot only, because the
// demo's edits are not commits in the world's history (decisions/mp-02-not-computed.md).
func (a *Area) registerBrowse(r *host.Registry) {
	repoKey := func(topic string) func(req *session.TopicRequest) (string, error) {
		return func(req *session.TopicRequest) (string, error) {
			switch p := req.Params.(type) {
			case *gen.DocumentsListTopicParams:
				return p.Scope.RepoID, nil
			case *gen.TimelineTopicParams:
				return p.Scope.RepoID, nil
			}
			return "", fmt.Errorf("%w: %s params", gen.ErrInvalidParams, topic)
		}
	}
	r.Topic(gen.TopicDocumentsList, a.h.Bus().Source(gen.TopicDocumentsList, host.BusTopic{
		Key: repoKey("documents.list"),
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p := req.Params.(*gen.DocumentsListTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.documentsPage(&gen.DocumentsListParams{Scope: p.Scope})
		},
	}))
	r.Topic(gen.TopicRepoChanges, a.h.Bus().Source(gen.TopicRepoChanges, host.BusTopic{
		Key: repoKey("repo.changes"),
		Snapshot: func(_ context.Context, req *session.TopicRequest) (gen.TopicSnapshot, error) {
			p := req.Params.(*gen.TimelineTopicParams)
			a.mu.Lock()
			defer a.mu.Unlock()
			return a.timelinePage(&gen.TimelineListParams{Scope: p.Scope})
		},
	}))
}

// repoOf is the readable repository of scope.
func (a *Area) repoOf(scope *gen.Scope) (*world.Repo, error) {
	r, ok := a.w.Repo(scope.RepoID)
	if !ok {
		return nil, notFound("repo", scope.RepoID)
	}
	if r.Access == world.AccessLost {
		return nil, repoMissing(r)
	}
	return r, nil
}

// kindOf is the file kind of a document: an open string from the extension (S53).
func kindOf(d *world.Doc) string {
	switch strings.ToLower(path.Ext(d.Path)) {
	case ".md", ".markdown", ".mdx":
		return "markdown"
	case ".txt", ".text", "":
		return "text"
	case ".rst":
		return "restructuredtext"
	case ".ipynb":
		return "notebook"
	}
	return "other"
}

// DocumentsList implements gen.ReaderHandlers.
func (a *Area) DocumentsList(_ context.Context, _ *gen.Principal, p *gen.DocumentsListParams) (*gen.DocumentsListResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.documentsPage(p)
}

func (a *Area) documentsPage(p *gen.DocumentsListParams) (*gen.DocumentsListResult, error) {
	repo, err := a.repoOf(&p.Scope)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(repo.ID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, documentsDefault, documentsMax)
	if err != nil {
		return nil, err
	}
	var docs []*world.Doc
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != repo.ID || d.Deleted || !strings.HasPrefix(d.Path, p.PathPrefix) {
			continue
		}
		if len(p.Kinds) > 0 && !slices.Contains(p.Kinds, kindOf(d)) {
			continue
		}
		docs = append(docs, d)
	}
	slices.SortStableFunc(docs, func(x, y *world.Doc) int { return strings.Compare(x.Path, y.Path) })
	if start > len(docs) {
		return nil, invalid("cursor is beyond the end of the documents")
	}
	end := min(start+n, len(docs))
	res := &gen.DocumentsListResult{Items: make([]gen.DocumentRow, 0, end-start), NextCursor: nextCursor(start, end-start, len(docs)), Meta: m}
	for _, d := range docs[start:end] {
		res.Items = append(res.Items, a.documentRow(d))
	}
	return res, nil
}

func (a *Area) documentRow(d *world.Doc) gen.DocumentRow {
	row := gen.DocumentRow{
		DocUID: d.ID, Path: d.Path, Title: d.Title, Kind: kindOf(d), SizeBytes: d.Bytes,
		Intent: gen.Intent(d.Intent.Value), Authority: gen.AuthorityLabel(d.Authority.Label),
		Freshness: a.freshness(d).Band, Validity: a.validity(d).State,
		Generated: d.Intent.Value == string(gen.IntentGeneratedReference),
		Words:     int64(d.Words),
	}
	if src, err := a.w.Source(d.ID); err == nil {
		row.Summary = summaryOf(firstParagraph(string(src)))
	}
	if !d.LastChange.At.IsZero() {
		row.LastChangedAt = d.LastChange.At.UTC()
		by := actorInfo(&d.LastChange.Actor)
		row.LastAuthor = &by
	}
	return row
}

// TimelineList implements gen.ReaderHandlers.
func (a *Area) TimelineList(_ context.Context, _ *gen.Principal, p *gen.TimelineListParams) (*gen.TimelineListResult, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.timelinePage(p)
}

var changeOf = map[string]gen.CommitChange{
	"A": gen.CommitChangeAdded, "M": gen.CommitChangeModified, "D": gen.CommitChangeDeleted, "R": gen.CommitChangeRenamed,
}

func (a *Area) timelinePage(p *gen.TimelineListParams) (*gen.TimelineListResult, error) {
	repo, err := a.repoOf(&p.Scope)
	if err != nil {
		return nil, err
	}
	m, err := a.meta(repo.ID)
	if err != nil {
		return nil, err
	}
	start, n, err := pageParams(p.Cursor, p.Limit, timelineDefault, timelineMax)
	if err != nil {
		return nil, err
	}
	if p.DocUID != "" {
		if _, err := a.docOf(&p.Scope, p.DocUID); err != nil {
			return nil, err
		}
	}
	entries := a.timeline(repo.ID, p.DocUID)
	if start > len(entries) {
		return nil, invalid("cursor is beyond the end of the timeline")
	}
	end := min(start+n, len(entries))
	return &gen.TimelineListResult{Entries: nonNil(entries[start:end]), NextCursor: nextCursor(start, end-start, len(entries)), Meta: m}, nil
}

// timeline is the entries of repoID, newest first: the working tree (when files are uncommitted) and the commits
// that touched documents, narrowed to one document when docUID is set.
func (a *Area) timeline(repoID, docUID string) []gen.TimelineEntry {
	byCommit := map[string][]gen.TimelineDocChange{}
	for i := range a.w.History.Changes {
		c := &a.w.History.Changes[i]
		if c.RepoID != repoID || (docUID != "" && c.DocID != docUID) {
			continue
		}
		d, ok := a.w.Doc(c.DocID)
		change, known := changeOf[c.Change]
		if !ok || !known {
			continue
		}
		byCommit[c.Commit] = append(byCommit[c.Commit], gen.TimelineDocChange{DocUID: d.ID, Path: d.Path, Change: change, RenamedFrom: c.From})
	}
	var entries []gen.TimelineEntry
	var commits []*world.Commit
	for i := range a.w.History.Commits {
		if cm := &a.w.History.Commits[i]; cm.RepoID == repoID && byCommit[cm.Hash] != nil {
			commits = append(commits, cm)
		}
	}
	slices.SortStableFunc(commits, func(x, y *world.Commit) int { return y.At.Compare(x.At) })
	for _, cm := range commits {
		entries = append(entries, gen.TimelineEntry{
			EntryID: "commit:" + cm.Hash, Kind: "commit", At: cm.At.UTC(), Docs: byCommit[cm.Hash],
			Commit: &gen.TimelineCommit{Oid: cm.Hash, Subject: cm.Subject, Author: actorInfo(&cm.Actor)},
		})
	}
	if wt := a.workingTree(repoID, docUID, commits); wt != nil {
		entries = append([]gen.TimelineEntry{*wt}, entries...)
	}
	return entries
}

// workingTree is the entry of uncommitted files, stamped just after the newest commit; nil when none.
func (a *Area) workingTree(repoID, docUID string, commits []*world.Commit) *gen.TimelineEntry {
	var docs []gen.TimelineDocChange
	for i := range a.w.Docs {
		d := &a.w.Docs[i]
		if d.RepoID != repoID || (docUID != "" && d.ID != docUID) || d.Deleted {
			continue
		}
		switch d.Status {
		case "modified":
			docs = append(docs, gen.TimelineDocChange{DocUID: d.ID, Path: d.Path, Change: gen.CommitChangeModified})
		case "untracked":
			docs = append(docs, gen.TimelineDocChange{DocUID: d.ID, Path: d.Path, Change: gen.CommitChangeAdded})
		}
	}
	if len(docs) == 0 {
		return nil
	}
	slices.SortStableFunc(docs, func(x, y gen.TimelineDocChange) int { return strings.Compare(x.Path, y.Path) })
	e := &gen.TimelineEntry{EntryID: "working_tree", Kind: "working_tree", Docs: docs}
	if len(commits) > 0 {
		e.At = commits[0].At.UTC().Add(1)
	} else if r, ok := a.w.Repo(repoID); ok {
		e.At = r.LastSnapshot.UTC()
	}
	return e
}

// firstParagraph is the first prose paragraph of a Markdown source as plain text: it skips frontmatter, headings,
// fences, lists, tables, quotes and HTML, and strips the inline marks of emphasis, code and links.
func firstParagraph(src string) string {
	lines := strings.Split(src, "\n")
	i := 0
	if len(lines) > 0 && strings.TrimSpace(lines[0]) == "---" {
		for i = 1; i < len(lines) && strings.TrimSpace(lines[i]) != "---"; i++ {
		}
		i++
	}
	var para []string
	fence := false
	for ; i < len(lines); i++ {
		t := strings.TrimSpace(lines[i])
		switch {
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			fence = !fence
		case fence:
		case t == "":
			if len(para) > 0 {
				return plainInline(strings.Join(para, " "))
			}
		case strings.ContainsAny(t[:1], "#|>-*+<!") || (t[0] >= '0' && t[0] <= '9'):
			if len(para) > 0 {
				return plainInline(strings.Join(para, " "))
			}
		default:
			para = append(para, t)
		}
	}
	return plainInline(strings.Join(para, " "))
}

var (
	inlineLink = regexp.MustCompile(`\[([^\]]*)\]\([^)]*\)`)
	inlineMark = strings.NewReplacer("**", "", "__", "", "`", "", "*", "")
)

func plainInline(s string) string { return inlineMark.Replace(inlineLink.ReplaceAllString(s, "$1")) }

// summaryOf mirrors the daemon's row summary: at most 280 characters, cut at a word with an ellipsis.
func summaryOf(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	r := []rune(s)
	if len(r) <= 280 {
		return s
	}
	cut := string(r[:279])
	if i := strings.LastIndexByte(cut, ' '); i > 140 {
		cut = cut[:i]
	}
	return strings.TrimRight(cut, " ,;:.-") + "…"
}
