package knowledge

import (
	"context"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/indexer/frontmatter"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

const (
	adrAdapter   = "adr"
	dateLayout   = "2006-01-02"
	titleSrcFile = "filename"
)

var (
	dateRe       = regexp.MustCompile(`\d{4}-\d{2}-\d{2}`)
	headingState = regexp.MustCompile(`\(\s*([A-Za-z][A-Za-z_-]*)\s*\)\s*$`)
	statusWord   = regexp.MustCompile(`(?i)\bStatus\s*:\s*\**\s*([A-Za-z][A-Za-z_-]*)`)
	statusLine   = regexp.MustCompile(`(?im)^\W*Status\s*:\W*([A-Za-z][A-Za-z_-]*)`)
	dateKeys     = []string{"date", "decided", "created"}
)

func decisionDocsOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeDecisionDocsParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	t, err := Resolve(ctx, call.Runtime, p.RepoPath)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	start, err := readOffset(page.Cursor, t.Snapshot.Generation)
	if err != nil {
		return nil, err
	}
	all, err := collectDecisions(ctx, &t, &p)
	if err != nil {
		return nil, err
	}
	if start > len(all) {
		return nil, store.ErrInvalidCursor
	}
	end := min(start+page.Limit, len(all))
	res := &gen.KnowledgeDecisionDocsResult{
		Index: Envelope(&t), Trust: gen.TrustNotice, Total: int64(len(all)), Decisions: all[start:end],
	}
	if end < len(all) {
		res.NextCursor = call.Next(store.Cursor(fmt.Sprintf("g%d.o%d", t.Snapshot.Generation, end)))
	}
	if res.Meta, err = kit.MetaOf(ctx, t.Repo, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// readOffset reads a cursor this handler issued; one from another snapshot generation has expired.
func readOffset(c store.Cursor, generation int64) (int, error) {
	if c == "" {
		return 0, nil
	}
	var g int64
	var n int
	if _, err := fmt.Sscanf(string(c), "g%d.o%d", &g, &n); err != nil || n < 0 || fmt.Sprintf("g%d.o%d", g, n) != string(c) {
		return 0, store.ErrInvalidCursor
	}
	if g != generation {
		return 0, store.ErrCursorExpired
	}
	return n, nil
}

// collectDecisions lists the snapshot's decision documents that pass the filters, by path.
func collectDecisions(ctx context.Context, t *Target, p *gen.KnowledgeDecisionDocsParams) ([]gen.KnowledgeDecisionDoc, error) {
	rd := t.Repo.Readers()
	query := strings.ToLower(strings.TrimSpace(p.Query))
	var want map[string]bool
	if len(p.Status) > 0 {
		want = make(map[string]bool, len(p.Status))
		for _, s := range p.Status {
			want[strings.ToLower(strings.TrimSpace(s))] = true
		}
	}
	out := []gen.KnowledgeDecisionDoc{}
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := rd.Documents.SnapshotDocuments(ctx, t.Snapshot.Key, page)
		if err != nil {
			return nil, err
		}
		for i := range rows {
			row := &rows[i]
			path := row.Path.String()
			if row.Status == store.FileTombstone || row.Content.IsZero() || !strings.HasPrefix(path, p.PathPrefix) {
				continue
			}
			c, err := rd.Contents.Content(ctx, row.Content)
			if err != nil {
				return nil, err
			}
			if !inDecisionsDir(path) && c.AdapterID != adrAdapter {
				continue
			}
			d, err := describe(ctx, t, row, &c)
			if err != nil {
				return nil, err
			}
			if query != "" && !strings.Contains(strings.ToLower(d.Title), query) && !strings.Contains(strings.ToLower(path), query) {
				continue
			}
			if want != nil && !want[d.Status] {
				continue
			}
			out = append(out, d)
		}
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// inDecisionsDir reports whether a directory segment of path (not the file name) is "decisions".
func inDecisionsDir(path string) bool {
	segs := strings.Split(path, "/")
	return slices.Contains(segs[:len(segs)-1], "decisions")
}

// describe builds the listing row of one decision document.
func describe(ctx context.Context, t *Target, row *store.SnapshotDocumentRecord, c *store.ContentRecord) (gen.KnowledgeDecisionDoc, error) {
	rd := t.Repo.Readers()
	heading := ""
	secs, _, err := rd.Contents.Sections(ctx, row.Content, store.Page{Limit: 4})
	if err != nil {
		return gen.KnowledgeDecisionDoc{}, err
	}
	for i := range secs {
		if secs[i].Level >= 1 && secs[i].Heading != "" {
			heading = secs[i].Heading
			break
		}
	}
	title := c.Title
	if c.TitleSource == titleSrcFile && heading != "" {
		title = heading
	}
	if title == "" {
		title = heading
	}
	d := gen.KnowledgeDecisionDoc{DocID: row.Doc.String(), Path: Clean(row.Path.String()), Title: Clean(title)}
	fm := parseFrontmatter(c.Frontmatter)
	// date: front matter, then the first date in the first heading or the title, then when the file first appeared
	for _, k := range dateKeys {
		if v := dateRe.FindString(fm[k]); v != "" && validDate(v) {
			d.Date, d.DateFrom = v, gen.KnowledgeDateSourceFrontmatter
			break
		}
	}
	if d.Date == "" {
		for _, s := range []string{heading, c.Title} {
			if v := dateRe.FindString(s); v != "" && validDate(v) {
				d.Date, d.DateFrom = v, gen.KnowledgeDateSourceHeading
				break
			}
		}
	}
	if d.Date == "" {
		first, ok, err := firstSeen(ctx, t, row)
		if err != nil {
			return gen.KnowledgeDecisionDoc{}, err
		}
		if ok {
			d.Date, d.DateFrom = first.UTC().Format(dateLayout), gen.KnowledgeDateSourceFirstSeen
		}
	}
	// status: front matter, then the first heading, then a "Status: word" line of the first paragraph
	switch {
	case word(fm["status"]) != "":
		d.Status, d.StatusFrom = word(fm["status"]), gen.KnowledgeStatusSourceFrontmatter
	case headingStatus(heading) != "":
		d.Status, d.StatusFrom = headingStatus(heading), gen.KnowledgeStatusSourceHeading
	default:
		if m := statusLine.FindStringSubmatch(c.FirstParagraph); m != nil {
			d.Status, d.StatusFrom = strings.ToLower(m[1]), gen.KnowledgeStatusSourceBody
		}
	}
	return d, nil
}

func headingStatus(h string) string {
	if m := headingState.FindStringSubmatch(h); m != nil {
		return strings.ToLower(m[1])
	}
	if m := statusWord.FindStringSubmatch(h); m != nil {
		return strings.ToLower(m[1])
	}
	return ""
}

// word is the lower-cased first word of a status value as written ("Accepted (2026-01-02)" -> "accepted").
func word(s string) string {
	s = strings.TrimSpace(s)
	end := strings.IndexFunc(s, func(r rune) bool {
		return (r < 'A' || r > 'Z') && (r < 'a' || r > 'z') && (r < '0' || r > '9') && r != '_' && r != '-'
	})
	if end < 0 {
		end = len(s)
	}
	return strings.ToLower(s[:end])
}

func validDate(s string) bool {
	_, err := time.Parse(dateLayout, s)
	return err == nil
}

// parseFrontmatter reads the top-level scalar members of the stored front matter, keyed by lower-cased name; the
// first of a repeated key wins (the one shared reader, indexer/frontmatter).
func parseFrontmatter(raw string) map[string]string { return frontmatter.Scalars(raw) }

// firstSeen is when the document first appeared: its record's creation time, else (an untracked file) when it
// was first seen on disk.
func firstSeen(ctx context.Context, t *Target, row *store.SnapshotDocumentRecord) (time.Time, bool, error) {
	docs := t.Repo.Readers().Documents
	rec, err := docs.Document(ctx, row.Doc)
	if err != nil {
		return time.Time{}, false, err
	}
	if !rec.Created.IsZero() {
		return rec.Created, true, nil
	}
	return docs.FirstSeen(ctx, row.Path)
}
