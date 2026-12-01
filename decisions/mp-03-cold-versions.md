# mp-03: when the daemon runs a cold index, and where it keeps the versions

## Context

The card: run Cold "when the index has never been built or pipeline.Versions differ from the stored ones". Nothing
stored the pipeline's versions yet (the index's `meta` table documents `engine_versions` and `adapter_versions`,
but no code writes them, and `engine_versions` is meant as `{rule_id: version}`, finer than `pipeline.Versions`).
Separately, an index of another schema epoch is opened read-only (`IndexFile.Stale`) and the pipeline refuses it
(`pipeline.ErrStaleIndex`).

## Decision

- After a cold index completes, the RepoRuntime writes `meta.pipeline_versions` = `pipeline.Versions` as JSON
  (json/v2, deterministic) in one unit on the index's lane, through `recindex.Meta` (`store/records/index/meta.go`, lead-granted; a key
  allowlist holding only `pipeline_versions`, since depguard keeps SQL inside the store packages). The start job runs Cold when the
  key is absent (never built, or the last cold index did not finish) or differs from `Pipeline.Versions()`;
  otherwise it runs nothing. An unreadable value counts as absent.
- A stale-epoch index is replaced at runtime start through `IndexFile.Rebuild` with an empty populate (a fresh,
  migrated file with a new feed epoch), which the start job's cold index then fills. Readers are rebuilt on every
  swap (`OnSwap`).

## Why

- `meta` is the index's operational key/value store (excluded from the L1 dump), so the key changes no derived
  data and needs no migration. A new key keeps `engine_versions` free for per-rule versions when engines land.
- Writing the key only after Cold returns nil means an interrupted cold index reruns on the next start (jobs are
  idempotent, S28).
- The empty-populate rebuild is the smallest correct path: the pipeline builds its passes over `Files.Index().DB()`,
  so it cannot populate the `.building` file itself; v1 has no reason to keep serving a stale epoch.

## Revisit if

- Another caller needs a meta key (add it to `metaKeys`), or engines start writing
  `engine_versions`/`adapter_versions` (then derive the decision from them).
- Rebuilding a stale index has to keep serving old data until the new one is filled (needs the pipeline to run
  against a given DB).
