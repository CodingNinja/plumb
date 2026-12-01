# m2-go-14: first-parent via rev-list, sparse via skip-worktree

Context: review found FirstParent with empty Tips yielded nothing, the chain filter depended on emit order, and a deleted file in a sparse repo was reported not_checked_out.

Decision: FirstParent with empty Tips returns ErrFirstParentNeedsTips. Otherwise git (`rev-list --first-parent`, with Exclude and --max-count) names the first-parent ids; the log walk is filtered by that set and stops once it is exhausted. not_checked_out requires `ls-files -t` to report `S` (skip-worktree) for the path.

Why: order-independent and correct; the history package (out of scope) has no first-parent option for arbitrary tips. Memory is one id per first-parent commit (bounded by MaxCount when set), never bodies or diffs.

Revisit if: history.Walker gains a first-parent mode for arbitrary tips, or first-parent histories reach millions of commits.
