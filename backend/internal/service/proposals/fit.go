package proposals

import (
	"bytes"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
)

// expireAfter is how long a proposal waits for review before it reads expired (APP_DESIGN 12.6).
const expireAfter = 30 * 24 * time.Hour

// fit is how a change proposal relates to its file now.
type fit struct {
	// applies is true when applying gives result; done when the file already holds the proposed content.
	applies, done bool
	current       []byte
	exists        bool
	result        []byte
	// err is why the file could not be read (then applies and done are false).
	err error
}

// evaluate works out the fit of change row r over the file's current content. hs are r's parsed hunks (nil for
// new_content).
func evaluate(r *row, hs []hunk, cur []byte, exists bool) (f fit) {
	f = fit{current: cur, exists: exists}
	pl := r.Payload
	// Keep the file's line endings: a CRLF file is compared and patched as LF and written back as CRLF.
	crlf := bytes.Contains(cur, []byte("\r\n"))
	if crlf {
		cur = bytes.ReplaceAll(cur, []byte("\r\n"), []byte("\n"))
	}
	defer func() {
		if crlf && f.result != nil {
			f.result = bytes.ReplaceAll(bytes.ReplaceAll(f.result, []byte("\r\n"), []byte("\n")), []byte("\n"), []byte("\r\n"))
		}
	}()
	if pl.NewContent != nil {
		f.result = []byte(strings.ReplaceAll(*pl.NewContent, "\r\n", "\n"))
		f.done = exists && bytes.Equal(cur, f.result)
		switch {
		case f.done:
		case r.BaseBlob == "":
			f.applies = !exists // a new file: nothing was there when it was proposed
		default:
			f.applies = exists && blobID(f.current, r.BaseBlob) == r.BaseBlob
		}
		return f
	}
	out, err := applyPatch(string(cur), hs)
	if err == nil {
		f.applies, f.result = true, []byte(out)
		return f
	}
	// The patch no longer applies: when its reverse does, the file already holds the change.
	if _, err := applyPatch(string(cur), reverse(hs)); err == nil {
		f.done = true
	}
	return f
}

// reverse swaps the added and removed lines of hs.
func reverse(hs []hunk) []hunk {
	out := make([]hunk, len(hs))
	for i, h := range hs {
		out[i] = hunk{oldStart: h.oldStart, lines: make([]string, len(h.lines))}
		for j, l := range h.lines {
			switch l[0] {
			case '+':
				l = "-" + l[1:]
			case '-':
				l = "+" + l[1:]
			}
			out[i].lines[j] = l
		}
	}
	return out
}

// fitOf reads r's file now and evaluates it. A row that is not a change has the zero fit.
func fitOf(r *row) fit {
	if r.Kind != gen.ProposalKindChange {
		return fit{}
	}
	var hs []hunk
	if r.Payload.NewContent == nil {
		var err error
		if hs, err = parsePatch(r.Payload.Patch); err != nil {
			return fit{err: err}
		}
	}
	abs, err := fileAt(r.Payload.Worktree, r.TargetPath)
	if err != nil {
		return fit{err: err}
	}
	cur, exists, err := readCurrent(abs)
	if err != nil {
		return fit{err: err}
	}
	return evaluate(r, hs, cur, exists)
}

// effective is the status a person sees: a stored pending proposal reads expired after 30 days, and a pending
// change reads observed_in_git when the file already holds it and outdated when it no longer fits. The ledger
// keeps pending: these are read-time facts about the file and the clock, so they change back if the file does.
func effective(r *row, f *fit, now time.Time) (gen.ProposalStatus, string) {
	if r.Status != gen.ProposalStatusPending {
		return r.Status, storedNote(r)
	}
	if r.Kind == gen.ProposalKindChange {
		switch {
		case f.done:
			return gen.ProposalStatusObservedInGit, "The file already has this change, so there is nothing to apply."
		case f.err != nil:
			return gen.ProposalStatusOutdated, "Plumb cannot read the file this change is for: " + f.err.Error() + "."
		case !f.applies:
			return gen.ProposalStatusOutdated, "The file changed after the agent wrote this, and the change no longer fits. Ask the agent to propose it again."
		}
	}
	if now.Sub(r.CreatedAt) > expireAfter {
		return gen.ProposalStatusExpired, "Nobody reviewed this within 30 days, so it expired. Ask the agent again if it still matters."
	}
	return gen.ProposalStatusPending, ""
}

func storedNote(r *row) string {
	switch r.Status {
	case gen.ProposalStatusApplied:
		return "Applied to the file. It is not committed yet: commit it as you normally do."
	case gen.ProposalStatusAccepted:
		return acceptedNote(r.Kind)
	case gen.ProposalStatusRejected:
		return "Turned down. Agents that propose something similar are shown your reason."
	case gen.ProposalStatusDeferred:
		return "Set aside for later."
	}
	return ""
}

func acceptedNote(k gen.ProposalKind) string {
	switch k {
	case gen.ProposalKindDecision, gen.ProposalKindIdea:
		return "Accepted: it now counts as decided by you."
	case gen.ProposalKindSupersede:
		return "Accepted: the old document is now marked as replaced. Nothing in the repository changed."
	case gen.ProposalKindSessionReport:
		return "Marked as reviewed."
	}
	return "Accepted."
}
