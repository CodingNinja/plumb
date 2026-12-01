# m3b-11: the re-attachment reason, derived from what Plumb can observe

## Context
§9.1.2 picks `doc_aliases.reason` from d's origin commit (is it an ancestor of the default tip, is it unreachable,
is there a patch-id-equal commit). That commit is not available: a `b_` id is a hash of (repo, path, first branch
commit) and cannot be reversed, and after a squash, rebase or filter-repo the pre-rewrite commits are deleted refs
or dangling objects that Plumb never reads (S27: no fetch, bounded reads). What reattach@1 can see is d's kind, all
of d's anchors (content oid, captured order) and the target's revisions (commit, blob, first-parent, reachable),
plus `repositories.was_shallow`.

## Decision
- `p_` -> `provisional_committed` (an uncommitted doc whose first committed form is the target).
- `b_` ->
  - `provisional_committed` when an anchored blob is in a target revision on a commit reachable from the default
    tip but not on its first-parent line: the branch's own commits were merged (a merge commit), so the target is
    the doc's committed form, not a rewrite;
  - else `rebase` when two or more distinct anchored blobs appear in the target's first-parent revisions, in the
    order they were first anchored (the branch's versions were replayed one commit each);
  - else `squash_merge`: one squashed revision holds the latest content, or no anchored blob appears (an exact or
    path match on edited content). A one-version branch cannot be told apart from a squash and counts as one
    (the GitHub default for agent PRs). Anchored blobs on the first-parent line out of anchored order also count
    as a squash: that is not a replay of the branch.
- `d_` -> `unshallow` when `was_shallow` is set, else `history_rewrite`.
- Revisions with `Reachable = false` never count (they are history Plumb happened to index, not the target lineage).
- `method` is the step that matched (`exact`, `path`, `lineage`); `at` is `as_of`. Ties stop at the first step that
  has any candidate (a unique candidate at a later step does not break an earlier tie). Path J >= 0.80 over the
  16-value signature means at least 13 equal positions, compared in integers.

Checked against the four entropy-small shapes (seeds in Fixtures/entropy-small/ledger-seed, git in the fixture
repos): squash (`LEDGER_DESIGN.md`, anchors bccbb631 -> 2819bcd1 -> 8fe1e090, target has one first-parent
revision 8fe1e090 at 3824986a) -> squash_merge; rebase (`docs/trim-tuning-notes.md`, anchors cf6913e6 -> 1a0494b2,
target first-parent A cf6913e6 at ae095b69, M 1a0494b2 at 188127ee) -> rebase; shallow d_ with was_shallow ->
unshallow; filter-repo d_ without it -> history_rewrite. All four match by `exact`, as expectations.json says.

## Why
Every input is observable without reading dangling objects, the rule is deterministic, and it reproduces the
fixture expectations. The spec's ancestry wording describes the same situations; this is the evidence available
for them.

## Revisit if
- `was_shallow` gains a timestamp (the spec says "flipped since the anchor was captured"): compare it with the
  latest anchor's `captured_at` so an old d_ orphan in a since-unshallowed repo is not called `unshallow`.
- A merge-commit merge of a multi-commit branch is common enough that `provisional_committed` there confuses users.
- Plumb starts recording pre-rewrite commit facts (reflog, patch ids): then the spec's ancestry rules can apply.
