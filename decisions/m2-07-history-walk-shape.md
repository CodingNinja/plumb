# m2-07: shape of the history walk

Context: §10.2 asks for a cold first-parent walk of the default branch, then the other refs minus the walked commits; an incremental walk `<new> ^<old>`; trees only in partial clones (V49).

Decision:
- Pass 1 is `git log --first-parent <defaultRef>`. Pass 2 lists `rev-list --branches --remotes --tags` (no diffs, so cheap), drops the oids pass 1 already emitted, and fetches the rest with `git log --no-walk=unsorted <oids>` in chunks of 500. This avoids computing every first-parent diff twice, which `log <tips> ^<walked>` cannot (the walked set is a chain, not a boundary). Refs outside branches, remotes and tags (`refs/stash`, `refs/notes`) are not walked.
- Every pass uses `--diff-merges=first-parent`, so a merge commit has the same `files` (the diff against its first parent) in the cold, incremental and `--no-walk` passes.
- Rules for agent attribution: only rule 2. `agentRule` is the string `trailers` (`CommitRecord.trailerRule`) for both a `Co-Authored-By: Claude`/`noreply@anthropic.com` trailer and the "Generated with [Claude Code]" marker. Only the three known trailers are kept in `trailers`.
- Incremental with an old tip that git no longer has (garbage collected after a force-push): the log fails with a bad-object error, and the walker retries without the exclusions (the caller upserts by oid). In a partial clone git 2.40 may attempt a lazy fetch for that missing commit before failing; commits are never filtered out of `blob:none` clones, so this only happens after gc of unreachable commits. `unreachable` returns [] in that case.
- `numstat` counts are matched to files by new path; `-` (binary) gives nil counts.

Why: fewer git processes and diffs, one record shape for all passes, and no network access.

Revisit if: M3 tracked branches or snapshot overlays need refs outside branches/remotes/tags; or a repository with hundreds of thousands of commits makes the `rev-list` oid list too large to hold (stream it to chunks instead).
