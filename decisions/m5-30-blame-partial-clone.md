# m5-30: blame in a partial clone

Context: git blame walks older blobs and would lazy-fetch missing ones; the runner's GIT_NO_LAZY_FETCH is only honoured from git 2.45 (contract.Recommended), and runner's -c allowlist cannot set remote.<n>.promisor=false (M2 contract).

Decision: in a partial clone (or any repo with a promisor remote) Blame runs only if the file's blob at the commit is local AND git >= Recommended; otherwise it yields an error wrapping reposource.ErrBlameUnavailable (callers treat as "no attribution"). A git failure during blame in such a repo is also wrapped in ErrBlameUnavailable. Non-partial repos are unaffected.

Why: honours "never fetches" on old git without touching the runner. Cost: on git < 2.45 partial clones get no blame.

Revisit if: the runner allowlist gains remote.*.promisor, or old git must support blame in partial clones.
