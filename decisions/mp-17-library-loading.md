# mp-17: loading a repository the daemon is still indexing

**Context.** Against a real `plumbd -mode standalone` on a fresh repository, `documents.list` and `timeline.list` answer `not_found` until the first index run has produced the repository's default scope, then `timeline.list` answers an empty page for a few more seconds while history is read in. `repo.changes` announces only new commits, so it never announces the back-filled history. Found with the Real suite.

**Decision.**
1. A failed first load is repeated quietly every 2 s up to 8 times; the screen says "Loading" meanwhile and shows the error with Retry only after that (`automaticRetries`, `retryDelay`).
2. Both models also follow `index.progress` for their repository and read the list again on `index.idle` (the daemon's "run finished"), so the first index run fills an already open screen.
3. A `.reset` keeps what is shown and marks it stale until the next snapshot replaces it (as Today does).

**Why.** The PO opens Documents seconds after starting a repository; an error then would be wrong. The daemon's own signal (`index.idle`) is the honest trigger, no polling.

**Revisit if** the daemon answers an empty or `indexing` state itself (then the quiet retries can go), or `repo.changes` starts to announce back-filled history.
