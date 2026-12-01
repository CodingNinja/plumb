# fp-41a: repos.scan (daemon)

Done
- `backend/internal/service/repos/scan.go`: the walker and the git probe. `register_scan.go` registers `repos.scan`
  (`ScanContributions`); `backend/internal/service/register_scan.go` adds it to the service catalogue.
- Looks three folders down, skips node_modules .build DerivedData Pods vendor .venv target dist build (counted in
  `skipped_count`), skips other hidden folders, never follows symbolic links.
- A linked working copy is listed as its main repository (once), counted in that row's `worktrees` (read from the
  git folder, no git process). Submodules and nested clones are rows of their own.
- Plain folders directly inside the scanned folder get a row (`has_git` false) when they hold Markdown and at least one
  repository was found.
- Counts: Markdown (.md .markdown .mdx) and source files by extension, 3 s per repository, 30 s in all, 8 at a time.
  No index is opened; nothing is written or registered.
- Git probe: once per scan, 3 s in all (`git --version`, then one read of one repository, preferring one owned by
  another user). Missing -> outcome `git_missing`; older than 2.36 -> `too_old`, fix `brew install git`; dubious
  ownership -> exact `git config --global --add safe.directory <path>` (same quoting as the git runner).
- `already_added` compares the resolved folder with the registered repositories' root paths.
- Tests: `scan_test.go` (fake git, temp folders).

Not done / choices
- A folder inside a repository (not its top) answers not_a_repository; it does not walk up to the enclosing repository.
- iCloud / network flags come from `watch/volumes.Classify` (one stat per row).
- Counts stop at the budget without telling the caller they are partial (the contract has no field for it).
- `fix_command` for a too-old git assumes Homebrew; the Swift side may word the surrounding text.
