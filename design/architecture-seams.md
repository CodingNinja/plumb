# Architecture seams: 58 things we must not lock ourselves out of

Written 2026-11-24 for the PO, alongside AM1 (`design/amendments/AM1-go-core.md`). Each idea is a **seam**: a boundary
we draw now, cheaply, so a later change (Windows, hosted, Postgres, a search service, Android, billing) is an
implementation swap rather than a rewrite. "Seam" never means building the later thing now.

**Update 2026-11-24:** the PO approved every "Add" item; they are binding rules in AM1 §12 (and §5.3, §5.8 for
16, 18, 19, 21, 48).

Each item says what we do **now**, what it makes possible **later**, and its **status**:
- **AM1:** already in the approved amendment.
- **Add:** cheap now; proposed for AM1 (a few lines of spec, an interface, or a lint rule).
- **Later:** nothing to build now beyond not violating it; written down so nobody does.

---

## A. Data and storage

**1. Storage behind domain interfaces.** Now: `LedgerStore`, `IndexReader`/`IndexWriter`, `CacheStore`,
`ActivityLog` take and return Plumb types; only `internal/store` imports SQL (lint-enforced). Later: Postgres or
another backend is a new package passing the same contract tests. **AM1 §4.5**

**2. Search is its own seam, separate from storage.** Now: `SearchIndex` (FTS5 inside SQLite) is a separate
interface from `IndexReader`, and nothing assumes search and data share a transaction or a database. Later:
Postgres for data plus OpenSearch/Elasticsearch (or Postgres full-text, or Typesense) for search, which is the
usual hosted shape. **AM1 §4.5 (name); Add: "search is a projection, may lag, never joined in SQL"**

**3. Every secondary index is a rebuildable projection.** Now: search, embeddings and caches are fed from the change
feed and can be rebuilt from authoritative data (git + ledger). Later: swap or re-shard a search cluster by
replaying, with no data migration. **Add**

**4. Transactional outbox.** Now: every authoritative write appends its change-feed row in the same transaction.
Subscriptions, search updates, notifications and (later) webhooks all read from that feed, never from "after
commit" callbacks. Later: a second system (search cluster, queue, webhook sender) can never drift from the database.
**Add**

**5. Vector store seam.** Now: `VectorIndex` interface (brute force or SQLite table in v1), with the embedding model
id and version stored on every vector. Later: pgvector, Qdrant or a hosted vector service; re-embedding when the model
changes runs as a background projection rebuild. **Add**

**6. Blob and content store seam.** Now: large content (rendered PDFs, transcripts, exports, AI payload copies) goes
through a `BlobStore` keyed by content hash, backed by files in the data directory; rows hold only the key. Later:
S3, GCS or Azure Blob, and streams can hand out signed URLs instead of piping bytes through the daemon. **Add**

**7. Authoritative versus derived stays sacred.** Now: the A2 split (ledger authoritative; index and cache derived).
Later: moving to a new backend means migrating only the ledger; everything else is rebuilt. **AM1 (unchanged A2)**

**8. Ids that survive merging machines and tenants.** Now: authoritative rows get UUIDv7 (time-sortable, globally
unique) ids; derived rows use content hashes (A3); SQLite rowids never appear in the protocol. Later: merge two
installs, move a repo between orgs, or shard across databases with no id collisions. **Add**

**9. Cursor pagination everywhere.** Now: every list op takes an opaque cursor and a limit; no offset paging, no
"return all". Later: works the same on SQLite, Postgres and key-value stores, and on very large repos. **Add**

**10. Bounded queries.** Now: every store method and protocol op has a default and a maximum limit, and long
operations return a stream or a job id. Later: a hosted tenant cannot take down the database with one request. **Add**

**11. Tenant key on every authoritative row.** Now: `org_id` on ledger rows and repositories. Later: multi-tenant
databases, per-tenant export or deletion, and moving a tenant between regions. **AM1 §6.2**

**12. Portable export format.** Now: the ledger exports and imports as JSON Lines with a schema version (§12 already
plans this for the CLI). Later: it is also the migration path between backends and the way a customer leaves or
moves from local to hosted. **Later (M8), keep it backend-neutral**

**13. Migrations are per backend, forward-only, versioned.** Now: our `migrate` package records named migrations; the
ledger never migrates destructively. Later: each backend has its own migration set with the same logical versions,
so "schema v12" means the same thing everywhere. **AM1 §4.2 + Add "logical version shared across backends"**

**14. Time is explicit.** Now: UTC instants with stated units, an injected clock everywhere (engines already), never
local time in storage. Later: servers in several regions and clients in any time zone agree. **AM1 (A2/§10.0) + Add
"clock injected outside engines too"**

## B. Protocol and API

**15. Versioned protocol with capability negotiation.** Now: `plumb.v1`, minor versions additive, features and ops
listed in `session.welcome`. Later: old Mac apps keep working against a newer hosted server, and the reverse.
**AM1 §5.3, §5.8**

**16. The dispatcher does not care about the transport.** Now: an op handler is a plain Go function called by the
dispatcher; WebSocket, stdio MCP and tests are adapters. Later: an HTTP or gRPC gateway for CI, webhooks and
serverless callers that cannot hold a WebSocket, with no handler changes. **Add (state it; MP builds it)**

**17. Codec-agnostic types.** Now: generated types do not depend on JSON-specific tricks; the subprotocol name carries
the codec (`plumb.v1+json`). Later: CBOR or MessagePack for mobile bandwidth without new types. **AM1 §4.2 (rejected
list) + Add "no codec-specific types"**

**18. One catalogue, every client language.** Now: the generator emits Go, Swift and TypeScript. Later: Kotlin
(Android) and C# (Windows) are new generator targets, not hand-written clients. **AM1 §5.8 + Add "generator has a
target interface"**

**19. Public versus internal ops.** Now: each op carries `x-visibility` (`internal`, `app`, `public`). Later: a public
API or SDK exposes only `public` ops without auditing every handler. **Add**

**20. Idempotent writes and safe retries.** Now: idempotency keys on every write. Later: flaky mobile networks, queue
redelivery and multi-region failover never double-apply. **AM1 §5.4**

**21. Event schemas are versioned like ops.** Now: subscription event kinds are catalogue entries with schemas. Later:
the same events power webhooks, Slack or Jira integrations and audit exports. **AM1 §5.5 + Add "events in the
catalogue with versions"**

**22. Large payloads by reference.** Now: binary stream frames with an id, size and hash. Later: a stream id can be
swapped for a signed blob URL (idea 6) so big files skip the API server. **AM1 §5.2 + idea 6**

**23. Doors are pluggable.** Now: Unix socket, LAN, loopback and hosted doors share one session layer. Later: a relay
door (Away Access without CloudKit, or NAT traversal) is one more door. **AM1 §5.1**

**24. Stable error codes and localisation keys.** Now: `plumb_code` and `message_key`, never English in the protocol.
Later: every client localises on its own; support tooling can match on codes. **AM1 §5.4**

## C. Compute, processes and deployment

**25. One binary, several modes.** Now: `plumbd` reads its role from config (`standalone` in v1). Later: `server`
(API only), `worker` (indexing and AI jobs) and `standalone` from the same build; hosted scales API and workers
separately. **Add**

**26. Work queue seam.** Now: indexing and AI jobs go through a `WorkQueue` interface (in-process, persisted in
SQLite). Jobs are serialisable, idempotent and carry engine and adapter versions. Later: NATS, SQS or Redis, with
workers on other machines. **Add (AI queue is AM1 §5.7; generalise)**

**27. Repository access seam.** Now: engines and the indexer read through a `RepoSource` (local worktree via the git
CLI); no engine opens a path. Later: hosted mirrors, uploaded bundles, or a provider API, without engine changes.
**Add**

**28. Change detection seam.** Now: `ChangeSource` wraps the file watcher and reconcile triggers. Later: push webhooks
from GitHub or GitLab drive the same pipeline on a server with no file system to watch. **Add (watch backends are
AM1 §4.2)**

**29. Pure engines run anywhere.** Now: engines are pure functions of their inputs (rule 1), lint-enforced. Later:
the same engine code runs in a worker fleet, a serverless function, or compiled to WebAssembly in a browser. **AM1
§4.4**

**30. Version everything that derives.** Now: engine, adapter, rule and model versions are part of every cache key
(A3). Later: a fleet with mixed versions mid-deploy stays correct, and an upgrade invalidates exactly what changed.
**AM1 (A3)**

**31. Serialisation by lane, not by global lock.** Now: the single writer is expressed as "one lane per repo and per
ledger", never a process-wide mutex outside the store. Later: hosted partitions lanes across processes or relies on
database transactions without a redesign. **Add**

**32. Layered configuration with one schema.** Now: defaults < file < environment < flags, validated by one schema,
with a reserved "org policy" layer. Later: an admin-pushed policy for a whole org is one more layer. **Add**

**33. Adapter and plugin boundary.** Now: `KnowledgeAdapter` is a stable, versioned interface with no access to
the store or network. Later: third-party adapters, possibly as sandboxed WebAssembly plugins (wazero), without
trusting their code. **Add (interface stability); Later (plugins)**

**34. Platform code isolated per OS.** Now: `_darwin.go`, `_linux.go`, `_windows.go` behind interfaces; the
cross-compile gate runs on every land. Later: Windows and Linux builds are packaging work, not porting work.
**AM1 §3, §4.4**

**35. Update and distribution channel seam.** Now: the daemon and app agree on versions in the handshake; Sparkle
for the Mac. Later: MSIX or winget on Windows, container tags hosted, and staged rollouts, without protocol changes.
**AM1 §3 + Later**

## D. Identity, security and privacy

**36. A principal on every call.** Now: every op runs with a `Principal` in its context, including local calls.
Later: per-user audit, quotas and billing have the data already. **AM1 §6.1**

**37. Authorisation as relationship checks.** Now: `Authorizer.Check(principal, permission, object)`; never
`if user.isAdmin` in a handler. Later: Ory Keto, OpenFGA or SpiceDB plug in. **AM1 §6.1, §6.3**

**38. Entitlements, not flags.** Now: features and limits come from `Entitlements` (hardcoded "unlimited"). Later:
plans, trials and seat limits are a new implementation. **AM1 §6.1**

**39. Audit log from day one.** Now: security-relevant events (pairing, revocation, token use, permission denials,
repo writes) go to an append-only audit stream in `activity.sqlite`. Later: enterprise audit export and SIEM feeds.
**Add**

**40. Secrets manager seam.** Now: a `Secrets` interface backed by the macOS Keychain. Later: Windows Credential
Manager, libsecret on Linux, and KMS or Vault hosted. **Add**

**41. Encryption at rest seam.** Now: rely on FileVault for local files, but open databases through one function that
could apply a key. Later: SQLCipher locally or per-tenant envelope keys hosted, without touching callers. **Add**

**42. Data classification tags.** Now: every stored field is tagged in the schema as code content, doc content, user
data, telemetry or secret-prone. Later: retention, export, "delete this user" (GDPR), AI egress rules and hosted
data-residency rules are driven by the tags instead of hand audits. **Add**

**43. Region field per tenant.** Now: a constant `region: local` next to `org_id` in the org record. Later: EU and US
hosting without a schema change. **Add (one field)**

**44. AI egress policy is central.** Now: the per-repo "on-device only" rule lives in one policy function the AI
queue calls. Later: org-wide policies (approved providers, redaction, no-code-to-cloud) are rules in the same place.
**AM1 §5.7 + Add "one policy function"**

## E. AI

**45. Provider-agnostic models with versioned prompts.** Now: the router and provider interface (§11) plus prompt
templates with versions, and results keyed by model, prompt and input hash. Later: swap providers, run evals and
roll back a prompt safely. **Spec §11 + Add "prompt versions in the key"**

**46. Bring your own model.** Now: one provider type speaks the OpenAI-compatible chat API (covers Ollama, LM Studio,
vLLM and most gateways) behind the same interface as Apple FoundationModels. Later: enterprises point Plumb at their
own models. **Later (M9), keep the interface generic**

**47. Usage metering events.** Now: every AI call and every indexing run records a usage event (principal, org,
provider, tokens, duration) in `activity.sqlite`. Later: usage-based billing, quotas and cost dashboards have
history. **Add**

## F. Clients and experience

**48. Clients declare capabilities.** Now: `session.hello` lists what the client can do (open a file in an editor,
show a native notification, render Mermaid). The server never assumes a shared file system. Later: browsers, phones
and Windows apps get only the actions they can perform. **AM1 §3 + Add "client capabilities in hello"**

**49. Notifications seam.** Now: a `NotificationSink` interface (macOS notifications from the app; the daemon emits
events, never calls APNs itself). Later: APNs, FCM, WNS, email and Slack are sinks fed from the change feed.
**Add**

**50. Observability seam.** Now: `log/slog` everywhere, `trace_id` propagated in `_meta`, metrics behind a small
interface, all local-only. Later: OpenTelemetry export to any backend for hosted operations, with no code changes in
handlers. **AM1 §4.1, §5.4 + Add "metrics interface, OTel later"**

---

## G. Packs and the knowledge graph (PO, 2026-11-26)

The PO: profiles and **packs** (installable bundles sold later: ecosystem packs such as Ruby or Go, project-type
packs such as Greenfield, Legacy or Reverse engineering, and organisation packs) and a **knowledge graph layer** must
be easy to add later. Build neither now; build nothing that blocks them. Background: design/ideas.profiles-packs-graph.md.
These are binding now for every milestone (lessons.md rule 14).

**51. Core is just the first pack.** Now: adapters, engines and rules, finding and knowledge kinds, question sets,
lenses and capsule sections are registered in catalogues (registries) built from a list of contributions, and v1
contributes one, `core`. Nothing outside a catalogue switches over a closed list of engine, rule or kind ids.
Later: installing a pack adds contributions; no core code changes. **Add**

**52. Every contribution names its pack and version.** Now: each engine, rule, kind and adapter carries
`pack` (v1: `core`) and a version, alongside its existing rule id; a catalogue refuses duplicate ids at
construction. Derived rows already carry basis and rule id; the rule id resolves to its pack through the catalogue.
Later: uninstalling a pack drops its derived rows (derived data is disposable), and findings say which pack produced
them. **Add**

**53. Extensible kinds are open strings in derived data.** Now: in `index.sqlite` (derived, disposable) the kinds
packs will extend (finding kind, rule id, node kind, edge kind, knowledge kind, file kind) are TEXT validated by the
Go catalogue, not SQL `CHECK (kind IN …)` lists. User-authored ledger rows may keep CHECK lists. Later: a pack adds a
kind without a migration. Existing M2/M3 tables still have CHECK lists (e.g. `file_kind`, evidence `kind`);
because index.sqlite is disposable and rebuilt from git, relaxing them when the first pack lands is a cheap
forward migration, so they are left as they are. New tables from M4 on follow this rule. **Add**

**54. Clients render unknown kinds generically.** Now: the Swift clients show any finding or knowledge item they do
not specifically know with a generic presentation (title, state, basis, evidence, rule id, pack), and the protocol
carries kinds as strings. Later: a pack's items appear in Today, Findings and Search with no app update; a pack may
ship optional presentation hints as data. **Add**

**55. Profiles are data, beside lenses.** Now: nothing beyond keeping lens and trust policy as data (`LensDefinition`)
and not hard-coding "docs describe code" assumptions where a policy value would do (default trust and freshness
direction live in engine inputs, not constants scattered in rules). Later: a `ProfileDefinition` (default trust,
freshness direction, kinds, question sets, Today emphasis) per repo, detected then confirmed. **Later**

**56. One graph model, one traversal seam.** Now: relationships go through one generic edge model (source kind/id,
edge kind, target kind/id, basis, rule id, snapshot), and traversals (neighbours, paths, impact, components) go
through one `GraphReader` interface with a single v1 implementation over SQLite plus in-memory code. Engines do not
hand-write their own recursive traversal SQL. Later: path explanations, graph algorithms (centrality, communities),
graph-guided Ask, an embedded graph engine (e.g. a GraphQLite spike, which needs cgo or another driver) or a
server graph database for an organisation tier are new implementations of the same interface. **Add**

**57. Packs are sandboxed and honest.** Now: pack contributions get the same limits as adapters (seam 33): no store
or network access, deterministic, every output with basis and rule id, and the anti-hiding rule applies to them.
Later: third-party and customer-authored packs, possibly WebAssembly. **Later**

**58. Entitlement seam for packs.** Now: nothing beyond the catalogue being built from a list (seam 51). Later: which
packs a device or organisation may enable comes from `Entitlements` (seam 38), not from code. **Later**

**59. What is installed is readable over the protocol (rules.catalog, 2026-11-27).** Now: `rules.catalog` returns
packs, each with its rules (plain label and description, default severity, basis, category), built from the same
registry the findings engine reads (`derive.FindingRules`), so there is no second list. Packs and ids are open
strings; the Settings "Checks" pane shows whatever packs arrive (list of packs on the left, rules on the right) and
renders an unknown pack like any other. A finding's `rule_id` and `rule_version` find its entry. Later: a pack ships
its own title and summary as data (today a small table in `service/rules`), the method gains a pack version and an
enabled flag when per-pack switches exist (seam 58), and a rule's on/off state comes from a suppression/policy
layer, not from the catalogue. The method is additive to plumb.v1 (a client that does not call it is unaffected).
**Add**

**60. A check can be turned off with a setting, not a new op (checks.off, 2026-11-28).** Now: the service setting
`checks.off` (a string list of rule names without version, for example `integrity.broken_link`) is written with
`settings.update` and read with `settings.get`; no suppression-writing op exists. The findings service reads it when it
builds its view (`service/findings/checksoff.go`) and leaves findings of an off check out of `findings.list` and its
counts (by id they show as suppressed); the engines still run, so turning a check back on needs no re-index. The
rule is: **users decide; packs never may.** The user's own `checks.off` choice hides a check's findings whatever their
severity (it might not be serious to them, and Plumb does not overrule that), so every switch in Settings > Checks works
and there is no confirmation. The anti-hiding rule (Critical and High findings are never left out) still binds packs,
defaults and automatic filters: nothing but the person's explicit choice may take a finding out of sight. `rules.IsOff`
is the one test of that choice. The demo host
applies the same rule. `service/rules.ChecksOff` is the one reader of the setting, and every count that must agree with
the Findings list uses it with `rules.IsOff`: the Findings and Today counts, the sidebar Agents badge
(`counts.agent_context`, filled by the findings counter) and the Systems open-findings counts. Systems counts what the Findings list counts (every severity, the same open definition, so a click from "N open
findings" lands on N) and keeps its snapshot table in a cache, so it applies the switch per request on top of the
cached facts and never stores it in them. The demo's Systems read the demo's findings the same way. A pack's own switch (seam 58) and organisation policy (the policy layer already locks the
setting) use the same key. Later: per-repository off lists (a repo-scope key of the same name), and the setting taking
`rule@version` when a rule's versions need separate switches. **Add**

## Summary

| Status | Items |
|---|---|
| Covered by AM1 or the existing spec (13) | 1, 7, 11, 15, 20, 23, 24, 29, 30, 34, 36, 37, 38 |
| Need adding, wholly or in part (34) | 2, 3, 4, 5, 6, 8, 9, 10, 13, 14, 16, 17, 18, 19, 21, 22, 25, 26, 27, 28, 31, 32, 33, 39, 40, 41, 42, 43, 44, 45, 47, 48, 49, 50 |
| Later only, nothing to build now (3) | 12, 35, 46 |

Most "Add" items are a named interface with one v1 implementation and a contract test, which is the same pattern as
storage (idea 1). Timing: 16, 18, 19, 21 and 48 shape the protocol catalogue, which M0b task m0b-05 builds next; 3, 4, 8, 9, 10, 31
and 42 shape the Go M2 store tickets. Both groups should be in AM1 before those tasks start.
