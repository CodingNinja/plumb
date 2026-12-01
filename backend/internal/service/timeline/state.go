package timeline

import (
	"bytes"
	"context"
	"os/exec"
	"strings"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// maxStatePages bounds how far HistoryStateOf walks to find the oldest commit of a shallow clone (a shallow clone
// is small by nature).
const maxStatePages = 20

// FixCommand is what a person can run when git itself reports a problem with the repository.
const FixCommand = "git fsck"

// HistoryStatus is what the Timeline and the History tab can honestly say about how much of the past is there.
type HistoryStatus struct {
	// State is the protocol state: available, empty, no_docs_touched or shallow.
	State gen.HistoryState
	// Since is, for a shallow clone, the day the oldest commit that was fetched was made; zero when unknown.
	Since time.Time
	// Backfilling is true while older history is still being read into the index, so more will appear.
	Backfilling bool
	// GitError is the first line of git's own message when git cannot read the repository; empty when it can.
	GitError string
	// FixCommand is what to run for GitError (git fsck); empty when there is no error.
	FixCommand string
}

// HistoryStatusOf reads the history state from the stored index and asks git whether it can read the repository.
// A plain folder has no history (empty).
func HistoryStatusOf(ctx context.Context, r kit.Repo) (HistoryStatus, error) {
	rec, err := r.Index().Repository(ctx)
	if err != nil {
		return HistoryStatus{}, err
	}
	st := HistoryStatus{State: gen.HistoryStateAvailable}
	if root := kit.ActiveRoot(r, &rec); root != "" {
		if msg := gitProblem(ctx, root); msg != "" {
			st.GitError, st.FixCommand = msg, FixCommand
		}
	}
	var oldest time.Time
	var seen int
	for page := (store.Page{Limit: store.MaxLimit}); seen < maxStatePages; seen++ {
		commits, next, err := r.Readers().Index.Commits(ctx, page)
		if err != nil {
			return st, err
		}
		for i := range commits {
			oldest = commits[i].Commit.CommittedAt
		}
		if next == "" {
			break
		}
		page.Cursor = next
		if !rec.Facts.Shallow {
			// A full clone only needs to know whether any commit exists; the walk is for the shallow date.
			break
		}
	}
	if seen >= maxStatePages {
		st.Backfilling = true
	}
	switch {
	case oldest.IsZero():
		st.State = gen.HistoryStateEmpty
	case rec.Facts.Shallow:
		st.State = gen.HistoryStateShallow
		st.Since = oldest.UTC().Truncate(24 * time.Hour)
	}
	return st, nil
}

// gitProblem is the first line of git's message when git cannot read the repository at dir; empty when it can.
func gitProblem(ctx context.Context, dir string) string {
	cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "-C", dir, "rev-parse", "--git-dir")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		if cctx.Err() != nil {
			return ""
		}
		if _, notGit := err.(*exec.ExitError); !notGit {
			return "" // git is not installed or not runnable: not a repository problem
		}
		first, _, _ := strings.Cut(strings.TrimSpace(stderr.String()), "\n")
		return first
	}
	return ""
}
