# fp-c5 handoff

Done: schemas (IndexStatsResult, IndexDumpRow/Result, IndexPrioritiseResult, WhatIfAction/Change/Affected,
KnowledgeWhatIfResult, FileLastChange), the four ops in openrpc.json, FilesPageResult `last_changed` + `docs_about`,
regenerated Go/Swift/TS clients, demo fakes (`demo/shell/fp_index.go`, `demo/reader/fp_whatif.go`, one method name
added to `registerKnowledgeLists` with the conductor's OK), coverage params, two small tests.
Decisions: decisions/fp-c5-contracts.md.

Not done (other tickets): real handlers (fp-51c, fp-52b, fp-52d, fp-56e), CLI, Swift UI. The demo's FilesPage still
answers "unknown file" without `last_changed`; fp-56e fills it for real.
