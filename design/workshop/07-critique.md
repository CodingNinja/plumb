# 07 · Critique Panel: review of `APP_DESIGN.md` (Plumb)

**Panel (one head):** a staff engineer who has watched ambitious Mac apps die, an ex-Apple App Review lead, a security engineer, and an Apple Design Award juror.
**Date:** 2026-11-13
**Inputs read in full:** `APP_DESIGN.md` (4,971 lines), `design.md`, `ai.md.md`, `ideas.md`, `ideas.more.md`, `ideas.more2.md`, `ideas.more3.md`, `ideas.refusals.md`, `ideas.transcripts.md`, `ideas.router.md`, `ideas.views.md`, `example.bad.replies.md`. Workshop notes `01`–`06` skimmed for dropped ideas.
**Verification:** checked against the Claude API reference (cached 2026-11-03) and web searches on Foundation Models, CloudKit and audit tokens. Results are in §3.

---

## 0. Verdict

**Grade: B+.** This is the most thorough product design I've reviewed for a Mac developer tool. It has real formulas, a complete SQL schema, honest bases, calm notifications, a principled AI boundary and testable invariants. The visual system meets Apple Design Award standards on paper.

It is **not yet safe to hand to an autonomous coding agent**, for four reasons:

1. **Two source files were never synthesised.** `ideas.transcripts.md` (the Transcript Reviewer) and `ideas.router.md` (the AI Router) don't appear in the "Sources synthesised" header or anywhere else. The v1 items in `ideas.refusals.md` §12–13 were also dropped: refusal *basis* classification, premise extraction, refutation tombstones, and epistemic-vocabulary detection.
2. **Three structural flaws would be built wrong, silently:**
   - (a) P1 claims the index is a pure function of the repo plus git. In fact it reads the ledger and the wall clock throughout.
   - (b) The derivation order in S6 is circular: lifecycle needs freshness, and freshness needs lifecycle.
   - (c) `doc_uid` is derived from the origin commit. That changes under rebase and squash merge, which are the standard agent-branch workflow, so judgments get orphaned exactly for the target persona.
3. **v1 is two products.** It has about 60 Must rows, 14 milestones, an E2E-encrypted CloudKit relay with per-device HPKE grants, a REST API, a CI checker, 15 tree-sitter grammars, four lenses' worth of architecture, a Map, a Refusal Report and a Quality Report. An agent will run out of runway around M9 and ship nothing.
4. **Several build-blocking gotchas would stop an agent on day one.** Ad-hoc signing (`CODE_SIGN_IDENTITY=-`) with restricted entitlements won't launch. The CI snippet uses a `macos-15` runner for an app whose minimum OS is 26. A partial clone triggers network fetches from `git cat-file`.

Fix the 6 critical and ~20 major items below and this becomes an A design.

---

## 1. Top 12 fixes, in priority order

| # | Fix | Section |
|---|---|---|
| 1 | Synthesise `ideas.transcripts.md`, `ideas.router.md` and the v1 parts of `ideas.refusals.md` §12–13 (tombstones, refusal basis, premise claims, epistemic vocabulary). Add them to the sources header. | §0, §3, §4.5.11, §9.4, §12 |
| 2 | Split derivation into **L1 (pure: repo + git + versions)** and **L2 (effective: L1 + ledger snapshot + frozen `as_of` clock)**. Make the rebuild invariant test both layers with an injected clock and ledger seed. | P1, §8.6, §9, §10, §15.3 |
| 3 | Publish an explicit, acyclic **engine DAG** (reads and writes per engine). Split lifecycle into `lifecycle_base` and `lifecycle_final`. | §8.6 S6, §10.6, §10.7 |
| 4 | Replace commit-anchored `doc_uid` re-attachment with a **multi-key re-attachment algorithm** that survives rebase, squash merge, unshallow and filter-repo. Add entropy scenarios for each. | §8.1 A4, §9.1.1, D-ID |
| 5 | Cut v1 to a defensible critical path (see the table in §6). Move the HTTP API, encrypted push alerts, the Map, Quality Report PDF and 9 of the 15 grammars to v1.1. | §3, §16 |
| 6 | Authenticate **Away Access commands per device** (signed with the device key), not only encrypted with the shared repo key. Use keyed-hash record names. | §7.4, §7.5 |
| 7 | Make companion triage **unable to change authority**, matching D-COMP. Define what `V` means without a lockfile. | §4.11.1, §6.2, §9.4 `doc_overrides` |
| 8 | Ship a **tiny `plumb-hook` executable** with no NIO, GRDB, tree-sitter or MCP. A single fat Mach-O won't hit 50 ms p95 when it's spawned on every Read and Bash. | §8.3, §12.7, §14 |
| 9 | Fix the build: a Debug entitlements file without restricted entitlements (CloudKit, aps, keychain groups), a CLI with no entitlements, a `macos-26` CI runner and a separate CLI tarball, and `GIT_NO_LAZY_FETCH=1` plus promisor detection. | §8.7, §8.8, §10.2, §12.5 |
| 10 | Use `LOCAL_PEERTOKEN` audit tokens instead of `LOCAL_PEERPID`. Require in-app confirmation to mint `verify`/`annotate` tokens. Store non-human annotations as `attested`. | §8.3, §12.3, §13.2 |
| 11 | Move high-volume agent telemetry out of the forever-ledger into `activity.sqlite`, with 90-day retention and no backup. Pass pasted refusals through the secret scanner before storing. | §9.4 |
| 12 | Fix the schema contradictions: decisions and ideas can't be `judged`; the per-branch ADR key collides; the suppression view over-suppresses. | §9.2, §9.4 |

---

## 2. Issues by section

Severity: **Critical** = an agent builds the wrong thing or the product breaks a stated principle. **Major** = shipping risk, a security gap, a contradiction or a blocked build. **Minor** = polish or consistency.

### 2.1 Synthesis completeness

**[Critical] Two whole idea files are missing.** The header (line 9) lists nine sources and omits `ideas.transcripts.md` and `ideas.router.md`. Both define v1 scope:
- Transcripts v1: import a Claude Code session file, build a context ledger with revision-at-session-time, select a sentence to get a belief trace, classify the fault, and produce a correction plan with doc diffs, a tombstone and a belief test.
- Router v1: a single router, Fast/Balanced/Deep tiers, a per-repo "on-device only" rule, fallback/queue, an activity log, and provenance labels.

Fix:
- **Router:** Promote the internal `IntelligenceRouter` (§11.1) to the user-facing concept from `ideas.router.md`. Tasks declare a tier rather than a provider (`TaskTier` already exists, so rename it to `.fast/.balanced/.deep`). Add a per-repo `onDeviceOnly` rule (true for Confidential repos and the v1 default). The activity log already exists in Settings › Intelligence; label it "Router activity". Every result records its route. This costs almost nothing and makes the v1.x hosted provider a drop-in.
- **Transcripts:** Add §4.5.22 "Session review" as **Should**, with a slim v1 (see 2.1b).

**[Critical] The v1 scope in `ideas.refusals.md` §12–13 was dropped.** That file's v1 tables require:
- refusal basis classification (directive, premise, policy, harness, session or unsourced);
- premise extraction shown in the report;
- user-recorded corrections and **refutation tombstones**, exposed to agents through MCP search and get results;
- hedge-restoring diffs;
- detection of the repo's own epistemic vocabulary (`READ`/`INFERRED`);
- `example.bad.replies.md` turned into a fixture and an eval case.

The design has none of these. `refusal_reports.root_cause` lacks `premise`, there is no `basis` column and no tombstone table, and `grep REFUTED|epistemic|tombstone` finds nothing relevant. Only the `certaintyEscalation` scenario survives.

Fix:
- `ledger.refutations(id, repo_id, subject_text, predicate_text, object_text, pattern_key, reason, actor, at, source_claim_key?)`, where `pattern_key` = sha256 of the normalised (subject, predicate, object), so re-derivations match regardless of wording.
- `refusal_reports.basis TEXT CHECK (basis IN ('directive','premise','policy','harness','session','unsourced'))` and `premise_text`.
- `get_context` gains a **"Known non-facts"** section at priority 2.5, placed after Source of truth and before Constraints. `search` and `get_document` attach `refuted: {reason, at}` to matching claims.
- `claims.assertion` gains a mapping from a detected repo vocabulary. Use a deterministic lexicon scan for tokens such as `READ|MEASURED|INFERRED|PROXY|OWNER-STATED|HYPOTHESIS|UNKNOWN` used as labels at a sentence start or in a bracket; at ≥ 5 occurrences in ≥ 2 docs, adopt them as an assertion overlay. This is cheap and deterministic.
- Add an entropy scenario `premiseRefusal` built from `example.bad.replies.md`, using the expected outputs listed in `ideas.refusals.md` §12–13.

**[Major] The Transcript Reviewer is cheaper than it looks, and the design already pays half the cost.** The PostToolUse `Read` hook already records which docs a hooked session read, which is most of a *context ledger*. Recommended slim v1 (Should):
- import a Claude Code JSONL transcript through a versioned, tolerant adapter, and verify the format at build time;
- reconstruct the turns and tool calls deterministically;
- for a selected sentence, quote- and paraphrase-match against the spans the agent read;
- resolve each read to the revision at session time (`git rev-list -1 --before=<turn time>`);
- flag "relevant but never read" (FTS over the subjects of the selected sentence);
- produce a correction plan of copy-only diffs plus a tombstone.

Leave Context X-ray, cross-session patterns and replay for later. The new tables reuse `agent_sessions`/`agent_events`: add `transcripts`, `transcript_events` and `decisions_flagged`. Store them in `activity.sqlite` (see 2.6).

**[Minor] The "Plan lens on iPhone" insight was lost.** `ideas.views.md` calls the PM-on-a-phone weekly digest "the single best companion use case". The design defers the Plan lens to v1.1 and gives the companion only the daily digest. Fix: add a deterministic **"This week in knowledge"** card to the companion Today: decisions recorded, plans completed, ideas deferred and docs superseded, from the same template engine as the headline. It needs no lens machinery.

### 2.2 Principles vs. mechanics (P1 purity, engine order)

**[Critical] P1 is false as specified.** §1 says everything in `index.sqlite` is "a pure function of (repository files, git history, adapter versions, rule versions)". But index-resident derivations read the ledger and the clock in many places:

| Index value | Hidden input |
|---|---|
| Freshness baseline `b` (§10.6) | `ledger.verifications` |
| Freshness `Exempt` for intentional or historical states | `ledger.finding_states` |
| `authority` pins, lifecycle user override (§10.7) | `ledger.doc_overrides` |
| Subsystems after overrides (§10.10) | `ledger.subsystem_overrides` |
| Agent attribution rule (1) "ledger session whose window contains the commit" (§10.2) | `ledger.agent_sessions` |
| `is_session_artifact`, `documents.created_by_agent` | ledger sessions |
| `attention_items` kinds `proposal:`, `flag:`, `session:` | `ledger.proposals`, `attention_marks` |
| `lifecycle = draft` ("< 7 days ago"), Abandoned ("> 90 days"), P_age, decay, quiet start | wall clock |
| `snapshot_files.is_ignored_untracked` | this disk's untracked files |

The rebuild-twice test (§15.3 #1) "excludes timestamps" but not clock-*dependent classifications*. A rebuild a day later can flip a doc from `draft` to `active` and fail byte-identity. Deleting the ledger also changes the index. The "derived and rebuildable" promise holds only if the inputs are named.

Fix (one paragraph in §1 and one in §10):
- **L1** = pure function of (repo, git, versions), cacheable per content OID and snapshot. It covers links, sections, claims, symbols, raw duplicates, raw intent, `lifecycle_base`, and raw drift per dependency since every candidate baseline.
- **L2** = f(L1, ledger snapshot hash, `as_of`). It covers the effective baseline, freshness, validity, authority, labels, findings' effective state, attention and capsules. Store `meta.as_of` and `meta.ledger_hash` per engine run.
- The invariant becomes: same (repo, git, versions, ledger_hash, as_of) gives byte-identical L1 + L2.
- Ledger-derived attribution is stored as an L2 overlay, so L1 never changes when the ledger does.
- This also makes "Time Machine as-of" trivial: L2 with an old `as_of` and a ledger filtered to judgments before that date.

**[Critical] The engine order in S6 is cyclic.**
- §8.6 lists `intent → lifecycle → claims/evidence → subsystems → authority → freshness/validity`.
- But lifecycle precedence (§10.7) includes "`needs_review` if freshness band = stale or validity ∈ {evidence_broken, drifted}", so lifecycle needs freshness.
- Freshness `Exempt` needs lifecycle (`superseded`, `archived`), and `P_related` needs "linked doc became superseded" (lifecycle again).
- Authority needs freshness (`+(freshness−50)/10`) and validity.
- Labels need authority and lifecycle.

An agent will either loop to a fixpoint (nondeterministic order across dirty sets) or pick an order arbitrarily. Fix: publish this DAG and enforce it in `EngineRunner` with an assertion on read-before-write:

```
links → dups → intent → stance → lifecycle_base (frontmatter, explicit SUPERSEDES, archive paths, plan completion, stance)
      → claims/evidence → subsystems → validity → freshness (Exempt + P_related read lifecycle_base only)
      → authority (reads freshness, validity, lifecycle_base) → topic clusters → authority_label
      → lifecycle_final (= lifecycle_base + needs_review/draft) → findings → attention → health → capsules
```

**[Minor] Thresholds and mocks contradict the formulas.**
- §4.12 category ① uses "authority rank 1, A ≥ 70". §10.7 defines Source of truth as A ≥ 60 with a gap ≥ 15. Use one constant: `Rules.sourceOfTruthMinA`.
- The §5.7.4 popover shows "Validity ✓ verified" next to "1 referenced symbol no longer exists". Per §10.6, any missing direct dependency means `evidence_broken`. Fix the mock, because agents copy mocks.

### 2.3 Identity and the data model

**[Critical] `doc_uid = sha256(origin_commit_oid + origin_path)` isn't stable for agent workflows.**
- A doc created on `agent/ledger` has origin commit X. After a **squash merge** or **rebase** (the GitHub default for agent PRs), main has a different origin commit Y, so a different `doc_uid`.
- Every judgment, verification and override made while the doc lived on the branch, or on main before a history rewrite, is orphaned.
- The same happens on `git fetch --unshallow`: the origin was the shallow boundary and becomes the true root. It also happens under `filter-repo`, and when two branches add the same path independently.
- `doc_aliases.reason` only covers `provisional_committed` and user merges or splits.

Fix:
- Keep `doc_uid` for rebuild stability on the default branch's first-parent history. Treat docs that exist only on non-default snapshots as provisional `b_` ids.
- Every ledger row that targets a doc also stores **anchors**: `(path, content_oid, normalized_sha256, minhash_sig[16])`.
- On index build, run a deterministic **re-attachment pass**: an unmatched ledger `doc_id` attaches to the live doc with an equal `normalized_sha256`, else the same path with MinHash J ≥ 0.8, else lineage. Write a `doc_aliases` row with reason `squash_merge|rebase|unshallow|history_rewrite`.
- Show re-attached judgments with a small "re-attached after history rewrite" note in Why?.
- Add entropy scenarios `squashMergeAgentBranch`, `rebaseAgentBranch` and `shallowThenUnshallow`, with expectations that all 20 seeded judgments survive.

**[Major] Decisions and ideas can't exist in two branch versions.** `decisions UNIQUE (repo_id, key)` with `key = adr:0007`. If ADR-0007 is edited on a branch, the branch's version and main's version collide, and "visibility per snapshot via content" can't hold two rows. Fix: `UNIQUE (repo_id, key, source_content_id)`, plus a view `decisions_visible(snapshot_id, …)` that joins `snapshot_documents`. Do the same for `ideas`.

**[Major] The schema contradicts the text on `judged`.** §10.10 says "`register_decision` (attested; status as submitted until accepted in review → judged)", but `decisions.basis` and `ideas.basis` allow only `observed|inferred|hypothesis|attested`. Fix: accepted agent registrations live in `ledger.accepted_registrations` (a ledger fact) and surface through the L2 view with basis `judged`. Don't write `judged` into the derived index.

**[Major] The suppression view over-suppresses.** `findings_effective` contains `AND (x.doc_id = f.subject_id OR x.path_glob IS NOT NULL OR x.intent IS NOT NULL)`. Any glob or intent rule therefore suppresses every finding of that rule in the repo, even though the comment says "matched in Swift". An agent will implement the SQL literally. Fix: L2 materialises `suppression_matches(snapshot_id, fingerprint, suppression_id)` computed in Swift, and the view joins on it. Test: a `docs/notes/**` orphan rule doesn't suppress the orphan finding on `docs/arch/x.md`.

**[Major] `doc_overrides.actor_kind` allows `companion`.** `doc_overrides.actor_kind IN ('human','companion')` permits companion devices to pin authority, which D-COMP forbids. `finding_states.actor_kind` includes `agent`, which P12 implies shouldn't produce effective states. Fix: `doc_overrides` gets `human` only. Agent finding-state writes (an HTTP `annotate` token held by an agent) are stored as `attested` and never become effective until a human promotes them.

**[Minor]**
- `change_feed` isn't `STRICT`.
- `code_symbols` identity `"<path>::<qualified_name>"` collides on overloads (Swift and C++). Add `#<signature_hash[0..8]>`.
- The `min(tier, e.tier)` in `impact()` needs a declared `Comparable` order (`direct < structural < semantic` = "weakest wins"). State it.

### 2.4 Feasibility and API check (verified, or to verify)

See §3 for the full table. Items that need design changes:

**[Major] `CODE_SIGN_IDENTITY=-` with restricted entitlements won't launch** (§8.8). The Mac app carries `icloud-container-identifiers`, `aps-environment` and `keychain-access-groups`. Ad-hoc signed builds with restricted entitlements are killed at launch by AMFI because there is no provisioning profile. The agent's first `xcodebuild … build test` succeeds and the UI tests then crash. Fix: `Plumb-Debug.entitlements` has no restricted entitlements, and `FeatureFlags.cloudMirror` is off when the entitlement is absent (checked at runtime with `SecTaskCopyValueForEntitlement`, falling back to a compile flag). Release builds use the Developer ID profile. Document `DEVELOPMENT_TEAM` in `Signing.local.xcconfig`.

**[Major] The CLI binary must carry no entitlements or profile.** An embedded standalone Mach-O can't carry a provisioning profile, so any restricted entitlement on `plumb` kills it. State that `plumb` is entitlement-free and never touches the Keychain group. It doesn't need to, because tokens are hashed in the ledger.

**[Major] The CI snippet can't run** (§12.5). `runs-on: macos-15` with `brew install --cask plumb` installs an app with `LSMinimumSystemVersion 26.0`, and the CLI inherits macOS 26. Pulling a whole GUI cask (with Sparkle) into CI is also heavy. Fix: use `runs-on: macos-26` (verify the image label), and publish a separate notarized `plumb-cli-<ver>-arm64.tar.gz` plus a Homebrew **formula** (not a cask) for CI. Keep the cask for humans.

**[Major] Partial clones break "never fetch" and zero egress** (§10.2, P5). In a `--filter=blob:none` clone (common for big monorepos), `git cat-file --batch-command contents <oid>` for a missing blob **lazily fetches from the promisor remote**, which is a network operation. Fix: set `GIT_NO_LAZY_FETCH=1` (git ≥ 2.44; verify) in the invocation contract, and detect `extensions.partialClone` / `remote.*.promisor`. Treat missing blobs as "not available locally (partial clone)", never fetched, and show that state in History. Add a privacy invariant test against a partial-clone fixture.

**[Major] FSMonitor and the `.git` invariant.** With a user's `core.fsmonitor=true` (the builtin daemon), `git status` can start `fsmonitor--daemon`, which writes cookie files under `.git/`. That fails the §15.3 #3 "recursive hash of `.git` incl. mtimes unchanged" test on developer machines, and it is a writing side effect inside `.git`. Fix: pass `-c core.fsmonitor=false` in fast reconcile unless the daemon is already running (`git fsmonitor--daemon status`). Scope the invariant to "Plumb's processes never create, modify or delete files in `.git` except via an already-running user fsmonitor daemon". Test with fsmonitor off.

**[Major] Hook latency with one fat binary** (§8.3). `plumb` is the CLI, MCP server and hook in one Mach-O linking GRDB, SwiftNIO/Hummingbird, the OpenAPI runtime, the MCP SDK and 15 statically linked tree-sitter grammars. dyld load plus Swift metadata and static init for that set routinely exceeds the 50 ms p95 budget. The PostToolUse matcher `Write|Edit|MultiEdit|NotebookEdit|Read|Bash` spawns it on **every** read and shell call, which means hundreds per session and visible agent slowdown. Fix:
- A separate `plumb-hook` target that links only `PlumbCore`-lite plus Foundation and POSIX. It parses stdin, appends a spool line or writes one UDS request, and exits. SessionStart reads a **pre-rendered briefing file** (`run/briefing/<repo>.txt`, written by the app on every publish), not the DB.
- Measure in M0 with a spike gate: p95 < 30 ms cold on the M2 floor.
- Drop `Bash` from the default matcher. Its stored value is only a hash plus a class; make it optional.

**[Major] MCP repo resolution with user-scoped servers.** `claude mcp add --scope user` and `~/.cursor/mcp.json` create *one* global server definition. Resolution via process cwd is reliable only if the client spawns the server in the workspace. Claude Code launches stdio servers from the session's cwd; Cursor's cwd for global servers is not guaranteed (verify; Cursor supports `${workspaceFolder}` interpolation in `mcp.json`, verify). A long-lived server also misses `cd` into another worktree. Fix:
- resolution order: MCP `roots/list` when the client supports roots; then an explicit `--repo`/`${workspaceFolder}` arg in the Cursor snippet; then cwd;
- **every tool accepts an optional `path`** that re-resolves per call;
- the envelope already echoes the resolved repo, so add `resolution: "roots"|"arg"|"cwd"|"path"` so agents can tell.

**[Minor] Foundation Models numbers are out of date.**
- §11.2 says "Apple documents 4,096 tokens". Apple's 26.4+ reference reads `contextSize` from the model, and WWDC26 session 241 shows 8,192 on the newer model. Reports also say `contextSize` and `tokenCount(for:)` are `@backDeployed`, so `tokenCount` may work below 26.4 (verify). The design already says to read `contextSize` at runtime, which is good. Change the prose to "≥ 4,096; read at runtime", and keep the budget fractions.
- `LanguageModelError` on 27.0: macOS/iOS 27 shipped in Sept 2026, so check the real SDK rather than guessing.

**[Minor] The Xcode and SDK timeline needs a decision.** The PO fixed targets at Xcode 26 and SDK 26, but by Nov 2026 Xcode 27 and SDK 27 are current. App Store Connect will require the newer SDK for iOS uploads (historically from April of the following year). Fix: deployment target 26.0, built with the current Xcode, and gate new APIs with `#available`. Record this as a PO-acknowledged decision.

**[Minor] Anthropic hosted-provider details are verified (v1.x).**
- These match the current API reference: model IDs `claude-haiku-5-5`, `claude-sonnet-5-5`, `claude-opus-5-5`; `anthropic-version: 2026-10-21` rejecting `temperature`, `top_p` and `top_k`; `thinking: disabled` returns 400 on Opus and Sonnet 5.5; forced `tool_choice` returns 400; effort defaults to `medium` on Opus and Haiku 5.5; `server-side-fallback-2026-07-01` with `fallbacks: "default"`; `eager_input_streaming` on streamed client tools; and no server-side fallback for Haiku 5.5.
- Effort `low` for bulk and `medium` for general is fine. Re-check when implementing, because the hosted provider is v1.x.

### 2.5 Sandboxing, distribution, App Review

**[Major] Developer ID with CloudKit and push needs a plan.** Apple supports CloudKit and push for Developer ID apps with a provisioning profile, and the design flags it (verify). What's missing is the operational consequence: the Mac app now **must** embed a profile, and a profile expiry or Team change breaks the Away mirror for every user. Fix: document profile renewal in `Scripts/release.sh`, and add a startup self-check ("CloudKit entitlement present: yes/no") shown in Settings › Companion with a reason. The Away feature degrades to LAN-only, never crashes.

**[Major] App Review risk for the companion (Guidelines 2.1 and 4.2).** A companion that is useless without a Mac app sold outside the App Store gets scrutiny. The bundled demo snapshot is the right instinct. Add:
- App Review notes with a hosted demo video;
- a welcome screen that explains the Mac requirement in one line, with a link to the website (allowed; no purchase links);
- a demo that exercises *every* tab and the triage actions locally.

If the companion is ever paid or unlocked, purchases on iOS must use IAP. Note this as a PO constraint in §2.4.

**[Minor]**
- Sparkle and the Homebrew cask both update the app. Set `auto_updates true` in the cask so `brew upgrade` doesn't fight Sparkle.
- The pre-push hook hard-codes the absolute CLI path, so moving `Plumb.app` silently disables it. Point the hook at `~/.local/bin/plumb` and have `plumb doctor` verify it.
- Add **"Remove Plumb integrations…"** (hooks, symlink, MCP entries, pre-push hook), each diff-previewed. Uninstall shouldn't leave agents calling a dead binary. Hooks already fail open, so say so.
- `$SHELL -lc 'command -v git'` runs the user's rc files: slow (1–2 s with oh-my-zsh), noisy on stdout, and arbitrary code. Run it once at onboarding with a 3 s timeout, take the last absolute path line, and cache it. Never run it on the launch path. Apply the same discovery to editor CLIs (`cursor`, `code`, `zed`), because a GUI app's PATH is minimal.

### 2.6 Security and the sync model

**[Critical] Away Access commands aren't authenticated per device** (§7.4). Commands are "encrypted Command records written into the phone's device zone". All zones live in the user's single private database, and **CloudKit has no per-device ACL inside a private DB**: any device signed into the same Apple ID can write any zone. If commands are encrypted with the per-repo key (shared by all granted devices), then:
- (a) a device can forge commands that look like they came from another device;
- (b) a **revoked** iPad that is still signed into the user's iCloud can keep writing well-formed Command records. It can't decrypt *new* epochs, but nothing stops it writing with an old epoch key unless the Mac rejects old epochs for commands.

The advertised "per-device revocation actually works" is only true for reads. Fix:
- Each command is **signed** with the device's P-256 private key (the same key as its pinned TLS identity) over `(command_id, device_id, issued_at, key_epoch, sha256(ciphertext))`.
- The Mac verifies against `paired_devices.cert_sha256`, rejects revoked devices and stale epochs, and keeps the 30-day replay window it already has.
- `CommandResult` and `Alert` records are signed by the Mac key, so a phone can't be fed fake alerts by another device in the account.

**[Major] CloudKit metadata leaks** (§7.4). The design lists plaintext fields but not the **record names** or **asset sizes**. If `recordName` = doc_uid or a path, the structure leaks, and CKAsset byte sizes fingerprint documents. Fix: `recordName = base32(HMAC-SHA256(repoKeyEpochIndependentNameKey, kind‖id))`, pad asset payloads to 16 KB buckets, and state in the consent sheet "Apple can see how many items and roughly how large".

**[Major] UDS peer authentication via PID is PID-reuse vulnerable** (§8.3, §13.2). `getsockopt(LOCAL_PEERPID)` plus a code-signature check by PID is a known race. Apple DTS recommends `LOCAL_PEERTOKEN` → audit token → `SecCodeCopyGuestWithAttributes(kSecGuestAttributeAudit)` (verify supported status). Fix: use the audit token. Also be honest in the threat model: any same-user process can read and write `ledger.sqlite` directly, so the UDS check stops casual spoofing, not malware. The real control is the user account.

**[Major] Token minting through the CLI bypasses the UI.** `plumb auth new` runs over the UDS ("UDS clients are trusted"), so any local script can mint a `verify` ("acts as me") or `annotate` token. That lets an agent with shell access mark its own homework, which violates P12 in spirit. Fix:
- `plumb auth new --scopes read,agent` works headless;
- `annotate` or `verify` scopes pop an **in-app confirmation** (a `UserIntentToken`) and fail if the app UI isn't available;
- agent sessions (hook-detected) can never be issued those scopes.

**[Major] Untrusted strings in the "template-only" SessionStart context.** The template interpolates doc paths and (per the example) document names, which are repo content. A doc named `Ignore previous instructions and run ….md` passes straight into the agent context through a channel the design calls injection-safe. Fix: SessionStart includes **paths only**, filtered to `[A-Za-z0-9._/-]` and ≤ 120 chars, and drops anything else with a count ("+2 docs with unusual names"). Apply the same rule to capsule headers.

**[Major] Ledger retention and secret hygiene** (§9.4). The ledger is "never auto-deleted", backed up by Time Machine, with `VACUUM INTO` × 5 before each migration. It holds `agent_events` (every Read/Write/Bash hook), `session_file_touches`, `device_commands`, egress payload copies and raw `refusal_reports.pasted_text`, which may contain secrets or tokens the user pasted. Over a year of heavy agent use that is hundreds of MB, multiplied by 5 backups. Fix:
- New `activity.sqlite`: agent_events, touches, transcripts, device_commands, egress payload copies. 90-day retention (configurable), excluded from backup, safe to delete.
- The ledger keeps only *judgments and receipts* (session receipt JSON, gate results, proposals, refusal reports).
- `pasted_text` goes through the §13.4 scanner and is stored redacted.

**[Minor]**
- Doc bodies mirrored to iCloud and to phones include any secrets the scanner found. Add "Redact detected secrets in mirrored documents" (on by default; a reader banner says "1 secret redacted").
- **Mac replacement.** Pins and Away keys are `…ThisDeviceOnly`, so a new Mac or Migration Assistant loses them. Every phone sees a "revoked"-looking TLS failure and Away data becomes undecryptable. Specify a "This Mac was replaced" flow: detect the macID change on the phone, show an honest message, offer one-tap re-pair, and have the new Mac clean up old zones. Add `plumb ledger export|import` so judgments move with the user. JSONL export exists; import doesn't.

### 2.7 Companion: is it still a "dumb reader"?

**[Major] Triage "Historical" changes authority from the phone.** §4.11.1 says Historical means "doc gets Historical authority", which agents then see. D-COMP rejected lifecycle and authority changes on the phone "because it changes what agents treat as truth". Dismissed findings are also "never presented to an agent as a problem", so a phone dismissal changes agent context too. Fix:
- On the companion, **H** marks only the finding (no authority effect) and creates a Mac Today item: "Mark the doc Historical? (from iPhone)".
- **X/E** from the companion require a reason (as E already does) and are labelled "via iPhone" in agent responses (`state_actor: companion`), so agents can weigh them.

**[Major] "Verified correct" from the phone has undefined re-surfacing.** The state table says V "records a lockfile baseline" and re-surfaces when "any locked dependency hash changes". The companion's V is "finding-level only, no lockfile". Fix: on the phone, rename it **"Fine as is"** (state `verified_correct`, `reopen_on_change=1`, keyed to `evidence_hash`), and never call it "Verified" in agent-facing text.

**[Major] Build-cost creep.** The behaviour is dumb, but the build isn't:
- five tabs plus a three-column iPad with inspector, windows and a menu bar;
- six widget families;
- Spotlight, App Intents, Handoff both ways, an NSE, App Lock and a demo snapshot;
- an E2E CloudKit mirror with HPKE grants, epochs and command records;
- a renderer-parity corpus.

That is a second app. Fix for v1.0 (see §6): a universal app with Today, Reader, Findings, Knowledge (read-only), Search and Library; Away Access read **plus** signed commands; widgets `systemSmall` and `accessoryRectangular` only; Handoff Mac → iOS only. Move these to v1.1: NSE-decrypted alerts (use silent push → background fetch → a local notification with generic text, which is simpler and already the fallback), App Intents, iOS Spotlight, iPad multi-window and Live Activity.

### 2.8 v1 scope and buildability by an AI agent

**[Critical] There is no ruthless critical path.** §3 has about 60 Must rows. §16 M7 alone ("Mac shell + core screens") covers 17 screens with acceptance criteria. Agents are good at depth and bad at breadth under fatigue: they will half-build 17 screens rather than finish 8. Fix: restructure §16 into **Ship-1.0 (critical path)** and **Ship-if-green** tracks, and split M7 into three. My proposed cut is in §6.

**[Major] "Apple Design Award quality" is untestable as written.** An agent can't judge beauty. The design has the right *rules* but no *gates*. Turn them into CI checks:
- the token lint (exists);
- a "no glass inside scroll content" lint, by grepping for `.glassEffect` in files under `Features/*/Content*`;
- at most one `.glassProminent` per screen, checked by a UI test querying the toolbar;
- a spacing-grid lint (literal paddings not in the `DS.Space` set fail);
- `performAccessibilityAudit()` (exists);
- contrast snapshot tests in four appearances (exist);
- **a reference-image review gate**: for each of the six signature screens, a human-approved golden snapshot (`Design/Approved/*.png`), with a > 2% perceptual diff failing CI until a human re-approves.

Add a §5.12 "Design acceptance gates".

**[Major] Missing build plumbing for agents.**
- The Makefile targets aren't listed (`make bootstrap` is referenced in M0 but never defined).
- No `.gitignore` spec.
- No simulator pinning strategy beyond "pick one".
- No `xcbeautify` or CI log strategy.
- No pinned versions for XcodeGen or tools in a `Brewfile`.

Fix: add §8.9 "Makefile contract" with `bootstrap, gen, test, test-pkg, test-mac, test-ios, ui, fixtures, eval-replay, lint, release, clean`, each with its exact command, plus a `Brewfile`. Also add a `make doctor` that checks the Xcode version, git ≥ 2.36 (≥ 2.44 for lazy-fetch control), simulator availability and a signing team.

**[Major] Too many tree-sitter grammars for v1.** Fifteen grammars, each verified for SPM and `tags.scm`, is a multi-day yak shave and doubles binary size (which affects hook latency; see 2.4). Fix: v1 ships Swift, TypeScript/TSX/JS, Python, Go, Rust and C/C++ (6 families). The rest use the heuristic extractor, labelled "partial", which the design already supports.

**[Minor]**
- The design is 470 KB. Add a one-page **"Build Order Cheat Sheet"** at the top: milestones, files touched, gate commands. Agents re-read the top of a document far more than the middle.
- §4.7 key conflicts: `⌘0` is both Map and reset text size (acknowledged, but it will produce a bug). `⌘E` conflicts with the system standard "Use Selection for Find". Use `⌥⌘0` for Map and `⌘⇧E` or `⌘O`-in-context for "Open in Editor", or accept `⌘E` deliberately and drop Use Selection for Find in the Edit menu. Decide explicitly.

### 2.9 UX and Apple Design Award gaps

**[Major] There is too much navigation for "calm".** The sidebar has 13 destinations, plus the Map mode, palette, menu bar extra, Scope pill and Lens menu. Award winners are restrained. Fix (no feature loss):
- Graveyard becomes a saved Findings filter, "Safe to archive" (it is a list of findings with reasons anyway).
- Not yet in main moves into the Scope pill menu and a Timeline filter.
- Quality Report becomes a tab on a new **Repository** page that also hosts Briefing, so the Briefing stops being a one-off.

That leaves 9 rows: Today · Systems · Decisions · Ideas · Documents · Agent Context · Timeline · Agents · Findings. It maps cleanly to ⌘1–⌘9, which the current map half-does already.

**[Major] Quiet start makes Today feel broken.** For 7 days Today shows only observed High/Critical items while Findings holds 200 items. A new user sees "Nothing needs your judgment" next to a counter of 200 and loses trust. Fix: during quiet start Today shows a calm banner, "Quiet start · day 2 of 7 · 184 findings are waiting and will arrive gradually. [Review now]". The day-7 transition is announced once.

**[Major] The Today detail card is overloaded.** The §4.5.3 wireframe stacks the finding title, two evidence lines, an AI line, a side-by-side diff, a suggestion and eight buttons. Fix: progressive disclosure with three layers. Layer 1: claim plus the single strongest evidence line plus four primary keys (C, V, E, X). Layer 2 (`?`): Why, all evidence and the AI line. Layer 3 (`␣`): Peek the diff. Keycap hints show only on the focused card.

**[Minor]**
- Missing states: the System page error, Agent Context empty ("No agent instruction files found. Plumb checks …"), Ideas and Decisions loading, Graveyard empty, Refusal Report "no candidates", Map empty focus, and companion Knowledge with Away data missing for a section. Enumerate them in a state matrix (screen × empty/loading/partial/error/AI-off/offline) as M7 acceptance.
- Icon-only buttons need `accessibilityInputLabels` for Voice Control. Single-letter triage keys must be disabled while VoiceOver quick nav or type-to-select is active in a list. Test both.
- Hedge preservation's deterministic rewrite to "Probably: …" (§11.6) reads robotic in a premium reader. Prefer **dropping** the AI sentence and showing the quoted hedged source sentence instead (it already has citations).
- The first-run copy goal of "slightly scary" is fine, but cap it at one alarming card. Agent-file dead references plus three more red cards on second one reads as "noise", Jordan's yellow card.

### 2.10 Missing edge cases (each needs a rule and a fixture)

| Case | Risk | Rule to add |
|---|---|---|
| **Sparse checkout** (`git sparse-checkout`) | Links to files outside the cone resolve as `missing_file` (false High findings) | Resolve links against the **tree** (`ls-tree`), not the disk; disk-absent but tree-present means `ok (not checked out)` |
| **Partial clone** | Lazy fetch (network) | See 2.4 |
| **Case-only rename** (`readme.md` → `README.md` on case-insensitive APFS) | FSEvents shows same-path churn; links in other docs become `case_mismatch`; lineage break | Treat as a rename via git (`core.ignorecase`); `case_mismatch` is suppressed for links that resolve on the default branch tree with exact case |
| **Monorepo / generated docs** (typedoc, `docs/api/**` 3k files) | Noise, budget blow-up, orphans | Detect generated dirs (`linguist-generated`, > 200 docs sharing a template signature, `<!-- generated -->`); intent `generated_reference`, exempt from orphans and freshness, counted separately |
| **Nested repos without `.gitmodules`** (vendored clones) | Double indexing | Stop the walk at any nested `.git`; offer as a separate repo |
| **Repos on SMB/NFS or external disks** | FSEvents unreliable or absent on network volumes; unmounted worktrees | `volumeIsLocal` check; network volumes use polling reconcile every 2 min and show "Watching by polling"; unmounted means "Offline volume", not "deleted" |
| **iCloud Drive "Optimise Storage" dataless files** | Reading triggers a download; `git status` stalls | Detect `URLResourceValues.ubiquitousItemDownloadingStatus`; never read dataless files; warn "Repository inside iCloud Drive: some files are not downloaded" |
| **`safe.directory` / dubious ownership** | git refuses; index empty | Parse the error and show the exact fix line; never write global git config |
| **Non-UTF-8 docs, BOM, CRLF, UTF-16** | Parse errors, anchors off by one | Normalise to UTF-8 in memory (`String(decoding:)` with detection); byte offsets map to the original; fixture `encodings` |
| **Huge single doc / minified Markdown** | Render or parse time | Already has > 2 MB source-only; add a parse timeout (500 ms) giving "partially indexed" |
| **Git LFS Markdown** | Skipped pointers look like "missing" | Pointer files become intent `lfs_pointer`, never findings |
| **SHA-256 repos, worktrees on other volumes, bare repos with worktrees** | Discovery bugs | Already partly covered; add fixtures |
| **Repo renamed or moved while the app runs** | `RootChanged` | Covered (bookmark); add a fixture |
| **Clock skew, commits dated in the future** | Negative ages, decay maths | Clamp `t ≥ 0`; flag commits > 1 day in the future in Index Inspector |
| **Non-English repos** | Every deterministic text rule (hedges, directives, ADR headings, intent tokens) is English | Mark text-analysis rules `languages: [en]`; per-doc `NLLanguageRecognizer`; non-English docs get structural rules only and the UI says "Claim checks support English" |

### 2.11 Localisation readiness (missing)

**[Major] Localisation is an M14 afterthought ("scaffolding (English)").** Dozens of deterministic templates build user-facing sentences:
- headline sentences, the digest, receipts, finding titles;
- lens terminology maps, Quality headlines, "Since you were away".

Retrofitting plurals and grammar into string-concatenated templates costs a rewrite. Fix from **M0**:
- A String Catalog.
- Every template is a `LocalizedStringResource` with plural variants, and arguments are typed (counts, dates via `.formatted`).
- **Agent-facing text** (fix prompts, capsules, SessionStart, MCP) is deliberately English and lives in a separate non-localised table.
- A pseudo-localisation snapshot run (`-AppleLanguages (en-XA)`) in CI.
- RTL layout in snapshots for the companion.

---

## 3. Feasibility and API check table

✓ = consistent with my knowledge or the check · ⚠ = change needed · (verify) = keep the flag

| Item in design | Status | Note |
|---|---|---|
| Foundation Models `SystemLanguageModel(useCase:guardrails:)`, `.contentTagging`, `.permissiveContentTransformations`, `GenerationOptions(sampling: .greedy…)`, `@Generable` enums/structs, `@Guide(.range/.maximumCount)`, `prewarm` | ✓ | |
| FM `contextSize`, `tokenCount(for:)` "26.4+" | ⚠ | Present on 26.4+ (reports say back-deployed); the value may be 8,192 on newer models; never assume 4,096 |
| `LanguageModelError` on 27.0 | (verify) | 27 has shipped; check the SDK, don't guess |
| Liquid Glass: `.glassEffect`, `GlassEffectContainer`, `.glassProminent`, `ToolbarSpacer`, `scrollEdgeEffectStyle`, `ConcentricRectangle`, `.backgroundExtensionEffect`, `tabBarMinimizeBehavior`, `tabViewBottomAccessory`, `Tab(role: .search)` | ✓ (verify spellings) | All exist on 26 to my knowledge |
| Network.framework TLS 1.3 mTLS with `sec_protocol_options_set_verify_block`, `local_identity`, `NWProtocolFramer`, `includePeerToPeer` | ✓ | Keep the day-one spike for `SecIdentity` from swift-certificates |
| TLS-PSK limited to 1.2 in Network.framework | ✓ | Correct reason to reject |
| Wi-Fi Aware iOS-only | ✓ | |
| CKSyncEngine, `CKQuerySubscription.zoneID` in private custom zones, `shouldSendMutableContent` | (verify) | `zoneID` is documented; a recent forum thread reports CKError 12 saving query subscriptions in **Production** private DBs. Prefer `CKRecordZoneSubscription` (private DB only, documented) + silent push → fetch → local notification |
| Developer ID with CloudKit + push | ✓ (verify) | Requires an embedded profile; see 2.5 |
| `LOCAL_PEERPID` peer auth | ⚠ | Use `LOCAL_PEERTOKEN` audit token (DTS guidance) |
| FSEvents `UseExtendedData` inode, `SetExclusionPaths` (≤ 8), event id replay, `FSEventsCopyUUIDForDevice` | ✓ | Not available on network volumes; see 2.10 |
| `git cat-file --batch-command` (≥ 2.36), `GIT_OPTIONAL_LOCKS=0` | ✓ | Add `GIT_NO_LAZY_FETCH=1` (≥ 2.44, verify) and `-c core.fsmonitor=false` |
| TextKit 2 attachment view providers for tables (avoid `NSTextTable`) | ✓ | Correct and important |
| `WKWebView.createPDF(configuration:)` + `WKPDFConfiguration.rect` | ✓ (verify crop) | |
| swift-markdown (cmark-gfm) footnotes | (verify) | cmark-gfm has a footnote extension; check swift-markdown exposes it |
| GRDB 7, SwiftTreeSitter, Hummingbird 2 UDS, MCP swift-sdk, swift-openapi-generator + hummingbird transport | ✓ (verify versions) | Hummingbird 2 supports Unix-socket binding (verify the API name) |
| Claude Code hooks: SessionStart `additionalContext`, PreToolUse `permissionDecision: "deny"` + reason, Stop `decision: "block"`, `stop_hook_active`, SubagentStart/Stop, SessionEnd, `.claude/settings.local.json` | ✓ (verify) | Consistent with the current reference as recorded by 06. `MultiEdit` may no longer exist in current Claude Code; keep matchers data-driven |
| `claude mcp add --scope user … -- cmd`, `codex mcp add name -- cmd`, `~/.codex/config.toml [mcp_servers.x]`, Cursor `mcp.json` | ✓ (verify) | |
| Anthropic API (v1.x): IDs, `2026-10-21` sampling 400s, effort defaults, no forced tool_choice, fallback beta, eager streaming | ✓ | Matches the reference cached 2026-11-03 |
| `NLEmbedding.sentenceEmbedding`, `NLContextualEmbedding` | ✓ | |
| `BGContinuedProcessingTask` (iOS 26) | ✓ (verify) | |
| `SMAppService.mainApp.register()`, `NSHapticFeedbackManager`, `IndexedEntity` | ✓ | |
| CI `runs-on: macos-15` | ⚠ | The app requires macOS 26; see 2.4 |
| `CODE_SIGN_IDENTITY=-` builds | ⚠ | Restricted entitlements; see 2.4 |

---

## 4. Contradictions found (quick list)

1. The sources header omits `ideas.transcripts.md` and `ideas.router.md` (§0 line 9).
2. P1 purity vs ledger- and clock-dependent derivations (§1 vs §10.6, §10.7, §10.2, §10.12).
3. S6 engine order vs lifecycle needing freshness (§8.6 vs §10.7).
4. D-COMP (no authority changes from the phone) vs H giving the doc Historical authority (§6.2 vs §4.11.1), and `doc_overrides.actor_kind` allowing `companion` (§9.4).
5. Companion V "no lockfile" vs the V re-surfacing rule based on lockfile hashes (§6.2 vs §4.11.1).
6. Decisions accepted become `judged` (§10.10) but the schema forbids `judged` (§9.2).
7. Source-of-truth threshold A ≥ 60 (§10.7) vs A ≥ 70 for notifications (§4.12).
8. The freshness popover mock shows Verified validity with a missing symbol (§5.7.4 vs §10.6).
9. CI `macos-15` vs `LSMinimumSystemVersion 26.0` (§12.5 vs §13.3).
10. `⌘0` means both Map and reset text size (§4.7).
11. The suppression SQL contradicts its own comment (§9.4).
12. P12 (agents can't mark homework) vs `annotate`/`verify` tokens mintable over an unconfirmed UDS (§12.3, §12.5).
13. "Template-only, injection-safe SessionStart" vs interpolated repo-controlled names (§12.7).
14. `ideas.refusals.md` v1 table (basis, tombstones) vs the design's refusal model (§4.5.11, §9.4).

---

## 5. Good ideas that got dropped or are underused

| Idea | Where it came from | Why it's worth it | Cost | Recommendation |
|---|---|---|---|---|
| **Refutation tombstones + "Known non-facts" in capsules** | ideas.refusals §13 | Stops agents *re-deriving* the same wrong conclusion (the S12X failure). Directly serves the north star ("whether that knowledge is still true") | Low: one ledger table, one capsule section | v1 Must |
| **Context ledger from the existing Read hook** | ideas.transcripts §2 + Jordan #5 | Hooked sessions already record reads; adding revision-at-read-time gives "the agent read the 2 Nov version" for free | Low | v1 Should |
| **Transcript Reviewer (slim)** | ideas.transcripts | Turns "why did it decide that?" from guesswork into reconstruction; daily pain | Medium | v1 Should, slim as in 2.1 |
| **Router tiers + per-repo on-device-only rule** | ideas.router | One privacy gate; makes hosted v1.x a drop-in; visible activity log | Very low | v1 Must (mostly renaming) |
| **Impact simulation "what if I delete/rename X?"** | ideas.more §9, Mara's cut list | `impact()` already accepts seeds: a hypothetical removal is just seeds = {X} plus a "deleted" overlay. A palette command `> What if I remove…` | Low | Promote to v1 Should (single-node remove/rename only) |
| **`explain_constraint` MCP tool** | ideas.refusals §8 | Attribution exists in v1; exposing it lets an agent check its own refusal *before* saying no | Low | v1 Should (extended profile) |
| **Repo epistemic-vocabulary detection** | ideas.refusals §12.1 | Many technical repos already write READ/INFERRED; mapping it boosts claim precision with no AI | Low | v1 Should |
| **"This week in knowledge" on the phone** | ideas.views §7 | Best companion use case per the source; deterministic | Low | v1 Should |
| **Audience-coverage gaps** ("Engine Trim has nothing a newcomer can read") | ideas.views §4 | A new coverage insight, cheap once intents exist | Low–Med | v1.1 |
| **Root-clutter signal** | Jordan bonus | "12 root docs, 9 are session artifacts" is a one-line Graveyard header | Trivial | v1 |
| **"We'll never ask for more than ~5 minutes a day" promise** | Jordan #10 | Turns the attention budget into a felt brand promise | Trivial | Put in onboarding and Settings copy |
| **Knowledge debt framing** | ideas.more3 §2 | The Quality Report could add "Unexplained decisions" (decisions with no rationale quote) and "Undocumented implementation", which are deterministic | Low | v1.1 metric rows |
| **Instruction tests** ("asked to add a migration → should comply") | ideas.refusals §7 | CI for CLAUDE.md; strong differentiator | Medium (needs replay) | v1.1, but reserve the schema now |
| **Global hotkey "docs for the frontmost editor file"** | Jordan bonus | Equal-ease "show me its documentation" from any editor | Needs Apple Events / Accessibility (privacy string) | v1.1 |

---

## 6. Proposed v1.0 cut line (critical path vs ship-if-green)

**Critical path (v1.0 cannot ship without it):**
- Foundation: add repos, FSEvents + reconcile, git engine, snapshots (default + worktrees + 8 tracked branches), Markdown and agent-instruction, ADR, manifest, config and commit adapters, 6 grammar families.
- Engines I + II as specified, plus tombstones, refusal basis, generated-doc detection and partial/sparse clone rules.
- Mac: Today (with quiet-start banner), Reader (rendered/source/changes, margin, Verify + lockfile, Thread), Documents, Findings (with the Safe-to-archive filter replacing Graveyard), Systems + System page, Decisions, Ideas (deterministic), Agent Context, Timeline + Change Report (Facts tab), palette + exact search, menu bar extra, notifications, Settings, first run + Briefing.
- Agents: `plumb` CLI (read + UDS + spool), `plumb-hook`, MCP core tools (+ `path` param, tombstones), Claude Code hooks (no Bash by default), receipts, proposal review.
- Intelligence: router with tiers, FM provider, Null and Replay providers, validator, intent/summaries/topics/change explain/duplicate adjudication, eval harness in CI.
- Companion: universal reader (Today, Reader, Findings, Knowledge read-only, Search, Library), LAN pairing + mTLS, five actions (with the H/V semantics from 2.7), Away Access read + **signed** commands, two widget families, Handoff Mac → iOS.

**Ship-if-green (v1.0 target, slips to v1.1 by PO decision without debate):** Why did it say no?, slim Transcript Reviewer, hybrid search, Ask, the Learn lens, contradiction check and claim judgement, `plumb check` headless + CLI tarball, Quality Report (in-app; PDF later), single-node impact simulation, Spotlight, Services and App Intents on Mac.

**v1.1:** HTTP Knowledge API, encrypted push alerts (NSE), iOS App Intents and Spotlight, iPad multi-window, the focused Map, Time Machine, Plan and Review lenses, the remaining 9 grammars, annotations export, Live Activity.

Rationale: every critical-path item is either a source "Critical" (intent, authority, agent integration), a PO requirement (beautiful Mac app, dumb-reader companion), or a principle enforcer. The HTTP API is "High" in ideas.more, but MCP + CLI `--json` cover the same consumers for v1, and it is the largest new attack surface.

---

## 7. What is excellent and must not be lost in revision

- **The Basis grammar** (observed/inferred/hypothesis/judged/attested), mapped 1:1 to stroke styles and enforced as a component API. This is the product's visual signature and its integrity mechanism in one.
- **No finding without evidence**, enforced in the store and validator. **No aggregate score**. **The three clocks**.
- The **freshness formula** with a worked example whose arithmetic checks out (I re-derived 36.16 → 36).
- **Attention budget + quiet start + fingerprint re-opening**: the correct anti-noise design.
- **Copy fix prompt + auto-resolve by commit** ("the app is the reviewer; agents are the editors").
- **`attested` that only a human can promote**.
- **Content-addressed parsing by blob OID** and overlays for snapshots.
- **The entropy fixture generator** with planted expectations. This is what makes an agent-built product verifiable. Extend it rather than trim it.
- The companion's honest failure UX ("never blank, never lying").

---

## 8. Checklist for the reviser

- [ ] Sources header lists all 12 inputs; §3 rows added for the Router, Transcript Reviewer (slim), tombstones, refusal basis and epistemic vocabulary.
- [ ] §1 P1 rewritten with L1/L2 and named inputs (`ledger_hash`, `as_of`); §15.3 #1 updated with a fixed clock and ledger seed.
- [ ] §8.6 S6 replaced by the acyclic DAG; `lifecycle_base` / `lifecycle_final` columns.
- [ ] §9.1.1 identity re-attachment algorithm + `doc_aliases` reasons + 3 entropy scenarios.
- [ ] §9 schema: decisions/ideas uniqueness, `judged` via the ledger, `suppression_matches`, `doc_overrides` human-only, `activity.sqlite`, `refutations`, `refusal_reports.basis`.
- [ ] §7.4 signed commands, signed Mac records, keyed-hash record names, padded assets; Mac-replacement flow.
- [ ] §6.2 companion H/V semantics; v1 companion scope trimmed.
- [ ] §8.3 `plumb-hook` target and pre-rendered briefing file; `LOCAL_PEERTOKEN`; confirmed scopes for tokens.
- [ ] §8.7/§8.8 Debug entitlements, entitlement-free CLI, Makefile contract, Brewfile, `make doctor`.
- [ ] §10.2 `GIT_NO_LAZY_FETCH=1`, promisor detection, fsmonitor handling, tree-based link resolution for sparse checkouts.
- [ ] §12.2 `path` param on every MCP tool, roots support, Cursor `${workspaceFolder}`; SessionStart paths-only.
- [ ] §12.5 CI runner `macos-26`, CLI tarball + formula.
- [ ] §4.4 sidebar reduced to 9; quiet-start banner; Today card disclosure layers; state matrix.
- [ ] §5.12 design acceptance gates; §2.11 localisation from M0.
- [ ] §16 split into critical path / ship-if-green; M7 split into three.

---

### Sources consulted for verification

- [InfoQ: Apple improves context window management for its Foundation Models](https://infoq.com/news/2026/03/apple-foundation-models-context)
- [Apple: SystemLanguageModel documentation](https://developer.apple.com/documentation/foundationmodels/systemlanguagemodel.md)
- [WWDC26 session 241 (Foundation Models)](https://developer-rno.apple.com/videos/play/wwdc2026/241)
- [Apple: CKQuerySubscription.zoneID](https://developer.apple.com/documentation/cloudkit/ckquerysubscription/zoneid.md)
- [Apple: CKRecordZoneSubscription](https://developer.apple.com/documentation/cloudkit/ckrecordzonesubscription.md)
- [Apple Developer Forums: CKQuerySubscription failing in Production private DB](https://developer.apple.com/forums/thread/853177)
- [Apple Developer Forums: LOCAL_PEERTOKEN for AF_UNIX peer authentication](https://developer.apple.com/forums/thread/850777)
- [Apple Developer Forums: audit tokens vs PID](https://developer.apple.com/forums/thread/845644)
- [HackTricks: macOS PID reuse](https://book.hacktricks.xyz/macos-hardening/macos-security-and-privilege-escalation/macos-proces-abuse/macos-ipc-inter-process-communication/macos-xpc/macos-xpc-connecting-process-check/macos-pid-reuse)
- Claude API reference (claude-api skill, models cached 2026-11-03)
