# AM1 · Go core, one WebSocket protocol, identity seams for users and teams

**Status: APPROVED by the PO 2026-11-24.** Where this file and `design/APP_DESIGN.md` disagree, this file wins
(see the banner at the top of APP_DESIGN.md). Hosted service, accounts, payments: **long-term only**. Spend no effort
on them beyond keeping the seams below so nothing blocks them later; account and plan values are hardcoded in v1. Items marked **(verify Vn)** are checked in the M0b spike (section 10).

## 1. Decision

Plumb's core (git, watch, stores, markdown, adapters, engines, indexer, service, AI queue, CLI, MCP, hook) moves from
Swift to **Go**, and runs as a per-user daemon, **`plumbd`**. Every client talks to it over **one WebSocket protocol,
`plumb.v1`**: the Mac app, the iOS/iPadOS companion, the CLI, the MCP bridge, the hook and, later, a web UI and
Windows and Android apps. Identity is **designed in but delegated out**: users, organisations and teams will live in an external identity
system (Ory or similar). Plumb defines three interfaces (authenticate, authorize, entitlements), stores only opaque ids, and ships a
local single-owner implementation, so hosting later plugs in a provider instead of rewriting anything (section 6).

Why: the core must run on macOS, Windows, Linux and in a hosted service. Go cross-compiles to all of them from one
machine, is strong at long-running network services, and its standard library covers TLS, X.509, HTTP and
WebSocket upgrade. Swift stays for the Apple UIs, where it is the best tool.

Rejected: portable Swift (weak on Windows and Android, and the server stack is weak on Windows); a Rust core
(strongest at running inside each app's own process, but the PO chose a daemon reached by every client over the
network, and Go fits that better).

## 2. What stays and what changes

| Area | Stays | Changes |
|---|---|---|
| Product spec (§1–§7 behaviour, §10 engine rules, §11 AI rules, §16 acceptance intent) | all of it | transports and process wording only |
| Five never-break rules, P-principles | all | enforced by Go analyzers instead of Swift lint (section 4.4) |
| git CLI only (A5), invocation contract, never fetch, never write a repo | all | `os.Root` read-only access for worktree files (4.2) |
| Four SQLite files (A2) and the exact §9 SQL | all | plus `org_id` / `actor_id` identifier columns on ledger rows (6.2) |
| Content-addressed derivation (A3), doc identity (A4) | all | none |
| One `KnowledgeService`, many transports (A9) | the idea | now one protocol, many endpoints (5.1) |
| Spec-first contract (A10) | the idea | OpenAPI → an OpenRPC catalogue of `plumb.v1` (5.8) |
| One app process (§8.3) | — | replaced: `plumbd` daemon is the single writer; apps are clients (3) |
| M1 `tools/entropy` (Swift fixture generator) | as is | its output is git repos and JSON, so Go tests use it unchanged |
| M0 Swift work: XcodeGen, app shells, design tokens, DesignLint, signing, simulator plumbing | as is | `PlumbHookCore` and the Swift core targets retire |
| M2 Swift code (about 5k lines landed) | kept on a branch as the reference | redone in Go; its tests become the Go test list; the SQL files are reused verbatim |

## 3. Architecture and process model

```
 Plumb.app (Swift) ─┐   plumb CLI ─┐   plumb mcp (stdio↔ws bridge) ─┐   plumb-hook ─┐   iPhone/iPad ─┐   web UI (later) ─┐
                    │               │                                │   (spool or   │   (wss + mTLS)  │   (wss + session) │
                    └──────── ws over the user's Unix socket ────────┴─ one request)─┘                 │                   │
                                         │                                                           │                   │
 ┌───────────────────────────────────── plumbd (Go, one per user; hosted: one per deployment) ─────────────────────────────┐
 │  endpoints: unix:/run/plumb.sock (/v1/ws) · LAN wss (paired devices, opt-in) · loopback ws (v1.1, opt-in) · hosted wss  │
 │  session layer: handshake, auth, principal, subscriptions, back-pressure ── dispatcher: catalogue op → authz → handler  │
 │  KnowledgeService (queries, commands) ── AI job queue (providers are workers, 5.7) ── change feed (cursor = seq)        │
 │  indexer pipeline S1…S8 ── engines L1/L2 (pure) ── git runner pool ── watch backends (FSEvents / inotify / RDCW)        │
 │  stores: index.sqlite ×repo · cache.sqlite · ledger.sqlite · activity.sqlite (one writer goroutine each)               │
 └──────────────────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- **`plumbd` is the only writer** of every database, which keeps today's one-writer-per-file rule. It is bundled in
  `Plumb.app/Contents/Helpers/plumbd` and registered as a per-user LaunchAgent through `SMAppService.agent(plistName:)`
  **(verify V58)**, so the CLI, MCP and hooks work while the app is closed. On Linux it runs as a `systemd --user`
  unit, on Windows as a per-user logon task, and hosted as a container.
- **The Mac app is a client.** It launches or wakes `plumbd`, checks the protocol and build version in the handshake,
  and after a Sparkle update restarts the daemon when the versions differ.
- **The CLI is the same Go binary** (`plumb`). It does not read SQLite directly any more; every read and write goes
  through `plumbd`, which it starts on demand.
- **The hook stays tiny and fast:** a separate small Go binary, `plumb-hook`, that appends one spool line or makes one
  request over the Unix socket (250 ms timeout, fails open). Its p95 budgets (30 ms PostToolUse, 50 ms SessionStart)
  are re-measured in M0b **(verify V57)**. The pre-rendered briefing files (`run/briefing/…`) are unchanged.
- **The spool stays** for when `plumbd` is down; `plumbd` ingests it idempotently by event id on start.
- **Daemon structure follows §12:** one binary with modes (S25), layered config (S32), slog and trace ids (S50),
  an injected clock (S14).
- **Platform-specific parts** sit behind Go interfaces with one file per OS (`_darwin.go`, `_linux.go`,
  `_windows.go`): file watching, volume classification and dataless files, bookmark resolution, the socket peer
  check and the data directory. Everything else is portable code.

## 4. Go stack (modern Go only)

### 4.1 Toolchain and language
- **Latest stable Go**, pinned with the `toolchain` line in `go.mod`, and resolved at bootstrap like the Swift
  packages were (decision file with exact versions). The build machine has go1.25.4; M0b upgrades it if a newer
  stable release exists.
- Use the modern language and library, and record any exception as a decision: generics; range-over-func iterators
  (`iter.Seq`, `iter.Seq2`) for row and event streams; `log/slog` for all logging (no `log` or third-party
  loggers); `errors.Join` and wrapped errors; `context.Context` first on every blocking call; `sync.WaitGroup.Go`;
  `testing/synctest` for every time-dependent test (debouncer, storm mode, back-pressure, timeouts); `testing.B.Loop`
  for benchmarks; `os.Root` for file access below a worktree root; the `unique` package to intern paths and OIDs;
  `tool` directives in `go.mod` for code generators and linters (no `tools.go`).
- **JSON is `encoding/json/v2` (with `encoding/json/jsontext`) everywhere.** `encoding/json` v1 is banned in our
  code by a lint rule. If json/v2 is still behind `GOEXPERIMENT=jsonv2` in the pinned toolchain, the Makefile sets
  the experiment for every build and test; the fallback is `github.com/go-json-experiment/json` (same API, a one-line
  import change) **(verify V51)**.

### 4.2 Libraries (resolve the exact current release at bootstrap; pin in `go.mod` / `go.sum`)

| Need | Choice | Note |
|---|---|---|
| WebSocket | `github.com/coder/websocket` | context-aware, maintained, supports compression and `net.Conn` adapters; works over a Unix socket listener |
| HTTP (only for the WebSocket upgrade, health and OIDC callbacks) | `net/http` with Go 1.22+ pattern routing | no web framework |
| SQLite | **spike decides** between `modernc.org/sqlite` (pure Go) and `github.com/ncruces/go-sqlite3` (pure Go via WebAssembly) | both run without cgo, which keeps cross-compiling trivial; FTS5, WAL, `synchronous=FULL` for the ledger, read concurrency and speed are benchmarked against the Swift/GRDB numbers **(verify V52)**; cgo `mattn/go-sqlite3` is the fallback |
| Migrations | our own `migrate` package | GRDB `DatabaseMigrator` semantics: named, ordered, recorded in a table, never destructive for the ledger |
| Markdown | `github.com/yuin/goldmark` with GFM, footnotes and our own extensions | source positions from segments; GitHub slugger written by us and tested against GitHub's output **(verify V54)** |
| YAML front matter | `github.com/goccy/go-yaml` | `gopkg.in/yaml.v3` is unmaintained |
| Symbols and highlighting | `github.com/tree-sitter/go-tree-sitter` plus the grammar modules for the 6 v1 families | needs cgo: built only with the `cgo` tag; without cgo the spec's heuristic extractor is used, so `CGO_ENABLED=0` builds still work **(verify V55)** |
| File watching | our own thin backends: FSEvents through cgo on macOS (kqueue does not scale to big repos), inotify through `golang.org/x/sys/unix` on Linux, `ReadDirectoryChangesW` through `golang.org/x/sys/windows` on Windows | one `watch.Backend` interface; the debouncer, storm mode and planner are portable **(verify V53)** |
| MCP | `github.com/modelcontextprotocol/go-sdk` (official) | stdio server in `plumb mcp`; tools generated from the catalogue |
| CLI | `github.com/spf13/cobra` | completions for zsh, bash, fish and PowerShell |
| Crypto, TLS, X.509, pairing | standard library (`crypto/tls`, `crypto/x509`, `crypto/ecdh`, `crypto/hkdf`, `crypto/sha256`) | no third-party crypto |
| Identity provider client (hosted, later) | chosen with the provider (for example Ory's Go SDK, or `coreos/go-oidc/v3` + `golang.org/x/oauth2`) | not in v1 |
| Bonjour on the LAN | the Mac app advertises `_plumb._tcp` for `plumbd`'s port; a Go mDNS library only if Windows/Linux LAN pairing is wanted later | **(verify V60)** |
| Tests | standard `testing`, `github.com/google/go-cmp` for diffs, golden files under `testdata/` | `-race` in the gate |
| Lint and safety | `golangci-lint` v2 (staticcheck, govet, errcheck, gosec, depguard, forbidigo), `gofumpt`, `govulncheck`, plus our own analyzers (4.4) | zero findings is the bar, like zero warnings in Swift |

**Rejected:** libgit2 and go-git (A5 still holds: git CLI only), gorilla/websocket, gin, echo, fiber, GORM or any ORM,
`encoding/json` v1, protobuf over the wire for v1 (JSON is debuggable and every client can read it; a binary
encoding can be negotiated later as `plumb.v1+cbor`).

### 4.3 Module layout

```
backend/                     # one Go module, `go.mod` at backend/ (module `plumb.app/backend`)
├─ cmd/plumbd/  cmd/plumb/  cmd/plumb-hook/  cmd/plumb-protogen/
├─ internal/
│  ├─ core/        IDs (DocUID, ContentOID, SnapshotID, Fingerprint), RepoPath, enums, git blob hashing, clocks
│  ├─ git/         contract/ runner/ discovery/ objects/ history/ topology/     (same split as the Swift M2 plan)
│  ├─ watch/       contract/ backend_{darwin,linux,windows}.go planner/ volumes/
│  ├─ store/       migrate/ schema/sql/ (the §9 SQL: index, cache, ledger, activity) infra/ records/
│  ├─ markdown/  adapters/  source/  engines/  indexer/  intelligence/  service/
│  ├─ identity/    Principal, Authenticator and Authorizer interfaces + local implementations (no accounts)
│  ├─ protocol/    generated types and op table (from protocol/plumb.v1), dispatcher, sessions, subscriptions
│  ├─ server/      endpoints (unix, LAN wss, loopback, hosted), handshake, limits
│  └─ testsupport/ fixtures, sandbox copies, scratch git
└─ tests/  invariant/  integration/  conformance/  (golden WebSocket transcripts)
protocol/plumb.v1/           # at the repo root, not in backend/: the contract, OpenRPC catalogue + JSON Schemas (section 5.8)
clients/apple/packages/PlumbClient/   # Swift: generated plumb.v1 types + WebSocket client (replaces PlumbProtocol)
```

### 4.4 Rules enforced by tooling
- **Purity (never-break rule 1):** `depguard` stops `internal/engines` importing `time`, `os`, `net`, `internal/store`
  writers or `internal/git`; engines get a clock and inputs as arguments.
- **Acyclic engines (rule 2):** Go rejects import cycles; inside `engines`, the DAG is a table checked by a test.
- **Determinism:** a custom analyzer flags `range` over a map whose result reaches output without sorting, and
  `math/rand` or `time.Now` in engines. Go randomises map order, so this matters more than in Swift.
- **No repo writes (rule 3):** a custom analyzer allows `os.OpenFile` with write flags, `os.Create`, `os.Remove` and
  similar only in `internal/store` and the spool and data-dir packages; worktree files are opened through `os.Root`
  read-only.
- **json/v2 only:** `forbidigo` bans `encoding/json`.
- **Storage boundary:** `depguard` allows `database/sql` and the SQLite driver packages only under `internal/store/...`
  (section 4.5).
- **Cross-platform:** `CGO_ENABLED=0 GOOS=linux go build ./...` and `GOOS=windows` must pass on every land; core
  tests on Linux and Windows are deferred (PO 2026-11-26); the cross-compile gate stays (section 9).

### 4.5 Storage boundary (SQLite now, swappable later)
SQLite is the only backend in v1. The rule is that nothing outside `internal/store` can tell, so a server database
(Postgres, or a key-value store such as DynamoDB) can be added later by writing a new implementation, without
touching engines, the indexer, the service or the protocol.
- **Domain interfaces, not SQL.** `internal/store` exports interfaces per concern, for example `LedgerStore`
  (`SetFindingState`, `Judgments(ctx, repo) iter.Seq2[Judgment, error]`), `IndexReader` / `IndexWriter` (per repo and
  snapshot), `CacheStore`, `ActivityLog`, `SearchIndex` (FTS5 now; Postgres full-text or a search service later) and
  `ChangeFeed` (cursor-based, feeds subscriptions). They take and return domain types from `internal/core`, never
  `*sql.DB`, `*sql.Tx`, rows, SQL strings or driver types.
- **Transactions are units of work:** `store.Update(ctx, func(tx LedgerTx) error)`, not `sql.Tx`; a backend decides
  how to make it atomic.
- **Queries are named methods.** No caller builds a query; ad-hoc filters are typed option structs.
- **Enforced:** `depguard` allows `database/sql` and the SQLite driver only in `internal/store/...`; `make lint-backend`
  fails otherwise.
- **Contract tests:** each interface has a backend-independent test suite (`internal/store/storetest`) that the
  SQLite implementation runs now and any later backend must pass.
- **Honest limits:** the §9 SQL stays SQLite-specific (STRICT tables, FTS5, per-repo index files), so a new backend
  means new schema and query code inside `internal/store`. Postgres maps closely. A key-value store such as DynamoDB
  also needs a separate search service and access-pattern design, because it has no joins or full-text search. Only
  the store packages would change.
- The data rules in §12 (S2–S14, S31, S41, S42) apply to every store package.
- Not built now: no second backend, no ORM, no generic repository framework.

## 5. Protocol `plumb.v1` over WebSocket

### 5.1 Endpoints (one protocol, several doors)

| Door | URL | Who | Authentication |
|---|---|---|---|
| Local socket | `unix:<data>/run/plumb.sock`, path `/v1/ws` (dir 0700, socket 0600) | Mac app, CLI, MCP bridge, hook | peer uid must be the daemon's user (`LOCAL_PEERCRED` / `SO_PEERCRED`; Windows: the AF_UNIX socket's ACL); on macOS, signed builds also check the code signature through the audit token (cgo, `_darwin.go`), which is today's §8.3 check |
| LAN (opt-in) | `wss://<host>:<port>/v1/ws` | paired iPhone/iPad | TLS 1.3 with mutual TLS: the device certificate from pairing (§7.2), pinned both ways |
| Loopback TCP (v1.1, opt-in) | `ws://127.0.0.1:47821/v1/ws` | IDEs, scripts, local web UI | API token in the `hello`; `Origin` must be on the allowlist |
| Hosted (post-1.0) | `wss://<deployment>/v1/ws` | all clients | delegated to the external identity system (section 6.5) |

Agents keep the doors the outside world dictates: MCP over stdio (`plumb mcp` bridges stdio to `plumb.v1` on the
local socket), hook stdin JSON, and the git CLI. Everything Plumb itself speaks is `plumb.v1`.

### 5.2 Framing
- Subprotocol `Sec-WebSocket-Protocol: plumb.v1+json`; the server refuses anything else with close code 4409.
- **Text frames carry exactly one JSON-RPC 2.0 message** (UTF-8, at most 1 MiB, permessage-deflate negotiated
  except on the Unix socket). JSON-RPC is chosen over an invented envelope because every language has clients for
  it, and MCP and LSP use it, so the MCP mapping is one-to-one.
- **Binary frames carry stream chunks** (document bodies, blobs, rendered PDFs, exports): a 16-byte header
  (stream id u64, sequence u32, flags u32 with END and ERROR bits) and up to 256 KiB of raw bytes. A request that
  returns a stream answers with `{"stream": <id>, "size": …, "sha256": …}`, and the chunks follow; no base64.
- Every message is decoded and validated against its generated type before dispatch; unknown members are kept
  ignorable for forward compatibility; duplicate member names are rejected (json/v2 default).

### 5.3 Session lifecycle
1. **Handshake.** The client's first message must be `session.hello` within 5 s (otherwise close 4408):
   `{client: {name, version, platform, build}, auth: {kind: "peer" | "device" | "token" | "oidc", …},
   resume?: {session_id, subscriptions: [{sub, topic, cursor}]}, want: {ops_version, features[]},
   capabilities: ["open_in_editor", "native_notifications", "render_mermaid", …]}`. Client capabilities tell the
   server which actions this client can perform; the server never assumes a shared file system (seam 48).
2. The server answers `session.welcome`: `{session_id, server: {version, build, protocol: "plumb.v1.<minor>"},
   principal: {subject_id, kind, display, org_id, acting_for?, scopes[]}, account: {the `Account` from
   section 6.1: org name, plan, features, limits, billing state},
   limits: {max_frame, max_inflight, max_subscriptions, rate}, features[], ops[] (the op names this principal may
   call)}`.
3. Requests flow both ways. The server only sends notifications and, for AI workers, job offers (5.7).
4. **Heartbeat:** WebSocket ping every 20 s; two missed pongs close the connection. Clients reconnect with
   exponential back-off and jitter (0.5 s doubling to 30 s) and resume (5.5).
5. **Close codes:** 4400 malformed message, 4401 not authenticated, 4403 forbidden, 4408 handshake timeout, 4409
   unsupported protocol version, 4413 frame too large, 4429 rate limited, 4500 internal error, 4503 daemon restarting
   (reconnect at once), 4511 re-authentication needed (token expired; the client refreshes and reconnects).

### 5.4 Requests, results and errors
- Method names are `<area>.<verb>` and match catalogue op ids: `documents.get`, `documents.render`, `search.query`,
  `findings.setState`, `proposals.review`, `repos.add`, `agents.sessionEvent`, `orgs.members.invite`, …
- Every request may carry `params._meta: {org_id?, repo_id?, deadline_ms?, idempotency_key?, trace_id?}`. A missing
  `org_id` means the principal's default org. Every write op requires `idempotency_key`; the server keeps keys for
  24 h and returns the first result for a repeat (this replaces the spool's ad-hoc event-id rule with one rule).
- Every result that reads indexed state includes `_meta: {snapshot_id, generation, indexed_at, stale: bool}` (today's
  "every response states indexed_at").
- Errors use the JSON-RPC `error` object: `code` (-32700 to -32603 for protocol faults; -32000 for application
  errors) with `data: {plumb_code, message_key, retryable, details}`. `plumb_code` is a stable string from the
  catalogue (`not_found`, `forbidden`, `conflict`, `stale_snapshot`, `blob_unavailable`, `repo_missing`,
  `invalid_params`, `rate_limited`, `deadline_exceeded`, `unavailable`); `message_key` is a localisation key for the
  UI. AI never asserts (rule 4): errors and results carry evidence references, never model prose as fact.
- **Cancellation:** the notification `$/cancel {id}` (as in LSP). Deadlines map to `context.WithDeadline` in the
  handler.
- **Concurrency and order:** requests on one connection run concurrently, up to `limits.max_inflight` (default 32;
  more → error `rate_limited`); results can arrive in any order; writes to one repo are serialised by the daemon's
  writer, so their effects apply in arrival order.

### 5.5 Subscriptions and live updates (replaces GRDB `ValueObservation` in the UI)
- `subscribe {topic, params, cursor?}` → `{sub, cursor, snapshot}`; `unsubscribe {sub}`. Topics are catalogue
  entries: `repo.changes`, `findings`, `documents.list`, `agents.activity`, `index.progress`, `ai.jobs`,
  `org.membership`, and so on.
- Notifications `sub.event {sub, seq, cursor, kind, data}`. `seq` increases by one per subscription; `cursor` is the
  durable position (index `change_feed` sequence, ledger row version, activity id).
- **Snapshot then deltas:** the first reply carries the current state (or a stream id for a large one); later events
  are deltas. A client applies deltas in `seq` order and refetches the snapshot if it sees a gap.
- **Resume:** after a reconnect the client resubscribes with its last `cursor`; if the history is still retained,
  the server replays from there, otherwise it sends `sub.reset {sub, reason}` and the client refetches.
- **Back-pressure:** each connection has a bounded send queue (default 1,000 events or 8 MiB). A subscriber that lags
  past it gets `sub.reset` instead of unbounded buffering, so a slow phone never slows the daemon.

### 5.6 Authorisation at the door
Each catalogue op declares the permission it needs (for example `repo:read`, `repo:triage`, `org:admin`) and
whether the actor must be a human. The dispatcher resolves the principal's effective permission on the target org
and repo through the `Authorizer` (section 6.1) **before** the handler runs; handlers and engines never see
credentials. **Agents and phones cannot change
truth** (rule 5): ops that change judgments require a human principal with `repo:triage` or higher, and agent and
device tokens can never carry it.

### 5.7 AI providers are workers
`plumbd` owns the AI job queue (§11). A provider connects as a worker principal: `ai.worker.register {provider,
capabilities, models, on_device: bool}`, then receives `ai.job.offer` notifications and answers with
`ai.job.claim`, `ai.job.progress` and `ai.job.complete` (results validated by the daemon as today). The Mac app
registers as the FoundationModels worker while it runs; cloud providers are Go workers inside `plumbd`. The per-repo
"on-device only" rule is enforced by the daemon when offering jobs.

### 5.8 Contract: schema-first and generated
- **Source of truth:** `protocol/plumb.v1/openrpc.json` (OpenRPC 1.3: methods, params and result schemas,
  errors) plus `schemas/*.json` (JSON Schema 2020-12), with Plumb extensions per method: `x-permission`,
  `x-human-only`, `x-idempotent`, `x-stream`, `x-topic`, `x-mcp-tool`, and `x-visibility` (`internal`, `app` or
  `public`; only `public` ops may ever be exposed as a public API or SDK; seam 19).
- **Events are catalogue entries too:** every subscription event kind (`sub.event` `kind`) has a versioned schema in
  the catalogue, so the same events can later feed webhooks and integrations (seam 21).
- **Handlers do not know their transport:** an op handler is a plain Go function `func(ctx, principal, params)
  (result, error)` registered in the generated op table; the WebSocket session, the stdio MCP bridge and tests are
  adapters that call the dispatcher. A later HTTP or gRPC gateway is one more adapter (seam 16).
- **Types are codec-agnostic (S17) and stream ids are opaque handles (S22)** (§12).
- **Generator targets are pluggable:** `plumb-protogen` has one target interface; Go, Swift and TypeScript are the
  v1 targets, and Kotlin or C# later are new targets, not hand-written clients (seam 18).
- `plumb-protogen` (our own generator in `cmd/`, about 1–2k lines) generates: Go types with json/v2 tags and the op
  table, Swift `Codable` types and a typed client for `PlumbClient`, TypeScript types for a web UI later, and the MCP
  tool definitions (MCP tools are JSON Schema already, so they map one-to-one). A test fails if generated code is
  stale. An existing OpenRPC generator replaces ours only if it supports Go, Swift and TypeScript with our
  extensions **(verify V56)**.
- **Versioning:** additive changes bump the minor version (`plumb.v1.3`); removing or changing anything needs
  `plumb.v2`, served side by side for a deprecation period. The handshake tells each side the other's version.
- **Conformance tests:** golden WebSocket transcripts under `backend/tests/conformance/` (handshake, auth failures,
  each op's happy path and errors, subscription resume, `sub.reset`, cancellation, streams). Today's golden MCP
  transcripts (M8) become a subset.

## 6. Identity, organisations and teams: designed in, delegated out

Plumb does **not** build its own accounts system. Users, organisations, teams, invitations, SSO and permission
relationships will live in an external identity system (Ory Kratos/Hydra/Keto, or something similar such as
Zitadel, Auth0 or WorkOS with OpenFGA). The backend is shaped so it can plug one in later without touching engines,
stores or the protocol. v1 ships only the local implementation.

### 6.1 The three seams (interfaces in `internal/identity`, about 150 lines; no accounts code)
- **`Authenticator`**: `Authenticate(ctx, credential) (Principal, error)`. The input is whatever arrived at the
  door (peer uid on the Unix socket, a device certificate on the LAN, a bearer token or session cookie when hosted).
  The output is a `Principal`: `{subject_id (opaque string from the identity system), kind (user | agent | device |
  service), display, org_id, acting_for (user subject, for agents and devices), scopes[]}`.
- **`Authorizer`**: `Check(ctx, principal, permission, object) (bool, error)` with objects such as `org:<id>` and
  `repo:<id>`. This is the relationship-check shape used by Ory Keto, OpenFGA and SpiceDB (Zanzibar-style), so the
  hosted implementation is a thin client of one of them.
- **Local implementations (v1):** the peer-uid authenticator returns the implicit local owner (subject
  `user:local`, org `local`; a constant, never the OS uid, because ledger rows keep it forever and must survive a
  new machine or an export/import) or an agent principal acting for them; the LAN authenticator maps a paired device
  certificate to a device principal acting for the owner. The local authorizer is a fixed rule table: the owner may
  do everything; agents and devices get only the scopes in 6.3.

- **`Entitlements`**: `For(ctx, principal) (Account, error)`. `Account` is `{subject_id, display, email?, avatar_url?,
  org: {id, name, plan}, features: {<feature key>: bool}, limits: {<limit key>: int}, billing_state (active | trial |
  past_due | none)}`. Feature keys are the ones the spec's `FeatureGate` already uses (AI tiers, companion, Away
  Access, agent integrations, repo count, and so on). The daemon and the UI ask this, never a hard-coded flag, so
  charging later means changing one implementation.
- **v1 implementation: hardcoded.** One constant account: the local owner in team "Personal" (org `local`, plan
  `unlimited`, `billing_state: none`), every feature on, every limit unlimited. No mock-plan machinery, no billing
  code.

- **Local credentials that v1 does need:** revoking a paired device revokes its certificate and closes its open
  sessions with 4401. Tokens for the loopback door and for agents (§12) are 32 random bytes with a `plb_` prefix,
  shown once, stored only as SHA-256 hashes (as §8.3 already says), and carry scopes, an org, an optional repo list
  and an expiry. Agent tokens can never carry `repo:triage`.

### 6.2 What Plumb stores (identifiers only)
- Ledger judgment rows carry `org_id` and `actor_id` (the principal's opaque `subject_id`); repositories carry
  `org_id`; activity events carry `principal_id`. Locally these are `local` and `user:local`. Adding the columns now
  costs a few lines in M2 and avoids migrating the forever-ledger later.
- Shared versus personal: judgments are shared per org and record who made them; personal state (read marks, pins,
  personal mutes) is keyed by `subject_id`. A personal mute never hides a finding from a teammate.
- No user, org, team, membership or password tables. Names and memberships are read from the identity system when
  needed and never become the source of truth in Plumb.

### 6.3 Permissions Plumb defines (the vocabulary the external system is configured with)
- On repos: `repo:read`, `repo:triage` (may change truth: finding states, verifications, decisions), `repo:maintain`
  (repo settings, agent configuration writes through `RepoWriteGate`), `repo:admin`. On orgs: `org:read`,
  `org:admin`.
- **Never-break rule 5 holds whatever the identity system says:** agent and device principals can never pass a
  `repo:triage` check; the dispatcher refuses before asking the authorizer.
- Each catalogue op declares its permission (`x-permission`), so the hosted mapping is configuration (a Keto
  namespace or OpenFGA model listing these relations), not code.

### 6.4 Account info in the apps
- Settings › Account (Mac and iOS) shows the hardcoded account from `account.get`: name, team, plan. No sign-in
  screen, no upgrade flow in v1. Because the UI reads the `Account` type, a sign-in screen and billing can be added
  later without a redesign. Plumb never stores payment data.

### 6.5 Hosted and real identity (long-term, not designed now)
Not designed or built in v1. The only obligations now: the three seams in 6.1, opaque ids in 6.2, permissions
declared per op (6.3), no client assuming it shares a filesystem with the core, and no store access outside the store
packages. An identity system (Ory or similar) and billing plug into the seams when hosting is planned.

## 7. Swift side

- **`PlumbClient`** (new Swift package): generated `plumb.v1` types plus a WebSocket client. It uses Network.framework
  `NWConnection` with `NWProtocolWebSocket` over `NWEndpoint.unix(path:)` for the local socket and over TLS with a
  client identity for the LAN **(verify V59)**. Async/await API; subscriptions are `AsyncSequence`s feeding
  `@Observable @MainActor` models. It replaces GRDB in the Mac app and `PlumbProtocol`.
- **Retire** the Swift core targets: `PlumbCore` (except what UI code needs, which becomes generated types),
  `PlumbGit`, `PlumbStore` (Mac), `PlumbWatch`, `PlumbEngines`, `PlumbIndexer`, `PlumbService`, `PlumbServer`,
  `PlumbMCP`, `PlumbCLI`, `PlumbCLIMain`, `PlumbHookCore`, `PlumbAdapters`, `PlumbMarkdown`, `PlumbSource`.
- **Keep:** `PlumbDesign`, `PlumbRender` (the TextKit 2 reader, which now renders the render tree from
  `documents.render`: blocks and inlines with source ranges, anchors and resolved links, so there is one markdown
  parser, in Go), `PlumbIntelligence` (only the FoundationModels worker), `PlumbCompanion` (iOS pairing UI, the
  iOS-side cache and the CloudKit pieces if Away Access stays Apple-only), the app shells, the widget and the UI tests.
- **iOS companion:** talks to `plumbd` on the Mac over LAN wss; keeps a small local GRDB cache of what it has seen
  for offline reading.

## 8. Spec sections to amend (on approval)

- `APP_DESIGN.md` §8.1 (A7, A9, A10 rewritten; A11 "Go core daemon", A12 "one protocol", A13 "identity delegated to an external system"
  added), §8.2 diagram, §8.3 process model, §8.4 layout and §8.4.1 targets, §8.4.3 dependencies, §8.5 concurrency
  (goroutines and one writer goroutine per DB instead of actors), §8.8–§8.9 build commands and Makefile contract.
- §7.1–§7.3 companion transport and message types (they become catalogue entries); §9.4 (org and actor columns); §12 (CLI, MCP and hook transports); §13 (the two identity seams, the honest boundary per
  door); §15.1 (Go test frameworks and conformance tests); §16 acceptance rows for M0b and MP; §18.3 verify V51–V60.
- `BUILD_PROMPT.md` §4 (stack), §5 (layout and commands), §6 (milestones, section 9 below), §9 quality bar (Go
  section), §10 anti-patterns (json v1, unsorted maps, cgo outside the allowed packages, `time.Now` in engines).
- Makefile: `test-backend` (`go test -race ./...`), `lint-backend`, `cross-backend` (`GOOS=linux` and `GOOS=windows` with
  `CGO_ENABLED=0`), `protogen`; `test` and `lint` include them; `test-apple-pkg` runs the Swift UI packages.

## 9. Milestone re-plan

| Milestone | Plan |
|---|---|
| M0, M1 | done; unchanged |
| **M0b (new, next)** | Go bootstrap and spikes: module, toolchain pin, json/v2, lint stack and our analyzers, SQLite driver benchmark, watcher backends, WebSocket over the Unix socket from Swift, protocol catalogue + generator with `session.hello` and one subscription end to end, `plumbd` as a LaunchAgent, Go hook latency, cross-compile gate. Plan: `design/plans/M0b-plan.md` |
| M2 | the same 15 tickets redone in Go (the Swift code and tests on branch `swift-core-m2` are the reference), with the `org_id` / `actor_id` columns added to the ledger schema ticket (m2-04). The watcher ticket covers three backends; the volumes ticket covers APFS dataless files, Windows cloud placeholders (OneDrive "recall on data access") and network drives; the registry stores a path plus a platform locator (a security-scoped bookmark on macOS, through cgo) |
| M3–M5 | same scope in Go (markdown, adapters, snapshots, identity, engines I and II) |
| **MP (new, after M5)** | `plumbd` daemon, `plumb.v1` server (sessions, dispatcher, authz through the `Authorizer`, subscriptions, streams, back-pressure), the identity and entitlement interfaces with the hardcoded account (`account.get`, `account.changes`), conformance suite, Swift `PlumbClient` |
| M6 | reader in Swift fed by `documents.render` |
| M7a–c | Mac UI on `PlumbClient` (no GRDB) |
| M8 | CLI (cobra), MCP bridge (official Go SDK), hook, spool, all over `plumb.v1`; `plumb auth` moves to M14, v1 ships the 13 core MCP tools plus `get_agent_instructions`, `check_freshness` and `get_history`, and the SessionStart, PostToolUse, Stop and SessionEnd hooks (PO 2026-11-26) |
| M9 | AI queue in Go; FoundationModels worker in Swift; replay provider for tests; v1 task set per APP_DESIGN §11.4 (doc summaries, change explanations, Ask cited prose, briefing narrative, duplicate and contradiction adjudication, drafted fix prompts); scheduler on power and idle, no budgets (PO 2026-11-26) |
| M10 | **deferred to after v1.0 (PO 2026-11-26)**: companion over LAN wss + mTLS, pairing issues device certificates |
| M11 | **deferred to after v1.0 (PO 2026-11-26)**: Away Access, decided by PO question 3 |
| M12 | keep the cross-compile gate (the core builds for Linux and Windows on every land); running the core tests on Linux and Windows is deferred, and the `plumbd` installers for Linux (systemd user unit) and Windows (logon task) are v2 (PO 2026-11-26; the seams stay) |
| M13 | unchanged |
| M14 | loopback door for IDEs (unchanged intent), now `plumb.v1` |
| **Long-term (not planned)** | hosted: pick the identity system (Ory or similar) and billing (for example Stripe), write the real `Authenticator`, `Authorizer` and `Entitlements`, sign-in screens, many orgs, hosted storage, web UI using the generated TypeScript types |

**iOS in gates (PO 2026-11-26).** The companion (M10) and Away Access (M11) are deferred to after v1.0, and no new iOS work is planned. iOS stops being part of routine gates: per-task land gates and milestone acceptance no longer run iOS tests or simulator UI suites (`make test-ios`, `make ui-ios`). The existing iOS code keeps one cheap compile check in milestone acceptance (a build only) so it does not rot. The protocol, transport and ledger seams the companion needs stay.

Every new milestone gets a §16 acceptance row when this amendment is folded in. Each later milestone keeps its
current tickets' intent; their plans are written just before they run, as now.

## 10. Verify items for M0b (V51–V60)

| Id | Question | Fallback |
|---|---|---|
| V51 | Is `encoding/json/v2` final in the pinned Go release, or still behind `GOEXPERIMENT=jsonv2`? | set the experiment in the Makefile; else `go-json-experiment/json` |
| V52 | Which pure-Go SQLite (`modernc.org/sqlite` or `ncruces/go-sqlite3`) passes FTS5, WAL, ledger `synchronous=FULL` and is within 2× of GRDB on the M2 store benchmarks? | cgo `mattn/go-sqlite3` |
| V53 | Do our FSEvents (cgo), inotify and ReadDirectoryChangesW backends deliver the §10.1 flags (or an equivalent) and replay since the last event id on macOS? | on Linux and Windows a full reconcile replaces replay |
| V54 | Does goldmark give the source ranges the reader and anchors need, and does our slugger match GitHub on the M1 fixtures? | post-pass that computes ranges from the raw bytes |
| V55 | Do go-tree-sitter grammar modules exist for all 6 families with `tags.scm`? | vendor the grammar C sources |
| V56 | Is there an OpenRPC generator for Go, Swift and TypeScript that keeps our `x-` extensions? | our own `plumb-protogen` |
| V57 | Is the Go `plumb-hook` p95 under 30 ms (PostToolUse) and 50 ms (SessionStart) cold? | keep the Swift `plumb-hook` on macOS only |
| V58 | Does `SMAppService.agent(plistName:)` register a bundled Go helper as a LaunchAgent in a Developer ID app, and does it survive Sparkle updates? | the app launches `plumbd` as a login item helper |
| V59 | Does `NWProtocolWebSocket` work over `NWEndpoint.unix(path:)`, and with a client identity over TLS? | a small framing layer over `NWConnection`, or URLSession for TCP and TLS |
| V60 | Can the Mac app advertise `_plumb._tcp` for `plumbd`'s port reliably (for example after a sleep or a network change)? | `plumbd` advertises through a Go mDNS library |

## 12. Architecture seams (approved by the PO 2026-11-24; packs and graph added 2026-11-26)

Binding rules from `design/architecture-seams.md` (the numbers match that file). A seam is an interface with one v1
implementation and a backend-independent contract test; nothing behind a seam is built beyond v1's needs. Every
milestone plan cites the rules that shape it.

**Data and storage**
- **S2 Search is a projection.** `SearchIndex` is separate from the data interfaces; search may lag the data, is never
  joined to it in SQL, and never shares a transaction with it.
- **S3 Rebuildable projections.** Search, vectors and caches are fed only from the change feed (S4) and can be rebuilt
  from git + ledger by replay; each has a `Rebuild(ctx)` path that a test exercises.
- **S4 Transactional outbox.** Every authoritative write appends its change-feed row in the same transaction.
  Subscriptions, projections, notifications and later webhooks read the feed; no "after commit" callbacks.
- **S5 Vector seam.** `VectorIndex`; every vector stores its embedding model id and version; changing models is a
  background projection rebuild.
- **S6 Blob seam.** Large content (rendered PDFs, transcripts, exports, AI payload copies) goes through `BlobStore`,
  keyed by content hash, backed by files in the data directory; rows store only the key.
- **S8 Ids.** Authoritative rows use UUIDv7; derived rows use content hashes (A3); database row ids never appear in
  the protocol.
- **S9 Cursor pagination.** Every list op and store list method takes an opaque cursor and a limit; no offsets, no
  unbounded lists.
- **S10 Bounded work.** Every store method and op has a default and a maximum limit; long work returns a stream or a
  job id.
- **S13 Logical schema versions.** Migrations are forward-only and named; a logical schema version means the same
  thing for every backend.
- **S14 Injected clock everywhere.** Not only engines: all code gets time from a `Clock` in its dependencies (tests use
  `testing/synctest` or a fake clock); storage holds UTC instants with stated units.

**Protocol**
- **S17 Codec-agnostic types.** Generated types use no JSON-only tricks (no raw JSON passthrough fields, no
  string-encoded numbers); the codec is named by the subprotocol (`plumb.v1+json`).
- **S22 Payloads by reference.** A stream id is an opaque handle; a later backend may resolve it to a signed blob URL
  (S6) without changing ops.

**Compute and deployment**
- **S25 One binary, several modes.** `plumbd --mode standalone` in v1; the mode only selects which components start
  (doors, dispatcher, workers), so `server` and `worker` later need no new build.
- **S26 Work queue seam.** Indexing and AI jobs go through `WorkQueue` (in-process, persisted in SQLite); jobs are
  serialisable, idempotent, and carry engine, adapter and model versions.
- **S27 Repository access seam.** The indexer and engines read repositories only through `RepoSource` (v1: local
  worktree via the git CLI); no engine or adapter opens a path.
- **S28 Change detection seam.** Watch backends and reconcile triggers sit behind `ChangeSource`; push webhooks later
  feed the same pipeline.
- **S31 Lanes, not global locks.** Write serialisation is "one lane per repo and one per ledger", owned by the store;
  no process-wide mutex outside it.
- **S32 Layered config.** Defaults < file < environment < flags, validated by one schema, with a reserved (empty in
  v1) org-policy layer.
- **S33 Stable adapter boundary.** `KnowledgeAdapter` is versioned and gets no store, network or clock access; its
  inputs are content and metadata only.

**Security and privacy**
- **S39 Audit stream.** Pairing, revocation, token use, permission denials and repo writes append to an audit stream
  in `activity.sqlite` (exempt from the 90-day retention; kept 1 year in v1).
- **S40 Secrets seam.** `Secrets` interface; v1 backend is the macOS Keychain; nothing else reads or writes secrets.
- **S41 One database opener.** Every database is opened through one function that could apply an encryption key
  later; v1 relies on FileVault.
- **S42 Data classification.** Every stored column is tagged in the schema files with one class: `code`, `doc`,
  `user`, `telemetry`, `secret_prone` or `derived`. A test fails on an untagged column. Retention, export, deletion
  and AI egress rules read the tags.
- **S43 Region field.** The org record carries `region` (v1 constant `local`).
- **S44 One egress policy.** Every decision about sending content off the device goes through one policy function
  (v1 rules: the per-repo on-device-only setting and the provider allowlist).

**AI**
- **S45 Versioned prompts.** Prompt templates carry versions; AI results are keyed by model, prompt version and input
  hash.
- **S47 Usage events.** Every AI call and indexing run records a usage event (principal, org, provider, model,
  tokens, duration) in `activity.sqlite`.

**Clients and operations**
- **S49 Notifications seam.** The daemon emits notification events on the change feed; delivery is a
  `NotificationSink` (v1: the Mac app shows them). The daemon never calls a push service directly.
- **S50 Observability seam.** `log/slog` everywhere, `trace_id` carried from `_meta` through handlers, metrics behind
  a small interface with a no-op v1 backend; OpenTelemetry export later.

**Packs and the knowledge graph (PO 2026-11-26; build neither now, block neither)**
- **S51 Core is just the first pack.** Adapters, engines, rules, finding and knowledge kinds, question sets, lenses and
  capsule sections are registered in catalogues built from a list of contributions; v1 contributes `core`. Nothing
  outside a catalogue switches over a closed list of engine, rule or kind ids.
- **S52 Every contribution names its pack and version.** Each engine, rule, kind and adapter carries `pack` (v1: `core`)
  and a version beside its rule id; a catalogue refuses duplicate ids at construction.
- **S53 Extensible kinds are open strings in derived data.** In `index.sqlite`, new tables keep finding kind, rule id,
  node, edge, knowledge and file kinds as TEXT validated by the Go catalogue, not SQL `CHECK (kind IN …)` lists;
  existing M2/M3 CHECK lists stay until a pack needs them relaxed (forward migration). Ledger rows may keep CHECKs.
- **S54 Clients render unknown kinds generically.** The protocol carries kinds as strings; the Swift clients show an
  unknown finding or knowledge item with a generic presentation (title, state, basis, evidence, rule id, pack).
- **S55 Profiles are data, beside lenses.** Keep lens and trust policy as data (`LensDefinition`); default trust and
  freshness direction live in engine inputs, not constants scattered in rules. A `ProfileDefinition` comes later.
- **S56 One graph model, one traversal seam.** All relationships use one edge model (source kind/id, edge kind, target
  kind/id, basis, rule id, snapshot); neighbours, paths, impact and components go through one `GraphReader` interface
  with a single v1 implementation. Engines write no recursive traversal SQL of their own.
- **S57 Packs are sandboxed and honest.** Pack contributions get the adapter limits (S33): no store or network access,
  deterministic, every output with basis and rule id, and the anti-hiding rule applies.
- **S58 Entitlement seam for packs.** Nothing beyond the catalogue being built from a list (S51); which packs a device
  or organisation may enable comes later from `Entitlements` (S38), not from code.

## 11. PO answers (2026-11-24)

1. Shared truth: judgments are shared per org, with personal state per user (section 6.2).
2. Hosted storage: deferred with the hosted service; the storage boundary (section 4.5) keeps Postgres or another backend open.
3. Away Access (M11): deferred to after v1.0 (PO 2026-11-26); when built, it stays the Apple-only CloudKit mirror for v1; a hosted relay is a long-term option.
4. Hosted repo access: deferred with the hosted service.
