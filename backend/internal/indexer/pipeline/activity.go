package pipeline

import (
	"context"
	"path/filepath"
	"strings"

	"plumb.app/backend/internal/store"
)

// Index activity (b2-22). Deps.Stage and Deps.Note tell the daemon what the run is doing in terms a user can follow:
// the stages of the run with their counts, and a few notable events. The pipeline reports data (a stage id, its
// status, counts and a subject); the plain-words copy is the daemon's (daemon/activity_copy.go), so no sentence lives
// here. Stage ids are open strings: a client shows the stages it is given, so a new stage needs no client change.
//
// The hooks are called on the run's goroutine at stage boundaries and when a count moves; they must be cheap and
// throttle themselves (the daemon does, at most four publishes a second). They are no replacement for Deps.Progress,
// which feeds the sidebar's bar.

// StageStatus is where a stage is.
type StageStatus string

// The stage statuses.
const (
	StageWaiting StageStatus = "waiting"
	StageRunning StageStatus = "running"
	StageDone    StageStatus = "done"
)

// The stage ids the pipeline reports, in the order a progressive cold run takes them. Ids are data: the daemon keeps
// the stages in the order it first hears of them.
const (
	// StageHistory is reading the commit history; Done counts commits so far, Count is the commits read when done.
	StageHistory = "history"
	// StageFiles is reading the files of the documents and the non-source files; Done and Total count files.
	StageFiles = "files"
	// StageDocuments is finding the documents; Count is how many there are when done.
	StageDocuments = "documents"
	// StageChecking is the derive and publish of the snapshots a reader sees first (the default, the active
	// worktree); Subject names the default snapshot.
	StageChecking = "checking"
	// StageOthers is the derive and publish of the remaining snapshots; Count is how many, Done counts them while
	// running, Subject says what they are (worktrees, branches).
	StageOthers = "others"
	// StageSymbols is reading source code, tier by tier, after the documents are usable.
	StageSymbols = "symbols"
)

// Stage is one report of Deps.Stage.
type Stage struct {
	ID     string
	Status StageStatus
	// Subject is what the stage works on, when that has a name (a snapshot's short name, "worktrees").
	Subject string
	// Done and Total count the stage's units while it runs; Total 0 means the total is unknown.
	Done, Total int64
	// Count is the number of things the stage handled (when done) or has waiting (while waiting); 0 when it has none.
	Count int64
	// Current names what the stage is working on now, when that has a name (the worktree being checked).
	Current string
	// Places is how many branches or worktrees the stage covers, when it covers several (files being read).
	Places int64
}

// NoteKind says which event a Note is.
type NoteKind string

// The notes the pipeline reports.
const (
	// NotePublished: the findings of Subject are readable (a snapshot was derived and published).
	NotePublished NoteKind = "published"
	// NoteSkippedWorktrees: Count merged, clean worktrees were not indexed (lead-85).
	NoteSkippedWorktrees NoteKind = "skipped_worktrees"
)

// Note is one report of Deps.Note: something worth telling the user, once.
type Note struct {
	Kind    NoteKind
	Subject string
	Count   int64
}

func (p *Pipeline) stage(s Stage) {
	if p.d.Stage != nil {
		p.d.Stage(s)
	}
}

func (p *Pipeline) note(n Note) {
	if p.d.Note != nil {
		p.d.Note(n)
	}
}

// SnapshotLabel is the short name of a snapshot for a user: "main" for refs/heads/main, the folder name of a
// worktree, a short commit id, "" for a plain folder.
func SnapshotLabel(k store.SnapshotKey) string {
	switch k.Kind {
	case store.SnapshotFolder:
		return ""
	case store.SnapshotWorktree:
		return filepath.Base(k.Name)
	case store.SnapshotCommit:
		return k.Name[:min(len(k.Name), 8)]
	default:
		return strings.TrimPrefix(strings.TrimPrefix(k.Name, "refs/heads/"), "origin/")
	}
}

// othersNoun says what the snapshots after the priority ones are, for the stage's subject.
func othersNoun(rest []store.Snapshot) string {
	var wt, other bool
	for i := range rest {
		if rest[i].Key.Kind == store.SnapshotWorktree {
			wt = true
		} else {
			other = true
		}
	}
	switch {
	case wt && other:
		return "branches and worktrees"
	case wt:
		return "worktrees"
	default:
		return "branches"
	}
}

// planTargets reports what the run will check after the first snapshots (a waiting stage) and the merged worktrees
// it skipped (a note). all is every snapshot row, targets what the run visits, def the default's key.
func (p *Pipeline) planTargets(ctx context.Context, all, targets []store.Snapshot, def store.SnapshotKey) {
	var skipped int64
	for i := range all {
		if all[i].State == store.SnapshotEvicted && all[i].Key.Kind == store.SnapshotWorktree && all[i].MergedIntoDefault {
			skipped++
		}
	}
	if skipped > 0 {
		p.note(Note{Kind: NoteSkippedWorktrees, Count: skipped})
	}
	order, priority := p.deriveOrder(ctx, targets, def)
	if rest := order[min(priority, len(order)):]; len(rest) > 0 {
		p.stage(Stage{ID: StageOthers, Status: StageWaiting, Subject: othersNoun(rest), Count: int64(len(rest))})
	}
}

// countDocuments counts the documents of key (a page at a time).
func countDocuments(ctx context.Context, st *passes, key store.SnapshotKey) int64 {
	var n int64
	page := store.Page{Limit: store.MaxLimit}
	for {
		rows, next, err := st.docs.SnapshotDocuments(ctx, key, page)
		if err != nil {
			return n
		}
		n += int64(len(rows))
		if next == "" {
			return n
		}
		page.Cursor = next
	}
}
