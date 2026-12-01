# fp-29a: open on the branch that is checked out

Decision (PO, decisions/0004): when the working copy is on a branch other than the default branch, Plumb opens on
the working copy, as Xcode, GitHub Desktop and Tower do. On the default branch nothing changes.

How it is built, and why in this shape:

- One place decides: `kit.OpenScope` (service/kit/scope.go). It asks git which branch the active working copy
  (`kit.ActiveRoot`, the root the `working_tree` scope reads) is on (`Source().Worktrees`, no new protocol call) and
  compares it with the default branch. A different branch with an indexed working copy gives the scope
  `working_tree` named by the branch; anything else (default branch, detached HEAD, working copy not indexed yet, git
  cannot answer) gives the default scope. So the Mac app, the iPhone reader and MCP can all ask the same function's
  answer.
- Today (`today.list`, queue and `_meta`) reads that snapshot through `openSnapshot`.
- `repos.scopes` returns it as `current`. No protocol field was added: `Scope.name` already exists and is ignored by
  `ResolveScope` for `working_tree`, so `current = {kind: working_tree, name: "feature/x"}` says which branch the
  working copy is on. The openrpc description of `Scope.name` says "absent for default and working_tree"; it
  already did not hold for `current` on the default branch (name = branch). Left as it is (an-00 owns the protocol).
- Detached HEAD is treated as "no branch": it opens on the default branch, as before, because there is no name to show.

Not changed: other findings operations (`findings.*`, receipts) still default to the default snapshot unless the
caller passes a scope; the Mac window opening on the working copy is fp-29b.
