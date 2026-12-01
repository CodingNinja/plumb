// Package searchproj projects the text of a snapshot's documents into the exact-search index (AM1 S2, S3).
//
// The projection is content-addressed and never part of the data's transaction: CatchUp asks the store which of a
// snapshot's contents are not projected yet, reads their bytes through the repository reader (S27), cuts every
// section out of them by the byte range the extraction stored, and hands the text to store.SearchIndex.ProjectContent
// (a write on the projection's own lane, S31). Each call is bounded (S10), so a first catch-up of a large repository
// spans several calls, and a per-repository single flight keeps concurrent searches from projecting the same
// contents twice.
package searchproj

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/store"
)

// The bounds of one CatchUp call (S10): the most contents it projects and the most blob bytes it reads. The first
// content of a call is always read, so one huge document cannot stall catch-up for good.
const (
	MaxContents = 200
	MaxBytes    = 8 << 20
)

// Doc is a document of the snapshot being caught up.
type Doc struct {
	Path    core.RepoPath
	Content core.ContentOID
}

// Blobs reads a document's bytes. ok is false when they cannot be read without side effects (not fetched, an
// offline volume, an object that is gone); the content is then skipped and counted.
type Blobs interface {
	Read(ctx context.Context, d Doc) (data []byte, ok bool, err error)
}

// Deps are what CatchUp works with. Index and Contents are the repository's stores; Key names the repository for
// the single flight (its id).
type Deps struct {
	Key      string
	Index    store.SearchIndex
	Contents store.ContentReader
	Blobs    Blobs
	Clock    clock.Clock
	Log      *slog.Logger
}

// Progress is what one CatchUp call did. Remaining counts the contents still unprojected (bounded by this call's
// limits, or not reachable); Skipped counts contents that cannot be projected at all (LFS pointers, generated
// files, unreadable bytes, bytes that no longer match the stored content) and are not part of Remaining.
type Progress struct {
	Projected, Remaining, Skipped int
	Elapsed                       time.Duration
}

// flights holds one lock per repository: a channel of capacity 1, so a waiter can leave when its context ends.
var flights sync.Map // string -> chan struct{}

// CatchUp projects the contents of docs that the index has not projected yet, up to MaxContents and MaxBytes. A
// second CatchUp for the same repository waits for the first, then finds nothing left to do for the contents the
// first projected. It returns early with ctx's error when ctx ends while waiting.
func CatchUp(ctx context.Context, d *Deps, docs []Doc) (Progress, error) {
	started := d.Clock.Now()
	lock, _ := flights.LoadOrStore(d.Key, make(chan struct{}, 1))
	ch := lock.(chan struct{})
	select {
	case ch <- struct{}{}:
	case <-ctx.Done():
		return Progress{}, ctx.Err()
	}
	defer func() { <-ch }()

	var p Progress
	pending, err := unprojected(ctx, d.Index, docs)
	if err != nil {
		return p, err
	}
	var bytesRead int
	for i, doc := range pending {
		if p.Projected >= MaxContents || (bytesRead >= MaxBytes && p.Projected+p.Skipped > 0) {
			p.Remaining = len(pending) - i
			break
		}
		n, projected, err := project(ctx, d, doc)
		if err != nil {
			return p, err
		}
		bytesRead += n
		if projected {
			p.Projected++
		} else {
			p.Skipped++
		}
	}
	p.Elapsed = d.Clock.Now().Sub(started)
	if d.Log != nil && (p.Projected > 0 || p.Remaining > 0) {
		d.Log.DebugContext(ctx, "searchproj: catch-up", "projected", p.Projected, "remaining", p.Remaining,
			"skipped", p.Skipped, "elapsed", p.Elapsed)
	}
	return p, nil
}

// Rebuild clears the projection and catches it up once (bounded, like CatchUp: Remaining says what a later
// search still has to project).
func Rebuild(ctx context.Context, d *Deps, docs []Doc) (Progress, error) {
	if err := d.Index.Rebuild(ctx); err != nil {
		return Progress{}, err
	}
	return CatchUp(ctx, d, docs)
}

// unprojected returns docs without the contents the index has projected, one doc per content, in order.
func unprojected(ctx context.Context, idx store.SearchIndex, docs []Doc) ([]Doc, error) {
	var uniq []Doc
	seen := map[core.ContentOID]bool{}
	for _, d := range docs {
		if d.Content.IsZero() || seen[d.Content] {
			continue
		}
		seen[d.Content] = true
		uniq = append(uniq, d)
	}
	var out []Doc
	for chunk := range slices.Chunk(uniq, store.MaxLimit) {
		oids := make([]core.ContentOID, len(chunk))
		for i, d := range chunk {
			oids[i] = d.Content
		}
		done, err := idx.Projected(ctx, oids)
		if err != nil {
			return nil, err
		}
		for _, d := range chunk {
			if !done[d.Content] {
				out = append(out, d)
			}
		}
	}
	return out, nil
}

// project reads one content and writes its projection. n is the bytes read; projected is false for a content that
// is skipped.
func project(ctx context.Context, d *Deps, doc Doc) (n int, projected bool, err error) {
	rec, err := d.Contents.Content(ctx, doc.Content)
	if err != nil {
		if errors.Is(err, store.ErrNotFound) {
			return 0, false, nil
		}
		return 0, false, err
	}
	if rec.IsLFSPointer || rec.GeneratedReason != "" {
		return 0, false, nil
	}
	data, ok, err := d.Blobs.Read(ctx, doc)
	if err != nil {
		if ctx.Err() != nil {
			return 0, false, ctx.Err()
		}
		if d.Log != nil {
			d.Log.WarnContext(ctx, "searchproj: content unreadable, skipped", "path", doc.Path.String(), "err", err)
		}
		return 0, false, nil
	}
	// Bytes that are not the stored content's (an edited worktree file read in place of an object) would project
	// text the extraction never saw: skip them; the next reconcile stores the new content.
	if !ok || len(data) != rec.ByteSize {
		return len(data), false, nil
	}
	secs, err := sections(ctx, d.Contents, doc.Content)
	if err != nil {
		return len(data), false, err
	}
	t := store.SectionTexts{OID: doc.Content, Path: doc.Path.String(), Title: rec.Title}
	for i := range secs {
		t.Sections = append(t.Sections, sectionText(data, &secs[i]))
	}
	if err := d.Index.ProjectContent(ctx, t); err != nil {
		if errors.Is(err, store.ErrNotFound) { // re-extracted behind us: the next call sees the new rows
			return len(data), false, nil
		}
		return len(data), false, fmt.Errorf("searchproj: project %s: %w", doc.Path, err)
	}
	return len(data), true, nil
}

func sections(ctx context.Context, cr store.ContentReader, oid core.ContentOID) ([]store.SectionRecord, error) {
	var out []store.SectionRecord
	for page := (store.Page{}).Normalize(); ; {
		rows, next, err := cr.Sections(ctx, oid, page)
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

// sectionText cuts the section's own text out of data: its byte range without the heading line (and the underline
// of a setext heading). A range outside the data is clamped.
func sectionText(data []byte, s *store.SectionRecord) store.SectionText {
	start := min(max(s.StartByte, 0), len(data))
	end := min(max(s.EndByte, start), len(data))
	body := data[start:end]
	if s.Level >= 1 {
		body = afterHeading(body)
	}
	return store.SectionText{
		Ordinal: s.Ordinal, Heading: strings.ToValidUTF8(s.Heading, "�"), Body: strings.ToValidUTF8(string(body), "�"),
	}
}

// afterHeading drops the first line of b, and a second line that only underlines a setext heading.
func afterHeading(b []byte) []byte {
	first, rest, _ := bytes.Cut(b, []byte("\n"))
	if bytes.HasPrefix(bytes.TrimLeft(first, " "), []byte("#")) {
		return rest
	}
	second, tail, _ := bytes.Cut(rest, []byte("\n"))
	if t := bytes.TrimRight(bytes.TrimSpace(second), "\r"); len(t) > 0 &&
		(len(bytes.Trim(t, "=")) == 0 || len(bytes.Trim(t, "-")) == 0) {
		return tail
	}
	return rest
}

// FromSource reads documents through the repository reader (S27): the committed object, else, for a document of a
// worktree (an uncommitted edit has no object), the file as it is now.
func FromSource(src repo.Source, worktree string) Blobs {
	return sourceBlobs{src: src, worktree: worktree}
}

type sourceBlobs struct {
	src      repo.Source
	worktree string
}

func (s sourceBlobs) Read(ctx context.Context, d Doc) ([]byte, bool, error) {
	blob, avail, err := s.src.ReadBlob(ctx, d.Content)
	if err != nil {
		return nil, false, err
	}
	if avail == repo.Present {
		return blob.Data, true, nil
	}
	if s.worktree == "" {
		return nil, false, nil
	}
	data, avail, err := s.src.ReadFile(ctx, s.worktree, d.Path)
	if err != nil || avail != repo.Present {
		return nil, false, nil //nolint:nilerr // a file that cannot be read now is an unreadable content, not a failed call
	}
	return data, true, nil
}
