package daemon

import (
	"fmt"
	"time"

	"plumb.app/backend/internal/core/change"
	"plumb.app/backend/internal/indexer/pipeline"
	"plumb.app/backend/internal/protocol/gen"
)

// The words of the indexing activity popover (b2-22). They live in this one file so copy is reviewed in one place:
// plain, short, sentence case, no engine or stage jargon (design/copy/finding-cards.md). The pipeline reports ids and
// counts; this file turns them into what a person reads. A stage id it does not know is shown by a generic title, so a
// new stage (ix-02 may add some) works without a change here.

// stageWords is the title of a stage in each of its states, its detail line and the unit its count counts.
type stageWords struct {
	waiting, running, done string // the title; %s is the subject when there is one
	detail                 string
	unit                   string
}

var stageCopy = map[string]stageWords{
	pipeline.StageHistory: {
		waiting: "Read earlier history", running: "Reading earlier history", done: "Read earlier history",
		detail: "the timeline fills in as this goes", unit: "commits",
	},
	pipeline.StageFiles:     {waiting: "Read files", running: "Reading files", done: "Read files", unit: "files"},
	pipeline.StageDocuments: {waiting: "Find documents", running: "Finding documents", done: "Found documents", unit: "documents"},
	pipeline.StageChecking: {
		waiting: "Check %s", running: "Checking %s", done: "Checked %s", detail: "claims, links, findings", unit: "checks",
	},
	pipeline.StageOthers: {
		waiting: "Other %s", running: "Checking other %s", done: "Checked other %s",
	},
	pipeline.StageSymbols: {waiting: "Read source code", running: "Reading source code", done: "Read source code", unit: "files"},
}

// subjectFallback is what a stage's title says when it has no subject.
var subjectFallback = map[string]string{
	pipeline.StageChecking: "this repository",
	pipeline.StageOthers:   "branches and copies of the project",
}

// stageTitle is the title of stage id in status, for subject.
func stageTitle(id string, status gen.IndexStageStatus, subject string) string {
	w, ok := stageCopy[id]
	if !ok {
		return "Working on " + id
	}
	t := w.waiting
	switch status {
	case gen.IndexStageStatusRunning, gen.IndexStageStatusFailed:
		t = w.running
	case gen.IndexStageStatusDone:
		t = w.done
	case gen.IndexStageStatusWaiting:
	}
	if subject == "" {
		subject = subjectFallback[id]
	}
	for i := 0; i+1 < len(t); i++ {
		if t[i] == '%' && t[i+1] == 's' {
			return fmt.Sprintf(t, subject)
		}
	}
	return t
}

// noteText is the sentence of a pipeline note.
func noteText(n pipeline.Note) string {
	switch n.Kind {
	case pipeline.NotePublished:
		if n.Subject == "" {
			return "Findings are ready"
		}
		return "Findings for " + n.Subject + " are ready"
	case pipeline.NoteSkippedWorktrees:
		if n.Count == 1 {
			return "Skipped 1 merged copy of the project"
		}
		return fmt.Sprintf("Skipped %s merged copies of the project", group(n.Count))
	}
	return ""
}

// The sentences of the daemon's own events.
const (
	textStarted      = "Started indexing"
	textFinished     = "Finished indexing"
	textStopped      = "Indexing stopped before it finished"
	textWatchPaused  = "Watching paused"
	textWatchResumed = "Watching resumed"
	textBackedUp     = "Kept a copy of the earlier results and started rebuilding"
	textRestored     = "The rebuild didn't finish, so the earlier results are back"
)

// runText is the one line a small run (not a whole-index run) writes when it starts, by phase; "" writes none.
func runText(phase string) string {
	switch phase {
	case string(change.Fast), string(change.Subtree), string(change.Storm), string(change.ReplayImpossible):
		return "Updating after files changed"
	case string(change.SnapshotSwitch), string(change.GitMetadata):
		return "Following a new commit or branch"
	case string(change.Relocate):
		return "Looking for this repository's folder"
	case PhaseDerive:
		return "Checking branches and copies of the project"
	case PhaseL2:
		return "Refreshing results"
	case PhaseOpen:
		return "Opening this repository"
	}
	return ""
}

// reasonFor is what a user reads when the repository is not simply up to date.
func reasonFor(state gen.IndexRunState) string {
	switch state {
	case gen.IndexRunStatePaused:
		return "Watching is paused, so new changes are not picked up. Resume it from the Plumb menu."
	case gen.IndexRunStateFailed:
		return "Indexing stopped before it finished. Plumb will try again when the files change."
	case gen.IndexRunStateOffline:
		return "Plumb can't find this folder. Check that it is still there and that its drive is connected."
	case gen.IndexRunStateNeedsUpgrade:
		return "This project was read by an older version of Plumb. Rebuild it to see current results. Your answers and notes are kept."
	case gen.IndexRunStateNewerVersion:
		return "This project was read by a newer version of Plumb. Update Plumb to open it. Nothing has been changed."
	case gen.IndexRunStateIdle, gen.IndexRunStateIndexing:
	}
	return ""
}

// reasonAfterFailedRebuild is the reason of a repository that went back to "needs rebuilding" because a rebuild did
// not finish.
const reasonAfterFailedRebuild = "The rebuild didn't finish, so your earlier results are back and nothing was lost. Choose Rebuild Now to try again. Your answers and notes are kept."

// group writes n with thousands separators (English; the client formats the counts it shows itself).
func group(n int64) string {
	s := fmt.Sprintf("%d", n)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "," + s[i:]
	}
	return s
}

// The log lines of a stage (activity.go): one when it starts, one progress line that updates in place and ends as the
// done line. The counts are English-formatted here; the Mac adds the time that ticks on a live line.

// startText is the line a stage writes when it begins.
func startText(s *stageRow) string {
	w := stageCopy[s.id]
	switch s.id {
	case pipeline.StageHistory:
		return "Reading earlier history… the timeline fills in as it goes"
	case pipeline.StageFiles, pipeline.StageSymbols:
		where := ""
		if s.places > 1 {
			where = fmt.Sprintf(" in %d %s", s.places, subjectOr(s.subject, "branches and copies of the project"))
		}
		if s.total > 0 {
			return fmt.Sprintf("Reading %s %s%s…", group(s.baseTotal+s.total), pluralWord(s.baseTotal+s.total, "file"), where)
		}
		if s.id == pipeline.StageSymbols {
			return "Reading source code…"
		}
		return "Reading files" + where + "…"
	case pipeline.StageDocuments:
		return "Finding documents…"
	case pipeline.StageChecking:
		return "Checking " + subjectOr(s.subject, "this repository") + "…"
	case pipeline.StageOthers:
		return fmt.Sprintf("Checking %s other %s…", countOr(s.count), subjectOr(s.subject, "branches and copies of the project"))
	}
	if w.running != "" {
		return w.running + "…"
	}
	return "Working on " + s.id + "…"
}

// progressText is the in-place progress line.
func progressText(s *stageRow) string {
	done, total := s.base+s.done, s.baseTotal+s.total
	switch s.id {
	case pipeline.StageHistory:
		return fmt.Sprintf("Read %s so far", countUnit(done, "commit"))
	case pipeline.StageFiles, pipeline.StageSymbols:
		if total > 0 {
			return fmt.Sprintf("Read %s of %s", group(done), countUnit(total, "file"))
		}
		return fmt.Sprintf("Read %s so far", countUnit(done, "file"))
	case pipeline.StageDocuments:
		return fmt.Sprintf("Found %s so far", countUnit(done, "document"))
	case pipeline.StageChecking:
		return fmt.Sprintf("Checked %s of %s checks in %s", group(done), group(total), subjectOr(s.subject, "this repository"))
	case pipeline.StageOthers:
		return fmt.Sprintf("Checked %s of %s other %s", group(done), group(total), subjectOr(s.subject, "branches and copies of the project"))
	}
	if total > 0 {
		return fmt.Sprintf("%s of %s done", group(done), group(total))
	}
	return fmt.Sprintf("%s done so far", group(done))
}

// doneText is the progress line once the stage is finished.
func doneText(s *stageRow, took time.Duration) string {
	t := " · " + duration(took)
	switch s.id {
	case pipeline.StageHistory:
		return "Read " + countUnit(s.count, "commit") + t
	case pipeline.StageFiles, pipeline.StageSymbols:
		if s.count > 0 {
			return "Read " + countUnit(s.count, "file") + t
		}
		return "Read files" + t
	case pipeline.StageDocuments:
		return "Found " + countUnit(s.count, "document") + t
	case pipeline.StageChecking:
		return "Checked " + subjectOr(s.subject, "this repository") + t
	case pipeline.StageOthers:
		return fmt.Sprintf("Checked %s other %s%s", countOr(s.count), subjectOr(s.subject, "branches and copies of the project"), t)
	}
	return stageTitle(s.id, gen.IndexStageStatusDone, s.subject) + t
}

func subjectOr(s, fallback string) string {
	if s == "" {
		return fallback
	}
	return s
}

func countOr(n int64) string {
	if n <= 0 {
		return "the"
	}
	return group(n)
}

func pluralWord(n int64, word string) string {
	if n == 1 {
		return word
	}
	return word + "s"
}

func countUnit(n int64, word string) string { return group(n) + " " + pluralWord(n, word) }

// duration writes a time the way the Mac does (narrow units): "41s", "1m 40s", "2h 3m".
func duration(d time.Duration) string {
	s := int64(d.Round(time.Second) / time.Second)
	switch {
	case s < 60:
		return fmt.Sprintf("%ds", max(s, 0))
	case s < 3600:
		return fmt.Sprintf("%dm %ds", s/60, s%60)
	}
	return fmt.Sprintf("%dh %dm", s/3600, s%3600/60)
}
