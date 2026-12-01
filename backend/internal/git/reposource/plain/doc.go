// Package plain is the repo.Full implementation for a folder that is not a git repository (degraded mode: the
// onboarding notice "No git history here. Plumb works, but Timeline and history need git."; §10.2, and
// repositories.git_common_dir NULL, §9.2). It mirrors git/reposource so the indexer reads a plain folder through the
// same S27 interfaces and needs no second code path for the reads themselves.
//
// What the folder looks like through repo.Full:
//   - Facts: WorktreeRoot is the folder, CommonDir is "" (IsPlain), ObjectFormat is sha1 (content oids are git blob
//     hashes of the bytes, so content-addressed paths work as for a git worktree), RootCommit is zero.
//   - Worktrees: exactly one, the folder, Main.
//   - Refs, Commits, Diff and Tree: empty. There is no history; the iterators finish at once without an error.
//   - Ancestry: MergeBase reports "no shared history", IsAncestor is false, AheadBehind is 0, 0.
//   - Status: every file that is not ignored, as StatusUntracked, in git's path order, streamed (S10).
//   - ReadFile: through an os.Root opened on the folder, so no path escapes it. Dataless files and an offline volume
//     are reported, never opened.
//   - ReadBlob: BlobUnavailable. There is no object store; read the bytes with ReadFile and hash them (BlobOID).
//   - Ignored: the Go matcher of git/ignore (.gitignore at any depth, .plumbignore, the always-ignored list).
//
// It never writes: not to the folder, and never a .git (the tests assert the folder is byte-identical afterwards).
// It never follows a symlink: Status skips symlinks (a symlinked document is indexed once, at its real path) and
// ReadFile cannot leave the folder. Status leaves out what §10.2 says is never indexed: ignored paths, ".git",
// secret-looking names, files over 5 MB, binaries (a NUL in the first 8 KB) and Git LFS pointers, and it does not
// descend into a directory that holds a ".git" (a nested repository is a repository of its own).
package plain
