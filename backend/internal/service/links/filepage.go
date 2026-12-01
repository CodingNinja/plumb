package links

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/source/contract"
	"plumb.app/backend/internal/store"
)

// maxSentence is the longest sentence files.page returns (the schema's limit), in bytes.
const maxSentence = 400

// filePageOp is files.page: what the index knows about one file for the file page (design/ideas.file-page.md): whether
// the snapshot holds it, its language, and the documents that link to or mention it, each with the line that does it.
// Built from the link resolutions the Connections outline reads; a file nobody mentions still answers, known or not.
func filePageOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.FilesPageParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	path, err := core.ParseRepoPath(p.Path)
	if err != nil {
		return nil, fmt.Errorf("%w: path: %w", gen.ErrInvalidParams, err)
	}
	r, snap, err := call.Scope(ctx, p.Scope)
	if err != nil {
		return nil, err
	}
	page, err := call.Page(p.Cursor, p.Limit)
	if err != nil {
		return nil, err
	}
	res := &gen.FilesPageResult{Path: path.String(), Documents: []gen.FilePageDocument{}}
	switch file, err := r.Readers().Overlays.EffectiveFile(ctx, snap.Key, path); {
	case err == nil:
		res.Known, res.Language = true, file.Language
		if res.Language == "" {
			if l, ok := contract.LanguageOf(file.Path); ok {
				res.Language = string(l)
			}
		}
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	}
	var self core.DocUID
	switch doc, err := r.Readers().Documents.DocumentAt(ctx, snap.Key, path); {
	case err == nil:
		res.IsDocument, self = true, doc.Doc
	case !errors.Is(err, store.ErrNotFound):
		return nil, err
	}
	edges, err := inboundTo(ctx, r, &snap, path.String(), self)
	if err != nil {
		return nil, err
	}
	about := map[string]bool{}
	for i := range edges {
		if edges[i].conn.Doc != nil {
			about[edges[i].conn.Doc.DocUID] = true
		}
	}
	res.DocsAbout = int64(len(about))
	res.LastChanged = lastChangeOf(ctx, r, path, self)
	slice, next, err := slicePage(edges, page)
	if err != nil {
		return nil, err
	}
	res.NextCursor = call.Next(next)
	sources := map[core.ContentOID][]string{}
	for i := range slice {
		e := &slice[i]
		d := gen.FilePageDocument{Doc: *e.conn.Doc, Kind: e.conn.Kind, Status: e.conn.Status, Label: e.conn.Label}
		if e.line > 0 {
			d.Line = int64(e.line)
			lines, ok := sources[e.content]
			if !ok {
				lines = sourceLines(ctx, r, e.content)
				sources[e.content] = lines
			}
			if e.line <= len(lines) {
				d.Sentence = lines[e.line-1]
			}
		}
		res.Documents = append(res.Documents, d)
	}
	if res.Meta, err = kit.MetaOf(ctx, r, &snap); err != nil {
		return nil, err
	}
	return res, nil
}

// sourceLines are the trimmed lines of a stored content, nil when it cannot be read: the sentence is a nicety, never
// a failure of the page.
func sourceLines(ctx context.Context, r kit.Repo, oid core.ContentOID) []string {
	blob, av, err := r.Source().ReadBlob(ctx, oid)
	if err != nil || av != repo.Present || bytes.IndexByte(blob.Data[:min(len(blob.Data), 8192)], 0) >= 0 {
		return nil
	}
	lines := strings.Split(string(blob.Data), "\n")
	for i, l := range lines {
		l = strings.TrimSpace(l)
		if len(l) > maxSentence {
			l = strings.ToValidUTF8(l[:maxSentence], "") + "…"
		}
		lines[i] = l
	}
	return lines
}

// lastChangeScan is how many of the newest commits the last-change search reads for a file that is not a document.
const lastChangeScan = 300

// lastChangeOf finds the newest commit that changed path: a document's newest revision when it is one, else the
// newest of the latest commits that list the path. nil when none is found; the row is a nicety, never a failure.
func lastChangeOf(ctx context.Context, r kit.Repo, path core.RepoPath, self core.DocUID) *gen.FileLastChange {
	rd := r.Readers()
	var c store.StoredCommit
	found := false
	if self != (core.DocUID{}) {
		if revs, _, err := rd.Documents.Revisions(ctx, self, store.Page{Limit: 1}); err == nil && len(revs) > 0 {
			if sc, err := rd.Index.Commit(ctx, revs[0].Commit); err == nil {
				c, found = sc, true
			}
		}
	}
	for page, seen := (store.Page{Limit: 50}).Normalize(), 0; !found && seen < lastChangeScan; {
		commits, next, err := rd.Index.Commits(ctx, page)
		if err != nil {
			return nil
		}
		for i := range commits {
			seen++
			fp := (store.Page{Limit: 500}).Normalize()
			for !found {
				files, fn, err := rd.Index.CommitFiles(ctx, commits[i].Commit.OID, fp)
				if err != nil {
					break
				}
				for j := range files {
					if files[j].Path == path {
						found = true
						break
					}
				}
				if fn == "" {
					break
				}
				fp.Cursor = fn
			}
			if found {
				c = commits[i]
				break
			}
		}
		if next == "" {
			break
		}
		page.Cursor = next
	}
	if !found {
		return nil
	}
	oid := c.Commit.OID.String()
	actor := gen.ActorInfo{Kind: gen.ActorKindHuman, Name: strings.TrimSpace(c.Commit.AuthorName)}
	if c.Commit.AgentKind != "" {
		actor.Kind = gen.ActorKindAgent
		if actor.Name == "" {
			actor.Name = c.Commit.AgentKind
		}
	}
	if actor.Name == "" {
		actor.Name = "unknown"
	}
	short := oid
	if len(short) > 7 {
		short = short[:7]
	}
	return &gen.FileLastChange{Commit: oid, Short: short, At: c.Commit.CommittedAt.UTC(), Actor: actor, Subject: c.Commit.Subject}
}
