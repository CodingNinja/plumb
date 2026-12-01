package repo

import (
	"time"

	"plumb.app/backend/internal/core"
)

// Facts describes a repository as a whole (the repositories row's git columns, §9.2).
type Facts struct {
	WorktreeRoot    string // absolute path of the main worktree (or of the plain folder)
	CommonDir       string // absolute git common dir; "" for a plain folder (degraded mode)
	ObjectFormat    ObjectFormat
	DefaultRef      string        // origin/HEAD target, else main, master or trunk; "" if none
	RootCommit      core.ObjectID // the first root commit; the companion's repo identity
	Shallow         bool
	PartialClone    bool
	PromisorRemotes []string
	Sparse          bool
}

// Worktree is one entry of `git worktree list`.
type Worktree struct {
	Path     string        // absolute
	Head     core.ObjectID // zero for a bare entry or an unborn branch
	Branch   string        // full ref name; "" when detached
	Bare     bool
	Detached bool
	Locked   bool
	Prunable bool
	Main     bool
}

// RefKind is what a ref points from.
type RefKind string

// The ref kinds Plumb reads.
const (
	RefBranch RefKind = "branch" // refs/heads/*
	RefRemote RefKind = "remote" // refs/remotes/*
	RefTag    RefKind = "tag"    // refs/tags/*
)

// Ref is one ref with its target (tags peeled to the commit) and, for a branch, its upstream.
type Ref struct {
	Name     string // full ref name
	OID      core.ObjectID
	Kind     RefKind
	Upstream string // full ref name; "" if none
}

// Range selects commits for Commits: everything reachable from Tips and not from Exclude (git log <tips>
// ^<exclude>…), newest first.
type Range struct {
	Tips        []core.ObjectID
	Exclude     []core.ObjectID
	FirstParent bool
	MaxCount    int // 0 means no limit
}

// Commit is one commit as the history walk reports it.
type Commit struct {
	OID         core.ObjectID
	Parents     []core.ObjectID
	Tree        core.ObjectID
	AuthorName  string
	AuthorEmail string
	AuthoredAt  time.Time // UTC
	CommittedAt time.Time // UTC
	Subject     string
	Body        string
	Trailers    map[string][]string // trailer key as written → values in order
	AgentKind   string              // L1 attribution from trailers or signatures; "" means no L1 evidence (§10.2)
	AgentRule   string              // which L1 attribution rule matched; "" when AgentKind is ""
	// Files are the commit's changes against its first parent (the empty tree for a root commit), with rename
	// detection, exactly what Source.Diff(first parent, commit) lists, but read by the same git process that walked
	// the history: the indexer needs no second diff per commit. Counts are never set. Only a Source that reads the
	// changes while it walks sets them, and then FilesKnown is true (an empty commit has FilesKnown and no Files).
	Files      []FileChange
	FilesKnown bool
}

// ChangeStatus is git's one-letter status of a changed path.
type ChangeStatus byte

// The statuses diff-tree and status report.
const (
	Added       ChangeStatus = 'A'
	Modified    ChangeStatus = 'M'
	Deleted     ChangeStatus = 'D'
	Renamed     ChangeStatus = 'R'
	Copied      ChangeStatus = 'C'
	TypeChanged ChangeStatus = 'T'
)

// Valid reports whether s is a known status.
func (s ChangeStatus) Valid() bool {
	switch s {
	case Added, Modified, Deleted, Renamed, Copied, TypeChanged:
		return true
	default:
		return false
	}
}

// String returns the letter.
func (s ChangeStatus) String() string { return string(rune(s)) }

// FileChange is one path changed between two trees, or by one commit.
type FileChange struct {
	Status       ChangeStatus
	Path         core.RepoPath
	OldPath      core.RepoPath   // set for Renamed and Copied
	Blob         core.ContentOID // zero for Deleted
	OldBlob      core.ContentOID // zero for Added
	LinesAdded   *int            // nil when unknown (binary file, or numstat not asked for)
	LinesDeleted *int
}

// Mode is a git file mode.
type Mode uint32

// The modes git records.
const (
	ModeTree       Mode = 0o040000
	ModeFile       Mode = 0o100644
	ModeExecutable Mode = 0o100755
	ModeSymlink    Mode = 0o120000
	ModeGitlink    Mode = 0o160000 // a submodule commit
)

// TreeEntry is one entry of a recursive tree listing (git ls-tree -r -l).
type TreeEntry struct {
	Path    core.RepoPath
	Mode    Mode
	Blob    core.ContentOID // set for files and symlinks
	Gitlink core.ObjectID   // set for ModeGitlink
	Size    int64           // blob size in bytes; -1 for a gitlink
}

// StatusKind is the kind of a status entry.
type StatusKind string

// The status entry kinds (git status --porcelain=v2).
const (
	StatusTracked   StatusKind = "tracked"   // a changed tracked path
	StatusUnmerged  StatusKind = "unmerged"  // a conflict
	StatusUntracked StatusKind = "untracked" // not ignored
)

// StatusEntry is one path of a worktree's status, renames unpaired (Plumb pairs them by blob id itself).
type StatusEntry struct {
	Kind      StatusKind
	Path      core.RepoPath
	Staged    ChangeStatus // change between HEAD and the index; 0 for none
	Unstaged  ChangeStatus // change between the index and the worktree; 0 for none
	HeadMode  Mode
	IndexMode Mode
	FileMode  Mode            // in the worktree
	HeadBlob  core.ContentOID // zero when absent in HEAD
	IndexBlob core.ContentOID // zero when absent in the index
}

// Blob is an object's content.
type Blob struct {
	OID  core.ContentOID
	Size int64
	Data []byte
}
