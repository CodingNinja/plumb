# mp-01: real-mode service layout and contribution rules

## Context
MP makes `plumbd -mode standalone` serve the real stores. Eighteen tasks add ops, topics and engine adapters in
parallel with M4 and M5, so the package layout and the way an area plugs in had to be fixed first (plan notes,
design/plans/MP.json "LAYOUT CONTRACT"; seams S9, S10, S16, S50, S51-S58).

## Decision

### Package layout (copied from the plan's layout contract)
- `backend/internal/service/kit`: contracts and helpers every area uses: contributions, Runtime/Repo, scope, meta,
  errors, cursors, wrappers.
- `backend/internal/service`: `Register` + `Build` + `SessionConfig`; one `register_<area>.go` per area task.
- `backend/internal/service/<area>` (repos, docs, render, links, timeline, judge, findings, scores, claims):
  transport-free handlers (S16).
- `backend/internal/service/live`: the change-feed topic helper.
- `backend/internal/daemon`: runtime, live watching, L2 hook/run; `daemontest` for tests.
- Area packages import kit and store interfaces only, never another area, the daemon, demo, SQLite or records
  packages (store rules, AM1 §4.5). `cmd/plumbd` composes daemon + service. Demo mode is untouched apart from
  mp-02's two new ops.

### Contribution rules
1. Everything an area adds is a `kit.Contribution` (`Origin(){Pack, Version}`, `Key(){Kind, ID}`); v1 contributes
   pack `core` (`kit.CorePack`). A contribution without a pack and version is refused (S52).
2. `kit.NewCatalogue` (through `service.Build`) refuses duplicate keys at construction: the same method, the same
   topic, or the same provider id within one kind, whichever pack contributes it. Every problem is reported at once.
3. Kinds are open strings. The catalogue never switches over a closed list of kinds: areas find their providers with
   `kit.All[T](cat)` (a type filter), and a pack can define a new contribution type without changing kit (S51).
4. The kinds kit defines: `Op{Method, Handler, Limits}`, `Topic{Topic, Source}`, and the providers `DetailEnricher`,
   `RowEnricher[Row]`, `SummaryCounter`, `OverlayProvider`, `ConnectionProvider`, `DiffBaseProvider` (embed
   `kit.Provider{Pack, Version, Kind, ID}`). A `DiffBaseProvider`'s ID is its `Base()` value.
5. Registration: each area task adds one `backend/internal/service/register_<area>.go` whose `init()` calls
   `service.Register(func() kit.Contribution { ... }, ...)`. Constructors run once per `Build`, so every catalogue
   gets fresh values.
6. Unbound ops are never faked: an op nobody registered is absent from welcome `ops[]` and answers method-not-found.
   Engine-backed fields stay in mp-02's "not computed" forms until a provider fills them.
7. Engine stores that land later are reached with `kit.As[T](repo.Index())` (FindingReader, ScoreReader, GraphReader,
   ClaimStore) or `kit.As[T](rt.Ledger())` (JudgmentStore); kit does not change when M4/M5 land.

### Choices inside the kit (not settled by the card)
- **Handler shape.** Constructors take no arguments (the `demo.Register` pattern), so a handler gets the runtime at
  call time: `kit.Handler func(ctx, *kit.Call, decode)`. `Call` carries Method, Runtime, Catalogue (for providers),
  Principal, `_meta`, the op's Limits and a logger with method and trace_id. `Topic.Source` is
  `func(kit.Runtime) session.TopicSource`, called once at Build.
- **Errors.** Handlers return store/kit errors as they are; the wrapper maps them (`kit.MapError`): ErrNotFound ->
  not_found, ErrCursorExpired -> stale_snapshot, ErrInvalidCursor -> -32602 invalid_params `cursor.invalid`,
  ErrRepoMissing -> repo_missing, ErrBlobUnavailable -> blob_unavailable (retryable), ErrScopeCommitUnsupported ->
  -32602 invalid_params `scope.commit_unsupported`; RPC errors, gen.ErrInvalidParams, forbidden and context errors
  pass through to the dispatcher; anything else is logged with its cause and answered `unavailable` with a fixed
  message. `kit.DecodeParams` decodes and validates params (wrapping gen.ErrInvalidParams).
- **Cursors (S9).** `c1.` + base64url(list NUL store cursor), where list is the op method (`Call.Page`/`Call.Next`)
  or a caller-chosen list name. A cursor from another op or a malformed one is invalid_params. Not signed: the store
  still checks what it decodes.
- **Limits (S10).** Per op in the catalogue (`Op.Limits{Default, Max}`; zero means store.DefaultLimit/MaxLimit, Max at
  most store.MaxLimit). A request limit of 0 or less gets the default; a larger one is clamped to the max.
- **Scope resolution.** default -> the Default snapshot; branch -> `refs/heads/<name>` (short or full name);
  worktree -> the worktree snapshot whose path is Name (ScopeOf reports worktrees by path); working_tree -> the
  worktree snapshot of the main checkout (`Facts.WorktreeRoot`, symlinks resolved like the pipeline does), or the
  default folder snapshot of a plain folder; commit -> invalid_params `scope.commit_unsupported` until view-at-commit
  lands (M7c). Evicted snapshots never match. `kit.ScopeOf` is the inverse, so scopes.list and resolution agree.
- **ResultMeta.** snapshot_id `<repo_id>/<view id>@<snapshot generation>`, generation = the index's publish count
  (`RepositoryRecord.Generation`), indexed_at = the snapshot's, stale = a job is running (State indexing) or the
  snapshot is not `ready`.
- **Idempotency.** Copied from demo/host/wrap.go (not imported): first result per (subject, org, key) for 24 h in
  memory, same canonical params (RFC 8785, `_meta` dropped) replay, other params conflict, failures forgotten.
  deadline_ms is already applied by the dispatcher, so the wrapper does not apply it again.
- **Runtime.Repo** fails with ErrRepoMissing for an id that is not registered; an offline repository is returned with
  Status offline, and its Source reads fail with ErrRepoMissing. `Repo.Reconcile` returns the job id (mp-04).
- **Events.** `Runtime.Events()` is a small publish/listen interface (Publish never blocks; a listener that falls
  behind is closed with `Lost()` true, so the subscription resets). The daemon implements it (mp-03/mp-04).

## Why
The card's contracts, kept as small as they can be while letting 14 feature tasks and 3 adapters land without
touching kit (PO lean rule; lessons rule 14).

## Revisit if
A pack needs contributions to be enabled per org (S58: filter the list before `Build`), view-at-commit lands (M7c:
resolve commit scopes), or a second backend needs signed cursors.

## Active worktree (review fix)

`kit.Repo.ActiveWorktree() string` is the root passed to `pipeline.Deps.ActiveWorktree` ("" = main checkout). The
`working_tree` scope resolves to that worktree's snapshot, and `ScopeOf` names it `working_tree`; `kit.ActiveRoot`
falls back to `Facts.WorktreeRoot` when it is "". mp-03 implements the accessor from the pipeline's setting.
