# mp-19: plain folders (reposource/plain and the Go gitignore matcher)

## Context

A real note folder (for example `~/Downloads/x-analysis`) is not a git repository (lead-56, PO 2026-11-26). §10.2 says
plain folders use a gitignore matcher tested against git. The indexer reads only through `repo.Full` (S27), so the
folder needs an implementation of it, and the matcher needs to agree with git.

## Decisions

1. **Two packages.** `git/ignore` is a pure matcher (reads only through an `fs.FS`, no git, no Plumb types);
   `git/reposource/plain` is the `repo.Full`. The matcher has no dependency the repo does not already have.
2. **A plain folder is `Facts.CommonDir == ""`** (`plain.IsPlain`), as §9.2 stores `git_common_dir` NULL. `ObjectFormat`
   is sha1; `RootCommit` is zero. One worktree, the folder, `Main`.
3. **No history, no error.** Refs, Commits, Diff and Tree are empty iterators; `MergeBase` is `ok=false`, `IsAncestor`
   false, `AheadBehind` 0,0, `ReadBlob` is `BlobUnavailable`. The indexer can call the same methods on every source
   and never special-cases an error. History features are switched off by the caller, from `IsPlain`.
4. **Content oid = `core.HashBlob(HashSHA1, bytes)`** (`plain.BlobOID`), the `git hash-object` algorithm already in
   core, proven against `git hash-object` in a test. Status does not hash (it would read every file); the indexer
   hashes what `ReadFile` returns.
5. **Status** walks the folder with `os.Root.FS()`, streaming, in git's bytewise path order (a directory sorts as
   `name/`), and yields `StatusUntracked`. It skips: symlinks (a symlinked doc is indexed once, at its real path,
   §10.1), `.git` anywhere, directories that contain a `.git` (a nested repository is a repository of its own, as git
   treats it), ignored paths, and, per §10.2, secret-looking names, files over 5 MiB, binaries (NUL in the first
   8 KiB) and Git LFS pointers. Files between 2 and 5 MiB are listed: the text package marks them source-only.
   Reading the first 8 KiB of every candidate is the price of the binary and LFS rules; a dataless file is listed
   without being opened. An unreadable file or directory is skipped (git does the same), not a failure of the walk.
6. **Ignore rules.** `.gitignore` and `.plumbignore` in every directory, same syntax; in one directory `.plumbignore`
   is read after `.gitignore`, so its negations win. Deeper files beat shallower ones; last match in a file wins; a
   path under an ignored directory is ignored. `$GIT_DIR/info/exclude` and `core.excludesFile` are not read (no git dir,
   and Plumb never reads the user's git config). A symlinked ignore file is ignored, as git does. An unreadable ignore
   file counts as empty (git warns and carries on).
7. **Always-ignored list is built in** (`ignore.AlwaysIgnored`, on by default, `Options.NoBuiltin` for the git
   comparison): `.git` element, `.env`, `.env.*` (except `.example`, `.sample`, `.template`), `*.pem`, `*.p12`,
   `*.key`, `*.keystore`, `id_rsa*`, `credentials*.json`, case-insensitive, files only. A `.plumbignore` negation
   cannot re-include them. `ReadFile` refuses such a name with `ErrSecret` ("never read").
8. **Case.** Matching is case-sensitive unless `Options.FoldCase` (git's `core.ignorecase`). `git init` sets
   ignorecase on a case-insensitive volume, but a plain folder has no config to say so, so the caller decides (mp-20
   can set it from the volume). Both modes are tested against git.
9. **Matching engine.** A port of git's `wildmatch` with `WM_PATHNAME` semantics, compiled to tokens and run as an
   automaton: cost is `len(text) * len(pattern)`, so a hostile pattern in a user's `.gitignore` cannot go exponential.
10. **Proof against git.** `git check-ignore --stdin -z` on generated fixtures: a hand-written corpus (negation,
    anchored, dir-only, `**` in every position, brackets and classes, escapes, trailing spaces, CRLF, nested files that
    override each other, ignored directory hiding its own ignore file, unicode) and a seeded random corpus (120 seeds
    in the gate; `PLUMB_IGNORE_SEEDS=2500` for a wide sweep, which agreed on all 2,500 when written). git settings are
    pinned (no global excludes, `core.ignorecase` explicit). Without git the tests skip, or fail under
    `PLUMB_REQUIRE_FIXTURES=1`.
11. **Open holds one `os.Root`** for the folder's life (the git source opens one per call): the matcher caches parsed
    ignore files per directory against it, and `Status`/`Ignored` call `Refresh` first so edits are seen (a stat per
    ignore file per call, not a re-read).

## Why

Smallest thing that makes a plain folder indexable through the interfaces that exist, with no second read path, no new
dependency, and a matcher whose behaviour is checked against the oracle rather than argued from the man page.

## Revisit if

- The indexer needs LFS pointers labelled rather than skipped (the git path labels them; `Status` has no field for it).
- Folders with hundreds of thousands of files make the per-file head read too slow (then move the binary check behind
  an option and let the indexer sniff).
- A plain folder inside a git repository's ignored area needs `info/exclude` semantics.
