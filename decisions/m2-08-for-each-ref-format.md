# m2-08: RefReader uses a %00 format with newline terminators
Context: git 2.40.1 `for-each-ref` has no `-z` (verified: "unknown switch `z'").
Decision: `--format=%(refname)%00%(objectname)%00%(upstream)%00%(*objectname)%0a`, split on newline then NUL. Only refs/heads, refs/remotes, refs/tags are listed.
Why: neither NUL nor newline can occur in a ref name.
Revisit if: other ref namespaces (notes, stash) are needed.
