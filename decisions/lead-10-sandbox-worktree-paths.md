# lead-10: Sandbox relocation matches whole paths only

Context: M3a verifier saw TestFactsBareWithWorktrees fail in full `go test -race ./...` runs in a fresh clone under $TMPDIR (/var -> /private/var).

Cause: testsupport.Sandbox rewrites absolute paths in linked-worktree link files from the fixtures folder to the copy. It matched the prefix anywhere in the text. The symlinked form (/var/.../fixtures/entropy-edge) is a substring of the real form (/private/var/...), so a fixture that recorded the real form was rewritten to "/private" + <copy root>. When the copy root itself is in the real form (TMPDIR=/private/var/...), the result was /private/private/var/... and git said "not a git repository" (or found the original). Reproduced in a fresh clone with TMPDIR=/private$TMPDIR: `go test -run TestFactsBare ./internal/git/discovery` failed 1/1; with the default TMPDIR it passed (also reproduced the pass-alone/fail-in-env split). I could not reproduce the exact verifier failure with the default TMPDIR in a full run (full suite passed once before the fix), so the verifier's environment differed in its path form.

Decision: a prefix only matches at a path boundary (start of text, whitespace, quote, `=`, `:`, `,`, `(`, `[`, or right after `file://`). Both the symlinked and real forms are still tried. Unit test: TestRewrittenIgnoresPrefixInsideLongerPath.

Why: smallest change that keeps every existing form working; no change to test assertions.

Revisit if: link files start recording paths in another syntax (for example relative gitdir), or a fixture test fails again with a path that names the original fixture: then check the recorded form first.
