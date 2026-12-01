package judged

import (
	"path"
	"slices"
	"strings"
)

// sessionIntents are the intents of a session artifact (§10.7).
var sessionIntents = []string{"session_notes", "investigation", "plan"}

// sessionNames are the file-name patterns of a session artifact, matched against the base name.
var sessionNames = []string{"*_SUMMARY*", "*_NOTES*", "SESSION*", "*_ANALYSIS*"}

// ScratchDirs are the top-level directories that count as scratch locations besides the repository root.
var ScratchDirs = []string{"notes", "scratch", "scratchpad", "tmp", "temp", ".scratch", "sessions", ".claude"}

// SessionInput is what is_session_artifact reads about one document.
type SessionInput struct {
	Path, Intent string
	// InSession says the document was created inside an agent session (a ledger session window or a burst).
	InSession bool
	// HasInbound says another node links to the document.
	HasInbound bool
}

// SessionArtifact reports §10.7's is_session_artifact: created inside an agent session, intent in {session_notes,
// investigation, plan} or a file name that matches *_SUMMARY*, *_NOTES*, SESSION* or *_ANALYSIS*, located at the
// repository root or in a scratch directory, and no inbound links.
func SessionArtifact(in *SessionInput) bool {
	if !in.InSession || in.HasInbound || !scratchLocation(in.Path) {
		return false
	}
	if slices.Contains(sessionIntents, in.Intent) {
		return true
	}
	base := path.Base(in.Path)
	for _, pat := range sessionNames {
		if ok, _ := path.Match(pat, base); ok {
			return true
		}
	}
	return false
}

func scratchLocation(p string) bool {
	top, _, nested := strings.Cut(p, "/")
	return !nested || slices.Contains(ScratchDirs, top)
}
