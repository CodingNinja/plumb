// Package diskfacts answers "is this file really on the disk?" for the integrity engine. The index trusts tracked
// files only, so a file that is kept out of git (untracked or ignored) looks missing to it. A claim that a file
// does not exist is checked here first, against the working copy.
package diskfacts

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// State is what the disk says about a repository path.
type State string

const (
	// Absent: nothing is at the path on the disk.
	Absent State = ""
	// Untracked: the path exists on the disk and git has not been told about it.
	Untracked State = "untracked"
	// Ignored: the path exists on the disk and a git ignore rule keeps it out of git.
	Ignored State = "ignored"
	// IgnoredAbsent: nothing is at the path now, and a git ignore rule covers it: a file each copy makes for itself
	// (a run log, .env, a data folder), kept out of git on purpose. It is not a file that went missing.
	IgnoredAbsent State = "ignored_absent"
)

// Checker looks paths up under one working copy.
type Checker struct {
	Root string
}

// New returns a Checker for the working copy at root.
func New(root string) *Checker { return &Checker{Root: root} }

// Lookup reports whether the repository path p (slash-separated, relative to the root) exists on the disk, and if it
// does whether git ignores it. A path that leaves the working copy is Absent.
func (c *Checker) Lookup(p string) State {
	p = strings.Trim(filepath.ToSlash(p), "/")
	if c == nil || c.Root == "" || p == "" {
		return Absent
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == ".." {
			return Absent
		}
	}
	_, statErr := os.Stat(filepath.Join(c.Root, filepath.FromSlash(p)))
	if _, err := os.Stat(c.Root); err != nil {
		return Absent
	}
	// check-ignore matches the ignore rules against the path whether or not anything is there.
	ignored := exec.Command("git", "-C", c.Root, "check-ignore", "-q", "--", p).Run() == nil
	switch {
	case statErr == nil && ignored:
		return Ignored
	case statErr == nil:
		return Untracked
	case ignored:
		return IgnoredAbsent
	}
	return Absent
}

// Tracked reports whether git tracks the repository path p (a file, or any file under a folder) in the working copy
// at the root: what is checked out there, on whatever branch that copy is on.
func (c *Checker) Tracked(p string) bool {
	p = strings.Trim(filepath.ToSlash(p), "/")
	if c == nil || c.Root == "" || p == "" {
		return false
	}
	return exec.Command("git", "-C", c.Root, "ls-files", "--error-unmatch", "--", p).Run() == nil
}
