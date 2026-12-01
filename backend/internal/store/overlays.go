package store

import (
	"context"
	"errors"
	"iter"
	"time"

	"plumb.app/backend/internal/core"
)

// Errors of the overlay store, wrapped with context; callers test them with errors.Is.
var (
	// ErrOverlayDepth reports an overlay whose base is itself an overlay: overlays are at most one level deep
	// (§10.2), so lookups stay one UNION ALL.
	ErrOverlayDepth = errors.New("store: overlay deeper than one level")
	// ErrSnapshotInUse reports an eviction of a snapshot that another snapshot overlays.
	ErrSnapshotInUse = errors.New("store: snapshot is the base of another snapshot")
)

// OverlayWriter writes the lifecycle of snapshots that IndexTx has no call for: eviction and use. It shares its
// repository's writer lane with IndexWriter (S31), so a call is atomic with its change-feed rows (S4).
type OverlayWriter interface {
	// Update runs fn, which records writes on the OverlayTx, and then applies them in order in units of at most
	// IndexUnitRows rows. If fn returns an error, or a call on the OverlayTx rejects its input, nothing is written.
	Update(ctx context.Context, fn func(OverlayTx) error) error
}

// OverlayTx is the write handle of one OverlayWriter.Update. It is valid only until fn returns, and nothing is read
// inside it.
type OverlayTx interface {
	// DeleteSnapshot evicts the snapshot: the row goes, and with it, by cascade, its files, documents, link
	// resolutions and facts. It appends a "snapshot" delete (entity id "<kind>:<name>", view the snapshot's view,
	// "primary" for the default snapshot) and, if facts were stored, a "facts" delete. An unknown snapshot fails
	// with ErrNotFound and one that other snapshots overlay with ErrSnapshotInUse, both when the write is applied.
	DeleteSnapshot(key SnapshotKey) error
	// TouchSnapshot sets the snapshot's last-use time (the LRU of §10.2) without a feed row: use is bookkeeping,
	// not a change a view shows. An unknown snapshot fails with ErrNotFound when the write is applied.
	TouchSnapshot(key SnapshotKey, at time.Time) error
}

// OverlayReader reads the files of overlay snapshots (§10.2). An overlay stores only the paths that differ from its
// base; its effective files are its own rows without the tombstones, plus the base's rows its own rows do not name.
// Overlays are one level deep: a snapshot whose base is itself an overlay fails with ErrOverlayDepth.
type OverlayReader interface {
	// EffectiveFiles streams the files the snapshot shows, ordered by path. A full snapshot streams its own rows;
	// an overlay streams its own non-tombstone rows UNION ALL the base's rows that no row of the overlay names, in
	// one query. The sequence yields an error (and then ends) for an unknown snapshot (ErrNotFound) or one deeper
	// than one level (ErrOverlayDepth). Breaking out of the loop releases the read at once.
	EffectiveFiles(ctx context.Context, key SnapshotKey) iter.Seq2[SnapshotFile, error]
	// EffectiveFile returns one file of the snapshot's effective view; ErrNotFound if the path is absent, deleted by
	// a tombstone, or the snapshot is unknown.
	EffectiveFile(ctx context.Context, key SnapshotKey, path core.RepoPath) (SnapshotFile, error)
	// EffectiveFilesBetween returns at most limit effective files whose path is >= from and, when to is not empty,
	// < to, ordered by path: one seek into the path-ordered rows, so a caller can walk one folder's children (and
	// skip over a subfolder's whole subtree) without reading the rest of the tree.
	EffectiveFilesBetween(ctx context.Context, key SnapshotKey, from, to string, limit int) ([]SnapshotFile, error)
	// OverlayRows lists only the snapshot's own rows, tombstones included, by path: for an overlay, its difference
	// from the base (the "Not yet in main" list). A full snapshot lists all its rows. An unknown snapshot fails
	// with ErrNotFound.
	OverlayRows(ctx context.Context, key SnapshotKey, page Page) ([]SnapshotFile, Cursor, error)
	// SnapshotsByKind lists the snapshots of one kind by name.
	SnapshotsByKind(ctx context.Context, kind SnapshotKind, page Page) ([]Snapshot, Cursor, error)
}

// LinkStatus is the outcome of resolving one link against a snapshot's tree (§10.5). The values are the CHECK
// values of link_resolutions.status.
type LinkStatus string

// The link statuses.
const (
	LinkOK                LinkStatus = "ok"
	LinkOKNotCheckedOut   LinkStatus = "ok_not_checked_out"
	LinkMissingFile       LinkStatus = "missing_file"
	LinkMissingAnchor     LinkStatus = "missing_anchor"
	LinkCaseMismatch      LinkStatus = "case_mismatch"
	LinkAmbiguous         LinkStatus = "ambiguous"
	LinkOutsideRepo       LinkStatus = "outside_repo"
	LinkIgnoredTarget     LinkStatus = "ignored_target"
	LinkExternalUnchecked LinkStatus = "external_unchecked"
	LinkExternalOK        LinkStatus = "external_ok"
	LinkExternalBroken    LinkStatus = "external_broken"
	LinkMissingSymbol     LinkStatus = "missing_symbol"
	LinkMissingCommand    LinkStatus = "missing_command"
)

// Valid reports whether s is a known status.
func (s LinkStatus) Valid() bool {
	switch s {
	case LinkOK, LinkOKNotCheckedOut, LinkMissingFile, LinkMissingAnchor, LinkCaseMismatch, LinkAmbiguous,
		LinkOutsideRepo, LinkIgnoredTarget, LinkExternalUnchecked, LinkExternalOK, LinkExternalBroken,
		LinkMissingSymbol, LinkMissingCommand:
		return true
	default:
		return false
	}
}

// LinkResolution is what resolving one link of a content gave in one snapshot.
type LinkResolution struct {
	Link   LinkKey
	Status LinkStatus
	// TargetDoc and TargetFile name what the link resolved to; zero if nothing or not a document or file.
	TargetDoc  core.DocUID
	TargetFile core.RepoPath
	// TargetSymbolKey is the resolved code symbol of a symbol mention; "" if none.
	TargetSymbolKey string
	// Candidates are the paths an ambiguous link could mean; nil if none.
	Candidates []string
	// RenamedTo is the path a missing file's lineage says it now has; zero if none.
	RenamedTo core.RepoPath
}

// LinkResolutionWriter writes link resolutions: the result of resolving every link of a content against one
// snapshot's tree (§10.5). Every write appends one "link_resolutions" row per content to the change feed in the same
// unit (S4): entity id the content oid, view the snapshot's view ("primary" for the default snapshot).
type LinkResolutionWriter interface {
	// Update runs fn, which records writes on the LinkResolutionTx, and then applies them in order in units of at
	// most IndexUnitRows resolutions, each atomic with its feed rows and applied on the writer lane (S31). If fn
	// returns an error, or a call rejects its input, nothing is written. A write of up to IndexUnitRows
	// resolutions is one unit and so all or nothing; a larger one can stop between units, and a re-run completes it.
	Update(ctx context.Context, fn func(LinkResolutionTx) error) error
}

// LinkResolutionTx is the write handle of one LinkResolutionWriter.Update. It is valid only until fn returns.
type LinkResolutionTx interface {
	// ReplaceResolutions makes the stored resolutions of the content's links in the snapshot exactly res, which
	// must name links of that content by distinct ordinals. An empty res clears them (a "link_resolutions" delete).
	// An unknown snapshot or content fails with ErrNotFound, and an ordinal beyond the content's links with an
	// error, when the write is applied.
	ReplaceResolutions(snapshot SnapshotKey, content core.ContentOID, res []LinkResolution) error
	// DeleteResolutions removes the content's resolutions in the snapshot. An unknown snapshot fails with
	// ErrNotFound when the write is applied; a content with none is not an error.
	DeleteResolutions(snapshot SnapshotKey, content core.ContentOID) error
}

// LinkResolutionReader reads what LinkResolutionWriter wrote. Lists take a Page (S9, S10) and return the cursor of
// the next page, empty after the last. An overlay holds only the resolutions written for it: nothing is inherited
// from its base here.
type LinkResolutionReader interface {
	// Resolutions lists the snapshot's resolutions by content oid, then link ordinal. An unknown snapshot fails with
	// ErrNotFound.
	Resolutions(ctx context.Context, snapshot SnapshotKey, page Page) ([]LinkResolution, Cursor, error)
	// ResolutionsFor lists the snapshot's resolutions of one content's links by ordinal.
	ResolutionsFor(ctx context.Context, snapshot SnapshotKey, content core.ContentOID, page Page) ([]LinkResolution, Cursor, error)
	// InboundSources lists, by oid, the contents with a resolution in the snapshot whose target file is path,
	// ignoring ASCII case (a missing_file resolution names the path it looked for; a case_mismatch one the file it
	// found). Reverse invalidation re-resolves exactly these when the path's file or anchors change (§10.5). Stored
	// links hold their targets as written, so the resolutions are the only place a target path is resolved.
	InboundSources(ctx context.Context, snapshot SnapshotKey, path string, page Page) ([]core.ContentOID, Cursor, error)
}
