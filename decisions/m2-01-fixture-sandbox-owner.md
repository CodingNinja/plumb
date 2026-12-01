### m2-01-fixture-sandbox-owner · 2026-11-13 · M2 · FixtureSandbox.copy returns an owning sandbox, not a bare URL
Context: The brief sketched `FixtureSandbox.copy(profile:, repos:) -> URL` with the copy in an auto-removed TempDirectory. A bare URL has no owner, so the copy could not be removed automatically.
Decision: `copy` returns a `FixtureSandbox` (final class) holding the TempDirectory; `root` is the copy folder and `url("<repo>")` a copied repo. The copy is deleted when the sandbox is released. Links (worktree `.git` files, `worktrees/*/gitdir`, alternates, remote URLs) are rewritten only when they point at a repo that was copied.
Why: Automatic cleanup without leaking temp dirs; keep the sandbox alive for the length of the test.
Revisit if: a test needs the copy to outlive the sandbox object.
