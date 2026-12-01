package lists

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/engines/ideas"
	"plumb.app/backend/internal/indexer/frontmatter"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func ideasOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.IdeasListParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	f := store.IdeaFilter{}
	for _, s := range p.Statuses {
		st := store.IdeaStatus(s)
		if !st.Valid() {
			return nil, fmt.Errorf("%w: statuses: unknown idea status %q", gen.ErrInvalidParams, s)
		}
		f.Statuses = append(f.Statuses, st)
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	dr, err := decisionReader(r)
	if err != nil {
		return nil, err
	}
	recs, next, err := dr.Ideas(ctx, snap.Key, f, page)
	if err != nil {
		return nil, err
	}
	titles, err := systemTitles(ctx, r, snap.Key, wantedSystems(len(recs), func(i int) string { return recs[i].Subsystem }))
	if err != nil {
		return nil, err
	}
	paths := map[string]docFacts{}
	related := map[string]string{}
	linked := map[string]string{}
	rows := make([]gen.IdeaRow, len(recs))
	for i := range recs {
		doc := docOf(ctx, r, recs[i].SourceDocID, paths)
		rows[i] = ideaRow(&recs[i], doc.path)
		resolveIdeaLinks(ctx, r, snap.Key, &rows[i], linked)
		rows[i].Date, rows[i].DateFrom = ideaDate(ctx, r, &recs[i], doc)
		rows[i].SubsystemTitle = titles[recs[i].Subsystem]
		rows[i].RelatedDecisionTitle = decisionTitle(ctx, dr, snap.Key, recs[i].RelatedDecision, related)
	}
	meta, err := kit.MetaOf(ctx, r, &snap)
	if err != nil {
		return nil, err
	}
	return &gen.IdeasListResult{Ideas: rows, NextCursor: call.Next(next), Meta: meta}, nil
}

// docPath is the newest path of the document id; "" when there is none or it cannot be read (the row stays, without
// a path). seen caches the answers of one page.
func docPath(ctx context.Context, r kit.Repo, id string, seen map[string]string) string {
	if p, ok := seen[id]; ok {
		return p
	}
	seen[id] = docOf(ctx, r, id, map[string]docFacts{}).path
	return seen[id]
}

// docFacts is what the Ideas list reads of an idea's source document: its newest path and when it first appeared.
type docFacts struct {
	path    string
	created time.Time
}

// docOf is the newest path and the creation time of the document id; zero when there is none or it cannot be read
// (the row stays, without a path or a first-seen date). seen caches the answers of one page.
func docOf(ctx context.Context, r kit.Repo, id string, seen map[string]docFacts) docFacts {
	if id == "" {
		return docFacts{}
	}
	if d, ok := seen[id]; ok {
		return d
	}
	seen[id] = docFacts{}
	uid, err := core.ParseDocUID(id)
	if err != nil {
		return docFacts{}
	}
	rec, err := r.Readers().Documents.Document(ctx, uid)
	if err != nil {
		return docFacts{}
	}
	d := docFacts{created: rec.Created}
	if n := len(rec.Paths); n > 0 {
		d.path = rec.Paths[n-1].Path.String()
	}
	seen[id] = d
	return d
}

// ideaDateKeys are the front matter members that date an idea's source document, first match wins.
var (
	ideaDateKeys = []string{"date", "created", "decided"}
	ideaDateRe   = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
)

// ideaDate is when the idea was written down (m89-09 c): a date in its source content's front matter, else when its
// source document first appeared (the document record's creation, which docuid already knows: no history walk).
// An idea from a commit takes that commit's date (first seen); one from an agent without a commit has no date. One content read per row with a
// source content (a page at most).
func ideaDate(ctx context.Context, r kit.Repo, i *store.IdeaRecord, doc docFacts) (string, gen.KnowledgeDateSource) {
	fm := ""
	if !i.SourceContent.IsZero() {
		if c, err := r.Readers().Contents.Content(ctx, i.SourceContent); err == nil {
			fm = c.Frontmatter
		}
	}
	created := doc.created
	if created.IsZero() && !i.SourceCommit.IsZero() {
		// An idea found in a commit or registered with one: the commit's date (m89-14). One indexed lookup.
		if c, err := r.Readers().Index.Commit(ctx, i.SourceCommit); err == nil {
			created = c.Commit.CommittedAt
		}
	}
	return datedBy(fm, created)
}

// datedBy is ideaDate's rule over what it read: the stored front matter of the source content and the document's
// creation time (zero when unknown).
func datedBy(storedFrontmatter string, created time.Time) (string, gen.KnowledgeDateSource) {
	fm := frontmatter.Scalars(storedFrontmatter)
	for _, k := range ideaDateKeys {
		if v := ideaDateRe.FindString(fm[k]); v != "" {
			if _, err := time.Parse(time.DateOnly, v); err == nil {
				return v, gen.KnowledgeDateSourceFrontmatter
			}
		}
	}
	if !created.IsZero() {
		return created.UTC().Format(time.DateOnly), gen.KnowledgeDateSourceFirstSeen
	}
	return "", ""
}

func ideaRow(i *store.IdeaRecord, path string) gen.IdeaRow {
	codePaths, docs, ms := ideas.DecodeRelated(storedPaths(i.RelatedPaths))
	row := gen.IdeaRow{
		Key: i.Key, Title: i.Title, Status: string(i.Status), Basis: gen.Basis(i.Basis), Extractor: i.Extractor,
		Summary: i.Summary, SourcePath: path, SourceLine: int64(i.SourceLine),
		Reasoning: i.Reasoning, WhyNot: i.WhyNot, RevisitWhen: i.RevisitWhen,
		RelatedDecision: i.RelatedDecision, Subsystem: i.Subsystem, RelatedPaths: slices.DeleteFunc(codePaths, func(p string) bool { return p == "" }),
		SourceLabel: ideaSourceLabel(i.Extractor, path),
	}
	for _, d := range docs {
		row.RelatedDocuments = append(row.RelatedDocuments, gen.IdeaRelatedDocument{Path: d.Path, Title: d.Title, Role: d.Role})
	}
	if ms != nil {
		row.RevisitMilestone = &gen.IdeaMilestone{ID: ms.ID, Name: ms.Name, Path: ms.Path}
	}
	if path != "" {
		row.SourceDocUID = i.SourceDocID
	}
	return row
}

// storedPaths reads the related_paths column (a JSON array); nothing for an empty or unreadable value. The array holds
// the code paths and, behind markers, the related documents and the milestone (ideas.DecodeRelated).
func storedPaths(raw string) []string {
	if raw == "" {
		return nil
	}
	var out []string
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil
	}
	return out
}

// resolveIdeaLinks gives each related document and the milestone's plan the id a client opens it by, and drops the
// ones the snapshot has no document for (a link to a file that is gone, or outside the scope). seen caches one page.
func resolveIdeaLinks(ctx context.Context, r kit.Repo, key store.SnapshotKey, row *gen.IdeaRow, seen map[string]string) {
	uid := func(p string) string {
		if id, ok := seen[p]; ok {
			return id
		}
		seen[p] = ""
		if rp, err := core.ParseRepoPath(p); err == nil {
			if d, err := r.Readers().Documents.DocumentAt(ctx, key, rp); err == nil {
				seen[p] = d.Doc.String()
			}
		}
		return seen[p]
	}
	row.RelatedDocuments = slices.DeleteFunc(row.RelatedDocuments, func(d gen.IdeaRelatedDocument) bool { return uid(d.Path) == "" })
	for i := range row.RelatedDocuments {
		row.RelatedDocuments[i].DocUID = uid(row.RelatedDocuments[i].Path)
	}
	if m := row.RevisitMilestone; m != nil {
		if m.DocUID = uid(m.Path); m.DocUID == "" {
			row.RevisitMilestone = nil
		}
	}
}

// ideaSourceLabel says in plain words where an idea was found; "" lets the client word it from the extractor.
// A bullet under a heading of a backlog or plan document says so, with the document's path.
func ideaSourceLabel(extractor, path string) string {
	if path == "" {
		return ""
	}
	switch {
	case strings.HasPrefix(extractor, "rule:alternatives-section"):
		lower := strings.ToLower(path)
		switch {
		case strings.Contains(lower, "backlog"):
			return "Backlog list in " + path
		case strings.Contains(lower, "roadmap") || strings.Contains(lower, "plans/"):
			return "Plan's list of ideas in " + path
		}
		return "List of ideas in " + path
	case strings.HasPrefix(extractor, "rule:madr-options"):
		return "Options of a decision in " + path
	case strings.HasPrefix(extractor, "rule:abandoned-task"):
		return "Unchecked task of a finished plan in " + path
	}
	return ""
}
