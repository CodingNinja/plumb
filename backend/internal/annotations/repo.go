package annotations

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/engines/ledgerview"
)

// Read returns the shared file in the main worktree (or plain folder) of the repository src reads. ok is false when
// there is none, or it cannot be read without fetching it (offline volume, sparse checkout, dataless file).
func Read(ctx context.Context, src repo.Source) (data []byte, ok bool, err error) {
	if src == nil {
		return nil, false, nil
	}
	facts, err := src.Facts(ctx)
	if err != nil {
		return nil, false, err
	}
	rp, err := core.ParseRepoPath(Path)
	if err != nil {
		return nil, false, err
	}
	data, avail, err := src.ReadFile(ctx, facts.WorktreeRoot, rp)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case avail != "" && avail != repo.Present:
		return nil, false, nil
	}
	return data, true, nil
}

// WithFile is led with the repository's shared file overlaid (Overlay: the ledger wins). It is what L2 derives
// from, so every check (and `plumb check`, which runs through the daemon) honours the file. Without a file, or
// when the file cannot be read or is not valid, it is led itself: the file is an optional input and never stops a
// run; the problem is logged.
func WithFile(ctx context.Context, src repo.Source, led *ledgerview.Snapshot, log *slog.Logger) *ledgerview.Snapshot {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	data, ok, err := Read(ctx, src)
	if err != nil {
		log.WarnContext(ctx, "annotations: shared file not read; using the ledger only", "path", Path, "err", err)
		return led
	}
	if !ok {
		return led
	}
	f, err := Parse(data)
	if err != nil {
		log.WarnContext(ctx, "annotations: shared file not used", "path", Path, "err", err)
		return led
	}
	if f.Skipped > 0 {
		log.WarnContext(ctx, "annotations: shared file entries left out (not valid)", "path", Path, "skipped", f.Skipped)
	}
	rows, st := Overlay(led, &f.File)
	if st.Added == 0 {
		return led
	}
	out, err := ledgerview.New(led.RepoID(), &rows)
	if err != nil {
		log.WarnContext(ctx, "annotations: shared file not used", "path", Path, "err", err)
		return led
	}
	return out
}

// WriteFile writes data to Path under root atomically (a temp file in .plumb/, synced, then renamed over the file),
// creating .plumb/ when needed. It never writes outside root: a .plumb that is a link out of the folder is refused.
func WriteFile(root string, data []byte) error {
	r, err := os.OpenRoot(root)
	if err != nil {
		return fmt.Errorf("annotations: open %s: %w", root, err)
	}
	defer func() { _ = r.Close() }()
	dir := filepath.Dir(filepath.FromSlash(Path))
	if err := r.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("annotations: create %s: %w", dir, err)
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	tmp := filepath.Join(dir, ".annotations.json.tmp-"+hex.EncodeToString(b[:]))
	f, err := r.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("annotations: write %s: %w", Path, err)
	}
	_, werr := f.Write(data)
	serr := f.Sync()
	cerr := f.Close()
	if err := errors.Join(werr, serr, cerr); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("annotations: write %s: %w", Path, err)
	}
	if err := r.Rename(tmp, filepath.FromSlash(Path)); err != nil {
		_ = r.Remove(tmp)
		return fmt.Errorf("annotations: write %s: %w", Path, err)
	}
	return nil
}

// WaitingDoc is one document that judgments wait for: their doc id is not in the current index (and no doc alias
// re-attached it), so they apply to nothing until the document comes back (§9.1.2). They are never deleted.
type WaitingDoc struct {
	DocUID string
	// Path is where the document was when it was last judged (its latest anchor); "" when unknown.
	Path string
	// Kinds are the kinds of judgment waiting, as the file names them (doc_overrides, verifications, ...), sorted.
	Kinds []string
	Count int
	// Since is the document's latest anchor time (when it was last seen), Unix ms; 0 when unknown.
	Since int64
}

// Waiting lists the documents f's judgments name that live says are not in the current index, by path then id.
// f is Build's output (document ids already canonical); led gives the anchors.
func Waiting(f *File, led *ledgerview.Snapshot, live func(docUID string) bool) []WaitingDoc {
	byDoc := map[string]*WaitingDoc{}
	note := func(uid, kind string) {
		if uid == "" || live(uid) {
			return
		}
		w := byDoc[uid]
		if w == nil {
			w = &WaitingDoc{DocUID: uid}
			byDoc[uid] = w
		}
		if !slices.Contains(w.Kinds, kind) {
			w.Kinds = append(w.Kinds, kind)
		}
		w.Count++
	}
	for i := range f.FindingStates {
		note(f.FindingStates[i].DocUID, "finding_states")
	}
	for i := range f.Suppressions {
		note(f.Suppressions[i].DocUID, "suppressions")
	}
	for i := range f.DocOverrides {
		note(f.DocOverrides[i].DocUID, "doc_overrides")
	}
	for i := range f.Verifications {
		note(f.Verifications[i].DocUID, "verifications")
	}
	if len(byDoc) == 0 {
		return nil
	}
	rows := led.Rows()
	for i := range rows.DocAnchors {
		a := &rows.DocAnchors[i]
		w := byDoc[led.Canonical(a.DocID)]
		if w == nil || a.CapturedAt < w.Since {
			continue
		}
		w.Path, w.Since = a.Path, a.CapturedAt
	}
	out := make([]WaitingDoc, 0, len(byDoc))
	for _, w := range byDoc {
		slices.Sort(w.Kinds)
		out = append(out, *w)
	}
	slices.SortFunc(out, func(a, b WaitingDoc) int {
		return cmp.Or(strings.Compare(a.Path, b.Path), strings.Compare(a.DocUID, b.DocUID))
	})
	return out
}
