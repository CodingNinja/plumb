// Package timeline serves the Timeline from the index: timeline.list (the commits that touch documents with their
// document changes, newest first, with the working tree's uncommitted document changes on top; optionally narrowed
// to one document) and the repo.changes topic (a timeline.entry.added event for each new commit that touches
// documents and each change of the working tree's entry) (APP_DESIGN §4.5.12, §10.13).
//
// Everything is read from the stored index: commits and their file changes, the documents' revisions (which say
// what a commit did to which document, so a path maps to a doc_uid as of that commit) and the active worktree's
// snapshot rows. A plain folder (snapshot kind folder) has no commits and no uncommitted state, so its timeline is
// empty (ReasonNeedsGit), not an error. The entry kind is an open string: agent sessions and change reports (M5, M8) add kinds later and
// clients render unknown ones generically (S53, S54).
package timeline

import (
	"fmt"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

const version = "1"

// ReasonNeedsGit is why timeline.list is empty for a plain folder: history needs git (onboarding "No git history here.
// Plumb works, but Timeline and history need git."). The result schema has no field for a reason yet, so a client
// that must say why asks the repository (its snapshot kind is folder; decisions/mp-20-plain-folder-daemon.md).
const ReasonNeedsGit = "needs_git"

// The entry kinds this package produces.
const (
	kindCommit      = "commit"
	kindWorkingTree = "working_tree"
	workingTreeID   = "working_tree"
)

// Contributions are the constructors service.Register takes: the op and its topic.
func Contributions() []func() kit.Contribution {
	return []func() kit.Contribution{
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodTimelineList,
				Handler: listOp, Limits: kit.Limits{Default: 50, Max: 200},
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsChangeReport, Handler: reportOp,
			}
		},
		func() kit.Contribution {
			return kit.Op{
				Pack: kit.CorePack, Version: version, Method: gen.MethodDocumentsDiff,
				Handler: diffOp, Limits: kit.Limits{Default: 400, Max: 1000},
			}
		},
		func() kit.Contribution { return changesTopic() },
	}
}

func parseDoc(s string) (core.DocUID, error) {
	uid, err := core.ParseDocUID(s)
	if err != nil {
		return core.DocUID{}, fmt.Errorf("%w: doc_uid: %w", gen.ErrInvalidParams, err)
	}
	return uid, nil
}
