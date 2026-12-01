package derive

import (
	"context"
	"fmt"
	"slices"
	"strings"

	adapter "plumb.app/backend/internal/adapters/contract"
	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/engine"
	"plumb.app/backend/internal/engines/integrity"
	"plumb.app/backend/internal/store"
)

// One history walk per derive run (greenfield report WP2, decision D2): an unresolved mention counts against a
// document only when the repository's history shows its target was deleted or renamed away. integrity, validity,
// freshness and instrules all ask that question; goneHistory answers it once per Runner.Run for every unresolved
// link of every snapshot document (agent instruction files included) and the four engines read the same answer
// through integrity.Gone and integrity.Deleted. None of them walks history on its own.

// goneCache holds goneHistory's answer for the length of one Runner.Run. Engines run one after another in a run, so
// it needs no lock. It is not kept across runs: a working copy changes without its tip commit changing.
type goneCache struct {
	tree *integrity.Tree
	err  error
	done bool
	// texts are the documents whose sentences were read in this run (mentionSentence), by content.
	texts map[core.ContentOID]*blockText
}

// goneReads are the input columns goneHistory reads; every engine that calls it declares them in Spec().Reads.
var goneReads = []engine.Column{
	"snapshots.tip_commit_id", "snapshot_documents.doc_id", "snapshot_documents.path", "snapshot_documents.content_id",
	"links.kind", "links.raw", "links.target_path", "links.target_anchor", "links.line", "links.start_byte",
	"links.end_byte", "link_resolutions.status", "link_resolutions.target_file_path", "link_resolutions.renamed_to",
	"commits.oid", "commits.parent_oids", "commits.committer_time",
	"commit_files.commit_id", "commit_files.path", "commit_files.old_path", "commit_files.status",
	"commit_files.blob_oid", "commit_files.old_blob_oid",
}

// withGoneReads returns reads plus goneReads, each column once, in the order first seen.
func withGoneReads(reads ...engine.Column) []engine.Column {
	out := slices.Clone(reads)
	for _, c := range goneReads {
		if !slices.Contains(out, c) {
			out = append(out, c)
		}
	}
	return out
}

// goneHistory returns what history says is gone for env's snapshot: a Tree with only DeletedPaths and
// DeletedSymbols filled, for every unresolved link of every snapshot document. Inside a Runner.Run the first call
// walks history and later calls return the same tree; outside a run (an engine driven directly by a test) each call
// walks again. Callers must not modify the returned tree's maps.
func goneHistory(ctx context.Context, env *Env) (*integrity.Tree, error) {
	if c := env.gone; c != nil && c.done {
		return c.tree, c.err
	}
	tree, err := walkGoneHistory(ctx, env)
	if c := env.gone; c != nil && ctx.Err() == nil {
		c.tree, c.err, c.done = tree, err, true
	}
	return tree, err
}

func walkGoneHistory(ctx context.Context, env *Env) (*integrity.Tree, error) {
	if env.Documents == nil || env.Contents == nil || env.Links == nil {
		return nil, fmt.Errorf("%w: the history of what is gone needs the Documents, Contents and Links", ErrInput)
	}
	snap, err := pageAll(func(p store.Page) ([]store.SnapshotDocumentRecord, store.Cursor, error) {
		return env.Documents.SnapshotDocuments(ctx, env.Key, p)
	})
	if err != nil {
		return nil, fmt.Errorf("gone: documents: %w", err)
	}
	docs := make([]integrity.Doc, 0, len(snap))
	for i := range snap {
		d := &snap[i]
		links, err := integrityLinks(ctx, env, d)
		if err != nil {
			return nil, err
		}
		docs = append(docs, integrity.Doc{ID: d.Doc.String(), Path: d.Path.String(), ContentOID: d.Content.String(), Intent: d.Intent, Links: links})
	}
	tree := &integrity.Tree{Disk: copyDisk(ctx, env)}
	if tree.DeletedPaths, tree.DeletedSymbols, err = integrityHistory(ctx, env, docs); err != nil {
		return nil, err
	}
	return tree, nil
}

// goneLink is the integrity view of one link and its resolution in the snapshot: what integrity.Gone and
// integrity.Deleted read.
func goneLink(rec *store.LinkRecord, r *store.LinkResolution) integrity.Link {
	return integrity.Link{
		Ordinal: rec.Key.Ordinal, Kind: rec.Kind, Raw: rec.Raw, Written: rec.TargetPath, Anchor: rec.TargetAnchor,
		Line: rec.Line, StartByte: rec.StartByte, EndByte: rec.EndByte, Status: string(r.Status),
		TargetFile: r.TargetFile.String(), RenamedTo: r.RenamedTo.String(),
	}
}

// isGone reports whether l is a mention whose target history shows was deleted or renamed away (integrity.Gone).
func isGone(l *integrity.Link, t *integrity.Tree) bool {
	_, ok := integrity.Gone(l, t)
	return ok
}

// mentionSentence returns the sentence of document d that the link rec is written in, or "" when the document's
// bytes cannot be read. integrity.Narrated reads it: a sentence that itself says its target was removed is history,
// not a dead pointer. Only unresolved mentions are looked up, so a document without any is never read.
func mentionSentence(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord, rec *store.LinkRecord) string {
	if env.Extractor == nil || rec.Line < 1 {
		return ""
	}
	var t *blockText
	if c := env.gone; c != nil {
		t = c.texts[d.Content]
	}
	if t == nil {
		src, ok := docBytes(ctx, env, d)
		if !ok {
			return ""
		}
		t = newBlockText(src)
		if c := env.gone; c != nil {
			if c.texts == nil {
				c.texts = map[core.ContentOID]*blockText{}
			}
			c.texts[d.Content] = t
		}
	}
	if rec.Line > len(t.lines) {
		return ""
	}
	lo, hi := t.block(rec.Line)
	start := t.starts[lo-1]
	block := string(t.src[start:t.end(hi)])
	at := rec.StartByte - start
	if at < 0 || at > len(block) {
		at = t.starts[rec.Line-1] - start
	}
	return sentenceAt(block, at)
}

// sentenceAt returns the sentence of text that holds byte offset at: from the end of the sentence before it to the
// next ".", "!" or "?" that is followed by white space or the end. A dot inside a path ("a/b.md") ends nothing.
func sentenceAt(text string, at int) string {
	ends := func(i int) bool {
		return (text[i] == '.' || text[i] == '!' || text[i] == '?') && (i+1 == len(text) || text[i+1] == ' ' || text[i+1] == '\n' || text[i+1] == '\t')
	}
	at = max(0, min(at, len(text)))
	lo, hi := 0, len(text)
	for i := at - 1; i >= 0; i-- {
		if ends(i) {
			lo = i + 1
			break
		}
	}
	for i := at; i < len(text); i++ {
		if ends(i) {
			hi = i + 1
			break
		}
	}
	return strings.Join(strings.Fields(text[lo:hi]), " ")
}

// docBytes returns the bytes of document d as the snapshot shows it. A committed document is read by its content id.
// A document that is not committed yet (new or edited in a checked-out copy) has a content id git holds no object
// for, so it is read from the copy's own file: without this, every rule that reads a document's words is blind to
// exactly the documents someone is writing right now.
func docBytes(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) ([]byte, bool) {
	if env.Extractor == nil {
		return nil, false
	}
	src, avail, err := docRead(ctx, env, d)
	return src, err == nil && avail == repo.Present
}

// docRead is docBytes for the rules that tell a read failure from an unreadable document: the committed bytes of d, or
// (for a copy that has files of its own) the copy's file when git holds no object for d's content id.
func docRead(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) ([]byte, repo.Availability, error) {
	src, avail, err := env.Extractor.Bytes(ctx, d.Content, d.Path)
	if err != nil || avail == repo.Present || !hasOwnFiles(env) {
		return src, avail, err
	}
	return env.Extractor.Bytes(ctx, core.ContentOID{}, d.Path)
}

// docOutput is docRead for the adapter output of a document.
func docOutput(ctx context.Context, env *Env, d *store.SnapshotDocumentRecord) (adapter.Output, repo.Availability, error) {
	out, avail, err := env.Extractor.Output(ctx, d.Content, d.Path)
	if err != nil || avail == repo.Present || !hasOwnFiles(env) {
		return out, avail, err
	}
	return env.Extractor.Output(ctx, core.ContentOID{}, d.Path)
}

// hasOwnFiles reports whether the snapshot is a checked-out copy, which can hold files git has no object for.
func hasOwnFiles(env *Env) bool {
	return env.Key.Kind == store.SnapshotWorktree || env.Key.Kind == store.SnapshotFolder
}
