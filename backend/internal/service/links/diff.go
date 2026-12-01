package links

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/markdown/parse"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// errBaseUnavailable is the answer for a base no provider serves.
func errBaseUnavailable(base gen.DiffBase) error {
	return &gen.RPCError{
		Code:    int64(gen.ErrorCodeInvalidParams),
		Message: fmt.Sprintf("the diff base %q is not available", base),
		Data: &gen.ErrorData{
			PlumbCode: gen.PlumbCodeInvalidParams, MessageKey: "diff.base_unavailable",
			Details: map[string]string{"path": "base"},
		},
	}
}

func sectionDiffOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.DocumentsSectionDiffParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	uid, err := parseDoc(p.DocUID)
	if err != nil {
		return nil, err
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	// Every base but previous_commit comes from a provider; an unregistered one is refused before any read.
	var provider kit.DiffBaseProvider
	if p.Base != gen.DiffBasePreviousCommit {
		for _, d := range kit.All[kit.DiffBaseProvider](call.Catalogue) {
			if d.Base() == p.Base {
				provider = d
			}
		}
		if provider == nil {
			return nil, errBaseUnavailable(p.Base)
		}
	}
	self, err := locate(ctx, r, &snap, uid)
	if err != nil {
		return nil, err
	}
	if snap.Key.Kind == store.SnapshotFolder {
		// A plain folder has no commit to compare with: history needs git (timeline.ReasonNeedsGit), and the
		// answer is empty rather than every section "added" or an error.
		res := &gen.SectionDiff{DocUID: uid.String(), Base: p.Base, HeadCommit: headCommit(&snap, nil), Sections: []gen.SectionChange{}}
		if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
			return nil, err
		}
		return res, nil
	}
	revs, _, err := r.Readers().Documents.Revisions(ctx, uid, store.Page{Limit: 2})
	if err != nil {
		return nil, err
	}
	res := &gen.SectionDiff{DocUID: uid.String(), Base: p.Base, HeadCommit: headCommit(&snap, revs), Sections: []gen.SectionChange{}}
	var baseOID core.ContentOID
	var baseCommit string
	haveBase := false
	if provider != nil {
		baseOID, haveBase, err = provider.BaseContent(ctx, r, snap, uid)
		if err != nil {
			return nil, err
		}
		if !haveBase {
			res.FellBack = true
		}
	}
	if !haveBase {
		baseOID, baseCommit, haveBase = previousBase(&self, revs)
	}
	if res.FellBack {
		res.Base = gen.DiffBasePreviousCommit
	}
	res.BaseCommit = baseCommit
	changes, err := diffSections(ctx, r, &snap, &self, baseOID, haveBase)
	if err != nil {
		return nil, err
	}
	if res.Sections, res.NextCursor, err = pageChanges(changes, page, call); err != nil {
		return nil, err
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}

func pageChanges(all []gen.SectionChange, page store.Page, call *kit.Call) ([]gen.SectionChange, string, error) {
	rows, next, err := slicePage(all, page)
	if err != nil {
		return nil, "", err
	}
	if rows == nil {
		rows = []gen.SectionChange{}
	}
	return rows, call.Next(next), nil
}

// headCommit is the commit the scope shows: the snapshot's tip, else the document's newest revision, else the
// working tree.
func headCommit(snap *store.Snapshot, revs []store.RevisionRecord) string {
	switch {
	case !snap.Tip.IsZero():
		return snap.Tip.String()
	case len(revs) > 0:
		return revs[0].Commit.String()
	default:
		return "worktree"
	}
}

// previousBase finds the content the previous revision left: when the snapshot shows the newest revision's content
// that revision's PrevContent (committed by the revision after it), else, for an uncommitted edit, the newest
// revision's own content. haveBase is false for a document with no earlier content (every section is added).
func previousBase(self *store.SnapshotDocumentRecord, revs []store.RevisionRecord) (oid core.ContentOID, commit string, haveBase bool) {
	if len(revs) == 0 {
		return core.ContentOID{}, "", false
	}
	newest := &revs[0]
	if newest.Content != self.Content {
		return newest.Content, newest.Commit.String(), !newest.Content.IsZero()
	}
	if newest.PrevContent.IsZero() {
		return core.ContentOID{}, "", false
	}
	if len(revs) > 1 {
		commit = revs[1].Commit.String()
	}
	return newest.PrevContent, commit, true
}

// section is one stored section with its text.
type section struct {
	key  string
	rec  store.SectionRecord
	text string
}

// sectionsOf lists a content's sections in order with their text. Identity is the heading path plus the ordinal
// among sections with the same path. A content the index no longer holds (a historical revision whose row was
// dropped) is parsed from its blob, which gives the same sections the index would have stored.
func sectionsOf(ctx context.Context, r kit.Repo, snap *store.Snapshot, path core.RepoPath, oid core.ContentOID) ([]section, error) {
	data, err := readContent(ctx, r, snap, path, oid)
	if err != nil {
		return nil, err
	}
	recs, err := storedSections(ctx, r.Readers().Contents, oid)
	if errors.Is(err, store.ErrNotFound) {
		if data == nil {
			return nil, fmt.Errorf("sections of %s: %w", oid, kit.ErrBlobUnavailable)
		}
		recs, err = parsedSections(ctx, path, data)
	}
	if err != nil {
		return nil, err
	}
	seen := map[string]int{}
	out := make([]section, len(recs))
	for i := range recs {
		rec := &recs[i]
		out[i] = section{key: fmt.Sprintf("%s\x00%d", rec.Path, seen[rec.Path]), rec: *rec}
		seen[rec.Path]++
		if rec.StartByte >= 0 && rec.StartByte <= rec.EndByte && rec.EndByte <= len(data) {
			out[i].text = string(data[rec.StartByte:rec.EndByte])
		}
	}
	return out, nil
}

func storedSections(ctx context.Context, cr store.ContentReader, oid core.ContentOID) ([]store.SectionRecord, error) {
	if _, err := cr.Content(ctx, oid); err != nil {
		return nil, err
	}
	var recs []store.SectionRecord
	for page := (store.Page{}).Normalize(); ; {
		rs, next, err := cr.Sections(ctx, oid, page)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rs...)
		if next == "" {
			return recs, nil
		}
		page.Cursor = next
	}
}

func parsedSections(ctx context.Context, path core.RepoPath, data []byte) ([]store.SectionRecord, error) {
	res, err := parse.Parse(ctx, data, parse.Options{Path: path.String()})
	if err != nil {
		return nil, err
	}
	out := make([]store.SectionRecord, len(res.Doc.Sections))
	for i := range res.Doc.Sections {
		s := &res.Doc.Sections[i]
		out[i] = store.SectionRecord{
			Ordinal: s.Ordinal, ParentOrdinal: s.Parent, Level: s.Level, Heading: s.Heading, Anchor: s.Anchor, Path: s.Path,
			StartLine: s.Range.StartLine, EndLine: s.Range.EndLine, StartByte: s.Range.StartByte, EndByte: s.Range.EndByte,
			WordCount: s.WordCount, BodySHA256: s.BodySHA256, SimHash: s.SimHash,
		}
	}
	return out, nil
}

// readContent reads the bytes of a content: the object, else (an uncommitted edit has none, and path names the
// head's file) the worktree file as it is now. Text that cannot be read is empty; the section hashes still decide
// what changed.
func readContent(ctx context.Context, r kit.Repo, snap *store.Snapshot, path core.RepoPath, oid core.ContentOID) ([]byte, error) {
	blob, avail, err := r.Source().ReadBlob(ctx, oid)
	if err != nil {
		return nil, err
	}
	if avail == repo.Present {
		return blob.Data, nil
	}
	if snap.Key.Kind == store.SnapshotWorktree && !path.IsZero() {
		data, avail, err := r.Source().ReadFile(ctx, snap.Key.Name, path)
		if err != nil {
			return nil, err
		}
		if avail == repo.Present {
			return data, nil
		}
	}
	return nil, nil
}

// diffSections compares the document's sections with the base's: added and removed by identity, changed when the
// body hash differs. Document order, with the removed sections last.
func diffSections(ctx context.Context, r kit.Repo, snap *store.Snapshot, self *store.SnapshotDocumentRecord, base core.ContentOID, haveBase bool) ([]gen.SectionChange, error) {
	head, err := sectionsOf(ctx, r, snap, self.Path, self.Content)
	if err != nil {
		return nil, err
	}
	var old []section
	if haveBase {
		if old, err = sectionsOf(ctx, r, snap, core.RepoPath{}, base); err != nil {
			return nil, err
		}
	}
	oldBy := make(map[string]int, len(old))
	for i := range old {
		oldBy[old[i].key] = i
	}
	used := make([]bool, len(old))
	out := []gen.SectionChange{}
	for i := range head {
		s := &head[i]
		j, ok := oldBy[s.key]
		switch {
		case !ok:
			out = append(out, change(gen.SectionChangeKindAdded, s, s.text, ""))
		default:
			used[j] = true
			if old[j].rec.BodySHA256 != s.rec.BodySHA256 {
				out = append(out, change(gen.SectionChangeKindChanged, s, s.text, old[j].text))
			}
		}
	}
	for j := range old {
		if !used[j] {
			out = append(out, change(gen.SectionChangeKindRemoved, &old[j], "", old[j].text))
		}
	}
	return out, nil
}

func change(kind gen.SectionChangeKind, s *section, text, oldText string) gen.SectionChange {
	return gen.SectionChange{
		Change: kind, SectionPath: splitPath(s.rec.Path), Heading: strings.TrimSpace(s.rec.Heading),
		Text: text, OldText: oldText, BlockIds: []string{},
	}
}
