package proposals

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// The plain refusals of proposals.undo. undoChangedMsg is the contract's wording (openrpc proposals.undo).
const (
	undoChangedMsg = "The file changed after Plumb applied this. Undo would lose those changes."
	undoNoCopyMsg  = "Plumb can't undo this change because it has no copy of the file from before. " +
		"Your editor's undo or Git's history can bring the earlier version back."
)

// undoOp takes back a change Plumb applied (APP_DESIGN 4.5.20, HIG: every change can be undone). Only the ledger
// keeps the sha256 of the file before Apply, so the earlier content is rebuilt: the reverse patch for a patch, the
// proposal's base version from git for new content, nothing for a file Apply created. It is written back only when
// its sha256 is the stored one and applying the proposal to it again gives exactly the file as it is now, so
// nothing written since Apply is lost. The write is atomic and keeps the file's mode; nothing is staged.
// Repeats with the same idempotency key answer the first result (kit's replay).
func undoOp(ctx context.Context, call *kit.Call, decode func(any) error) (any, error) {
	var p gen.ProposalsUndoParams
	if err := kit.DecodeParams(decode, &p); err != nil {
		return nil, err
	}
	v, r, who, err := start(ctx, call, p.RepoID, p.ProposalID)
	if err != nil {
		return nil, err
	}
	if r.Kind != gen.ProposalKindChange {
		return nil, fmt.Errorf("%w: only a change applied to a file can be undone", gen.ErrInvalidParams)
	}
	unlock := lockFile(r.Payload.Worktree + "/" + r.TargetPath)
	defer unlock()
	// Read the row again under the file's lock: an undo that ran meanwhile has moved it on.
	if r, err = v.row(ctx, p.ProposalID); err != nil {
		return nil, err
	}
	switch r.Status {
	case gen.ProposalStatusApplied:
	case gen.ProposalStatusUndone:
		return nil, conflict("This change was already undone: the file is back to how it was.")
	default:
		return nil, conflict("Only a change Plumb applied to the file can be undone. This one is " + strings.ReplaceAll(string(r.Status), "_", " ") + ".")
	}
	abs, err := fileAt(r.Payload.Worktree, r.TargetPath)
	if err != nil {
		return nil, err
	}
	cur, exists, err := readCurrent(abs)
	if err != nil {
		return nil, err
	}
	before, existed, err := v.preImage(ctx, r, cur, exists)
	if err != nil {
		return nil, err
	}
	if existed {
		err = writeAtomic(abs, before)
	} else {
		//plumblint:ignore repowrite P3 (a): the human-only Undo of Apply removes the file Apply created, unchanged since
		err = os.Remove(abs)
	}
	if err != nil {
		return nil, fmt.Errorf("proposals: undo %s: %w", r.TargetPath, err)
	}
	if err := v.l.decide(ctx, r, gen.ProposalStatusUndone, []gen.ProposalStatus{gen.ProposalStatusApplied},
		string(who.Subject), "", "", call.Runtime.Clock().Now(), nil); err != nil {
		return nil, decideErr(err)
	}
	return v.done(r, abs), nil
}

// preImage is the content r's file had before Apply (existed false: there was no file), given the file now. A
// conflict when the file is no longer exactly what Apply wrote, or when the earlier content cannot be rebuilt.
func (v *review) preImage(ctx context.Context, r *row, cur []byte, exists bool) (before []byte, existed bool, err error) {
	if !exists {
		return nil, false, undoConflict("error.proposals.undo_changed", undoChangedMsg)
	}
	var hs []hunk
	if r.Payload.NewContent == nil {
		if hs, err = parsePatch(r.Payload.Patch); err != nil {
			return nil, false, fmt.Errorf("proposals: stored patch of %s: %w", r.ID, err)
		}
	}
	wrote := func(before []byte, existed bool) bool {
		f := evaluate(r, hs, before, existed)
		return f.result != nil && bytes.Equal(f.result, cur)
	}
	if r.AppliedPreImage == "" { // Apply created the file
		if wrote(nil, false) {
			return nil, false, nil
		}
		return nil, false, undoConflict("error.proposals.undo_changed", undoChangedMsg)
	}
	var candidate []byte
	if hs != nil {
		candidate, err = unpatch(cur, hs)
		if err != nil {
			return nil, false, undoConflict("error.proposals.undo_changed", undoChangedMsg)
		}
	} else {
		var ok bool
		if candidate, ok = v.baseBlob(ctx, r); !ok {
			// Without the earlier version, say "changed" only when the file plainly is no longer the new content.
			if !bytes.Equal(bytes.ReplaceAll(cur, []byte("\r\n"), []byte("\n")), []byte(strings.ReplaceAll(*r.Payload.NewContent, "\r\n", "\n"))) {
				return nil, false, undoConflict("error.proposals.undo_changed", undoChangedMsg)
			}
			return nil, false, undoConflict("error.proposals.undo_unavailable", undoNoCopyMsg)
		}
	}
	if sha256Hex(candidate) != r.AppliedPreImage || !wrote(candidate, true) {
		return nil, false, undoConflict("error.proposals.undo_changed", undoChangedMsg)
	}
	return candidate, true, nil
}

// unpatch applies hs in reverse to cur, the way evaluate applies them forward: a CRLF file is patched as LF and
// written back as CRLF.
func unpatch(cur []byte, hs []hunk) ([]byte, error) {
	crlf := bytes.Contains(cur, []byte("\r\n"))
	s := string(cur)
	if crlf {
		s = strings.ReplaceAll(s, "\r\n", "\n")
	}
	out, err := applyPatch(s, reverse(hs))
	if err != nil {
		return nil, err
	}
	if crlf {
		out = strings.ReplaceAll(out, "\n", "\r\n")
	}
	return []byte(out), nil
}

// baseBlob reads the proposal's base version (the file when the agent proposed it) from the repository's git
// objects. ok is false when it is not there: never committed or staged, or the repository is not reachable.
func (v *review) baseBlob(ctx context.Context, r *row) ([]byte, bool) {
	oid, err := core.ParseContentOID(r.BaseBlob)
	if err != nil {
		return nil, false
	}
	b, avail, err := v.r.Source().ReadBlob(ctx, oid)
	if err != nil || avail != repo.Present {
		v.call.Log.DebugContext(ctx, "proposals: undo cannot read the base version", "proposal", r.ID, "avail", avail, "err", err)
		return nil, false
	}
	return b.Data, true
}

// canUndo reports whether Undo is offered for r: the change was applied and the file still holds exactly what
// Apply wrote, with the earlier content at hand. wire has no request context, so the base version is read without
// one (only for an applied change of new content).
func (v *review) canUndo(r *row) bool {
	if r.Kind != gen.ProposalKindChange || r.Status != gen.ProposalStatusApplied {
		return false
	}
	abs, err := fileAt(r.Payload.Worktree, r.TargetPath)
	if err != nil {
		return false
	}
	cur, exists, err := readCurrent(abs)
	if err != nil {
		return false
	}
	_, _, err = v.preImage(context.Background(), r, cur, exists)
	return err == nil
}

func undoConflict(key, msg string) error {
	return gen.NewApplicationError(gen.PlumbCodeConflict, key, msg, false, nil)
}
