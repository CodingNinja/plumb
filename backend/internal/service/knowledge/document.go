package knowledge

import (
	"context"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
	"plumb.app/backend/internal/store/files"
	recindex "plumb.app/backend/internal/store/records/index"
)

const (
	defaultMaxTokens = 1500
	// outlineEntryOverhead is the bytes the JSON around one outline entry's strings and line number take.
	outlineEntryOverhead = 40
	maxNearest           = 5
)

func getDocumentOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.KnowledgeGetDocumentParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	if p.Doc == "" && p.Path == "" {
		return nil, fmt.Errorf("%w: give doc or path", gen.ErrInvalidParams)
	}
	part := p.Part
	if part == "" {
		part = gen.KnowledgeDocumentPartOutline
	}
	if part == gen.KnowledgeDocumentPartSection && p.Section == "" {
		return nil, fmt.Errorf("%w: section is required for part section", gen.ErrInvalidParams)
	}
	budget := int(p.MaxTokens)
	if budget == 0 {
		budget = defaultMaxTokens
	}
	repoPath := p.RepoPath
	if repoPath == "" && filepath.IsAbs(p.Path) {
		repoPath = p.Path // an absolute file path implies its own repository
	}
	t, err := Resolve(ctx, call.Runtime, repoPath)
	if err != nil {
		return nil, err
	}
	r := t.Repo
	rec, err := findDocument(ctx, &t, p.Doc, p.Path)
	if err != nil {
		return nil, err
	}
	secs, err := sectionsOf(ctx, r, rec.Content)
	if err != nil {
		return nil, err
	}
	content, err := r.Readers().Contents.Content(ctx, rec.Content)
	if err != nil {
		return nil, err
	}
	res := &gen.KnowledgeDocumentResult{
		Index: Envelope(&t), Trust: gen.TrustNotice,
		Doc: gen.KnowledgeDocRef{DocID: rec.Doc.String(), Path: Clean(rec.Path.String()), Title: Clean(content.Title)},
	}
	switch part {
	case gen.KnowledgeDocumentPartSection:
		i, err := pickSection(secs, p.Section)
		if err != nil {
			return nil, err
		}
		start, end := sectionRange(secs, i)
		res.Content, err = readText(ctx, &t, &rec, start, end, budget, secs[i].Anchor)
		if err != nil {
			return nil, err
		}
	case gen.KnowledgeDocumentPartFull:
		res.Content, err = readText(ctx, &t, &rec, 0, -1, budget, "")
		if err != nil {
			return nil, err
		}
	default:
		res.Outline = outline(secs, budget)
	}
	if extra := includeText(ctx, &t, &rec, p.Include); extra != "" {
		res.Content = strings.TrimSpace(res.Content + "\n\n" + extra)
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &t.Snapshot); err != nil {
		return nil, err
	}
	return res, nil
}

// includeMost caps the rows one include lists, so a large document cannot flood an agent's context.
const includeMost = 30

// includeText renders the extra parts an agent asked for with include (APP_DESIGN 12.2.1), as plain lists after the
// document text, in the order asked. A part whose store this repository does not have says so in one line, never
// an empty list as if nothing was found. history is answered by get_history and named here.
func includeText(ctx context.Context, t *Target, rec *store.SnapshotDocumentRecord, include []gen.KnowledgeDocumentInclude) string {
	var out []string
	seen := map[gen.KnowledgeDocumentInclude]bool{}
	page := store.Page{Limit: store.MaxLimit}
	for _, in := range include {
		if seen[in] {
			continue
		}
		seen[in] = true
		var lines []string
		switch in {
		case gen.KnowledgeDocumentIncludeClaims:
			cr, ok := storeOf(t.Repo, func(f *files.IndexFile, id string) (store.ClaimReader, error) { return recindex.NewClaims(f.DB(), id) })
			if !ok {
				lines = []string{"Not available: this repository has no claim index."}
				break
			}
			cs, _, err := cr.ClaimsOfDoc(ctx, rec.Content, rec.Doc, page)
			if err != nil {
				lines = []string{"Not available: the claims could not be read."}
				break
			}
			for i := range cs {
				if i == includeMost {
					lines = append(lines, fmt.Sprintf("… %d more", len(cs)-i))
					break
				}
				l := "- " + Clean(cs[i].Text) + " (" + string(cs[i].Assertion) + ")"
				if cs[i].EpistemicLabel != "" {
					l += " [" + Clean(cs[i].EpistemicLabel) + "]"
				}
				lines = append(lines, l)
			}
			if len(cs) == 0 {
				lines = []string{"None found."}
			}
		case gen.KnowledgeDocumentIncludeFindings:
			fr, ok := storeOf(t.Repo, func(f *files.IndexFile, id string) (store.FindingReader, error) { return recindex.NewFindings(f.DB(), id) })
			if !ok {
				lines = []string{"Not available: findings have not been built for this repository."}
				break
			}
			fs, _, err := fr.Findings(ctx, t.Snapshot.Key, store.FindingFilter{SubjectKind: engine.NodeDoc, SubjectID: rec.Doc.String()}, page)
			if err != nil {
				lines = []string{"Not available: the findings could not be read."}
				break
			}
			for i := range fs {
				if i == includeMost {
					lines = append(lines, fmt.Sprintf("… %d more", len(fs)-i))
					break
				}
				l := "- " + Clean(fs[i].Title) + " (" + string(fs[i].Severity) + ", " + string(fs[i].Category) + ")"
				if fs[i].Subject.Line > 0 {
					l += fmt.Sprintf(" line %d", fs[i].Subject.Line)
				}
				lines = append(lines, l)
			}
			if len(fs) == 0 {
				lines = []string{"None found."}
			}
		case gen.KnowledgeDocumentIncludeLinks:
			lines = linkLines(ctx, t, rec, page)
		case gen.KnowledgeDocumentIncludeAuthority:
			sr, ok := scoresOf(t.Repo)
			if !ok {
				lines = []string{"Not available: scores have not been built for this repository."}
				break
			}
			rows, _, err := sr.DocScores(ctx, t.Snapshot.Key, page)
			if err != nil {
				lines = []string{"Not available: the scores could not be read."}
				break
			}
			lines = []string{"Not scored yet."}
			for i := range rows {
				if rows[i].Doc != rec.Doc {
					continue
				}
				lines = []string{fmt.Sprintf("Authority score %d", rows[i].Authority)}
				if rows[i].AuthorityRank != nil {
					lines[0] += fmt.Sprintf(", rank %d", *rows[i].AuthorityRank)
				}
				lines = append(lines, "Freshness: "+string(rows[i].Band)+", "+string(rows[i].Validity))
				if e := Clean(rows[i].Explanation); e != "" {
					lines = append(lines, "Why: "+e)
				}
				break
			}
		case gen.KnowledgeDocumentIncludeHistory:
			lines = []string{"Use get_history with this document for the commits that changed it."}
		default:
			continue
		}
		out = append(out, "## "+string(in)+"\n"+strings.Join(lines, "\n"))
	}
	return strings.Join(out, "\n\n")
}

// linkLines lists what the document links to (with the state of each link) and how many documents link to it.
func linkLines(ctx context.Context, t *Target, rec *store.SnapshotDocumentRecord, page store.Page) []string {
	ls, _, err := t.Repo.Readers().Contents.Links(ctx, rec.Content, page)
	if err != nil {
		return []string{"Not available: the links could not be read."}
	}
	status := map[int]store.LinkStatus{}
	if rs, _, err := t.Repo.Readers().Resolutions.ResolutionsFor(ctx, t.Snapshot.Key, rec.Content, page); err == nil {
		for i := range rs {
			status[rs[i].Link.Ordinal] = rs[i].Status
		}
	}
	var lines []string
	for i := range ls {
		if i == includeMost {
			lines = append(lines, fmt.Sprintf("… %d more links", len(ls)-i))
			break
		}
		target := ls[i].TargetPath
		if ls[i].TargetAnchor != "" {
			target += "#" + ls[i].TargetAnchor
		}
		if target == "" {
			target = ls[i].Raw
		}
		l := fmt.Sprintf("- line %d: %s", ls[i].Line, Clean(target))
		if st := status[ls[i].Key.Ordinal]; st != "" {
			l += " (" + string(st) + ")"
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		lines = []string{"Links out: none."}
	}
	if in, _, err := t.Repo.Readers().Resolutions.InboundSources(ctx, t.Snapshot.Key, rec.Path.String(), page); err == nil {
		lines = append(lines, fmt.Sprintf("Linked from %d places.", len(in)))
	}
	return lines
}

// findDocument finds the document in the target's snapshot by uid, else by path (absolute inside the worktree
// root, or repository-relative).
func findDocument(ctx context.Context, t *Target, doc, path string) (store.SnapshotDocumentRecord, error) {
	docs := t.Repo.Readers().Documents
	key := t.Snapshot.Key
	if doc != "" {
		uid, err := core.ParseDocUID(doc)
		if err != nil {
			return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: doc: %w", gen.ErrInvalidParams, err)
		}
		at, err := kit.DocumentIn(ctx, docs, key, uid)
		if err != nil {
			return store.SnapshotDocumentRecord{}, err
		}
		return usable(&at, doc)
	}
	rel := path
	if filepath.IsAbs(path) {
		r, err := relTo(t.WorktreeRoot, path)
		if err != nil {
			return store.SnapshotDocumentRecord{}, err
		}
		rel = r
	}
	rp, err := core.ParseRepoPath(rel)
	if err != nil {
		return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: path: %w", gen.ErrInvalidParams, err)
	}
	at, err := docs.DocumentAt(ctx, key, rp)
	if err != nil {
		return store.SnapshotDocumentRecord{}, err
	}
	return usable(&at, path)
}

// usable refuses a tombstone (an overlay's deletion has no content).
func usable(at *store.SnapshotDocumentRecord, what string) (store.SnapshotDocumentRecord, error) {
	if at.Status == store.FileTombstone || at.Content.IsZero() {
		return store.SnapshotDocumentRecord{}, fmt.Errorf("%w: %s has no content in this snapshot", store.ErrNotFound, what)
	}
	return *at, nil
}

// relTo makes the absolute path p relative to root, trying the symlink-resolved forms too.
func relTo(root, p string) (string, error) {
	for _, a := range forms(p) {
		for _, b := range forms(root) {
			if under(a, b) && a != b {
				rel, err := filepath.Rel(b, a)
				if err == nil {
					return filepath.ToSlash(rel), nil
				}
			}
		}
	}
	return "", fmt.Errorf("%w: path %q is not inside %s", gen.ErrInvalidParams, p, root)
}

func sectionsOf(ctx context.Context, r kit.Repo, oid core.ContentOID) ([]store.SectionRecord, error) {
	var out []store.SectionRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := r.Readers().Contents.Sections(ctx, oid, page)
		if err != nil {
			return nil, err
		}
		out = append(out, rows...)
		if next == "" {
			return out, nil
		}
		page.Cursor = next
	}
}

// outline lists the sections with level >= 1 and drops the deepest level first until the entries fit budget
// tokens; when only the top level is left it keeps the first entries that fit (at least one).
func outline(secs []store.SectionRecord, budget int) []gen.KnowledgeOutlineEntry {
	var kept []*store.SectionRecord
	for i := range secs {
		if secs[i].Level >= 1 {
			kept = append(kept, &secs[i])
		}
	}
	size := func(es []*store.SectionRecord) int {
		n := 0
		for _, s := range es {
			n += len(s.Anchor) + len(s.Heading) + outlineEntryOverhead
		}
		return n
	}
	for EstimateTokens(size(kept)) > budget {
		deepest := 0
		for _, s := range kept {
			deepest = max(deepest, s.Level)
		}
		if shallowest(kept) == deepest {
			for len(kept) > 1 && EstimateTokens(size(kept)) > budget {
				kept = kept[:len(kept)-1]
			}
			break
		}
		kept = slices.DeleteFunc(kept, func(s *store.SectionRecord) bool { return s.Level == deepest })
	}
	out := make([]gen.KnowledgeOutlineEntry, 0, len(kept))
	for _, s := range kept {
		out = append(out, gen.KnowledgeOutlineEntry{Anchor: Clean(s.Anchor), Title: Clean(s.Heading), Line: int64(s.StartLine)})
	}
	return out
}

func shallowest(es []*store.SectionRecord) int {
	lo := 1 << 30
	for _, s := range es {
		lo = min(lo, s.Level)
	}
	return lo
}

// pickSection finds the section named by ref: the exact anchor, else the one heading that starts with ref followed
// by a space or the end, else anchor_not_found with the nearest anchors.
func pickSection(secs []store.SectionRecord, ref string) (int, error) {
	for i := range secs {
		if secs[i].Level >= 1 && secs[i].Anchor == ref {
			return i, nil
		}
	}
	var hits []int
	for i := range secs {
		if secs[i].Level < 1 {
			continue
		}
		if rest, ok := cutPrefixFold(secs[i].Heading, ref); ok && (rest == "" || rest[0] == ' ') {
			hits = append(hits, i)
		}
	}
	if len(hits) == 1 {
		return hits[0], nil
	}
	cands := hits
	if len(cands) == 0 {
		for i := range secs {
			if secs[i].Level >= 1 {
				cands = append(cands, i)
			}
		}
	}
	slices.SortStableFunc(cands, func(a, b int) int {
		return nearness(secs[a].Anchor, ref) - nearness(secs[b].Anchor, ref)
	})
	var names []string
	for _, i := range cands[:min(maxNearest, len(cands))] {
		names = append(names, Clean(secs[i].Anchor))
	}
	msg := fmt.Sprintf("no section with anchor %q", Clean(ref))
	if len(names) > 0 {
		msg += "; nearest anchors: " + strings.Join(names, ", ")
	}
	return 0, gen.NewApplicationError(gen.PlumbCodeAnchorNotFound, "error.anchor_not_found", msg, false,
		map[string]string{"section": Clean(ref), "nearest": strings.Join(names, ", ")})
}

func cutPrefixFold(s, prefix string) (string, bool) {
	if len(s) < len(prefix) || !strings.EqualFold(s[:len(prefix)], prefix) {
		return s, false
	}
	return s[len(prefix):], true
}

// nearness is a rank, smaller is nearer: anchors containing the reference first, then by edit distance.
func nearness(anchor, ref string) int {
	d := editDistance(strings.ToLower(anchor), strings.ToLower(ref))
	if strings.Contains(strings.ToLower(anchor), strings.ToLower(ref)) {
		return d - 1<<20
	}
	return d
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

// sectionRange is the byte range of section i and all its descendants: from its start to the end of the last
// section after it that is deeper.
func sectionRange(secs []store.SectionRecord, i int) (start, end int) {
	start, end = secs[i].StartByte, secs[i].EndByte
	for j := i + 1; j < len(secs) && secs[j].Level > secs[i].Level; j++ {
		end = max(end, secs[j].EndByte)
	}
	return start, end
}

// readText reads bytes [start, end) of the document (end -1: to the end), cleans them, cuts them at a line
// boundary to budget tokens and wraps them as untrusted content.
func readText(ctx context.Context, t *Target, rec *store.SnapshotDocumentRecord, start, end, budget int, anchor string) (string, error) {
	data, err := readBlob(ctx, t, rec)
	if err != nil {
		return "", err
	}
	if end < 0 || end > len(data) {
		end = len(data)
	}
	start = min(max(start, 0), end)
	text := Clean(strings.ToValidUTF8(string(data[start:end]), "�"))
	return Wrap(rec.Path.String(), anchor, truncate(text, budget)), nil
}

// readBlob reads the content's bytes through the repository reader: the object, else (an uncommitted edit has
// none) the worktree file as it is now.
func readBlob(ctx context.Context, t *Target, rec *store.SnapshotDocumentRecord) ([]byte, error) {
	src := t.Repo.Source()
	blob, avail, err := src.ReadBlob(ctx, rec.Content)
	if err != nil {
		return nil, err
	}
	if avail == repo.Present {
		return blob.Data, nil
	}
	if t.Snapshot.Key.Kind == store.SnapshotWorktree || t.Snapshot.Key.Kind == store.SnapshotFolder {
		data, avail, err := src.ReadFile(ctx, t.WorktreeRoot, rec.Path)
		if err != nil {
			return nil, err
		}
		if avail == repo.Present {
			return data, nil
		}
	}
	return nil, fmt.Errorf("%w: %s", kit.ErrBlobUnavailable, rec.Path)
}

// truncate keeps whole lines of text up to budget tokens and ends with a line that says how many were left out.
func truncate(text string, budget int) string {
	limit := budget * BytesPerToken
	if len(text) <= limit {
		return text
	}
	lines := strings.Split(strings.TrimSuffix(text, "\n"), "\n")
	used, n := 0, 0
	for _, l := range lines {
		if used+len(l)+1 > limit && n > 0 {
			break
		}
		used += len(l) + 1
		n++
	}
	if n == 1 && used > limit { // one line longer than the whole budget: cut it at a character boundary
		cut := limit
		for cut > 0 && !utf8.RuneStart(lines[0][cut]) {
			cut--
		}
		lines[0] = lines[0][:cut]
		if len(lines) == 1 {
			return lines[0] + "\n... line cut at max_tokens (call get_document with a larger max_tokens)"
		}
	}
	more := len(lines) - n
	out := strings.Join(lines[:n], "\n")
	if more == 0 {
		return out
	}
	return out + fmt.Sprintf("\n... %d more lines (call get_document with a larger max_tokens or a deeper section)", more)
}
