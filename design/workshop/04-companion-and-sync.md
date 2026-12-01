# 04 · Companion App (iPhone + iPad) and Connectivity

**Author:** Theo Okafor, principal engineer for multi-device experiences
**Date:** 2026-11-13
**Scope:** iOS 26 / iPadOS 26 companion, the Mac-side companion service, pairing, the sync protocol, the CloudKit "Away" mirror, live updates, widgets, Handoff, Spotlight, Shortcuts, security and failure UX.
**Product name:** I use **RepoAtlas** as a placeholder for identifiers (`_repoatlas._tcp`, `com.example.repoatlas.*`). Rename all of them in one go when the name is final.

---

## 0. The ten decisions (TL;DR)

| # | Decision | Reason in one line |
|---|----------|--------------------|
| 1 | The companion is a **reader with a triage pen**. It has 7 allowed actions and every one is a *request to the Mac*. The phone never writes to a repo, never runs git, never runs AI. | One writer, one truth. The Mac remains the only thing that derives knowledge. |
| 2 | **The primary path is LAN direct**: Bonjour plus Network.framework, TCP plus **TLS 1.3 mutual auth with pinned self-signed certificates**, and peer-to-peer (AWDL) enabled. | It is fastest and private, needs no account and no servers, and works on a plane with no router. |
| 3 | **The fallback is an opt-in per-repo "Away Access" through the CloudKit private database**, where every payload is **app-level end-to-end encrypted** with a per-repo key wrapped per device using HPKE. It is off by default. | It works when the Mac is asleep or you're away. Apple can't read the content, and revoking one device actually works. |
| 4 | **TLS-PSK is rejected.** Network.framework supports PSK only on TLS 1.2 (confirmed by DTS on the forums), which gives no TLS 1.3 and has a known failure-detection bug. | Certificate pinning gives TLS 1.3, forward secrecy and per-device revocation. |
| 5 | **Pairing works by QR plus a 6-digit confirmation code plus a per-repo allowlist on the Mac.** The QR carries the Mac's certificate fingerprint and a 256-bit one-time secret. | The out-of-band secret defeats MITM. The code and the Mac-side "Allow" defeat a bystander who photographs the QR. |
| 6 | **One service layer, three transports.** The Mac's `KnowledgeService` (also behind MCP and the loopback REST API) is the single query engine. The companion uses a *read-only Companion Profile* of it over its own TLS transport. The DTOs are shared in a Swift package. | There is one implementation of every query. The REST server stays bound to `127.0.0.1` and is never exposed on the LAN. |
| 7 | **Sync uses a snapshot plus a monotonic change feed.** It uses an `(indexEpoch, seq)` cursor, keyset pagination and a content-addressed blob store on the device. | It is cheap to resume and survives Mac index rebuilds without re-downloading unchanged bodies. |
| 8 | **The Mac sends raw Markdown plus a "render sidecar", and the phone renders with the *same* shared renderer.** The sidecar holds resolved links, anchors, finding and claim ranges, and pre-rendered diagrams. | It gives Dynamic Type, dark mode, find in page and VoiceOver for free, and parity with the Mac. Pre-rendered HTML would not be native. |
| 9 | **The iOS cache is SQLite with FTS5 (via GRDB) in the App Group container**, excluded from backup, with a 1 GB default cap, LRU eviction and pinned repos for offline reading. | The cache is disposable like the Mac index, needs FTS for offline search, and can be shared with widgets and the notification extension. |
| 10 | **The knowledge-first views are the phone's best surfaces.** Today (the daily digest plus the attention queue), Systems pages, Decisions, Ideas and Semantic Change Reports are all read-only, and all of them label AI hypotheses explicitly. | A phone is where you *catch up* and *judge*, not where you build. |

---

## 1. Scope: what the companion is and is not

### 1.1 Positioning

> "Your Mac watches your repositories. Your iPhone and iPad let you read what it knows, from the sofa, the train or the workshop."

The companion is a **view onto the Mac's index**. Everything it shows was derived on the Mac and is labelled with when ("as of 14:02 from Studio") and how ("deterministic", "heuristic 0.7", "AI hypothesis · Apple on-device model", "human · verified on iPad"). If the Mac's index is rebuilt, the phone's cache is rebuilt from it. The phone holds no knowledge of its own.

### 1.2 What it does (read surfaces)

- **Today:** the repository health summary (score with an explainable breakdown), the daily digest, the attention queue (findings that need a human judgement plus inbox items), the agent sessions running or just finished, and recent semantic changes.
- **Knowledge (knowledge-first):** Systems (subsystem pages and memory capsules), Decisions (the Decision Explorer), Ideas (the Idea Registry), Investigations, Specifications, Plans, and "Start here" (repository onboarding and knowledge handover).
- **Library:** documents by category, lifecycle, authority and folder, plus bookmarks and pinned items.
- **Reader:** the shared renderer, TOC, find in page, provenance, connections, history, semantic diff, findings in the margin, and evidence excerpts.
- **Findings:** filterable by state, severity, origin (deterministic vs AI) and repo, with evidence.
- **Activity:** the doc-centric timeline, agent sessions, "docs not yet in main" (branch and worktree activity), and Semantic Change Reports.
- **Search:** instant local FTS5 over cached content plus "Search on Mac" (symbols, history, semantic) when connected. **Ask** sends a multi-source question that the Mac answers with citations, labelled as an AI interpretation. Ask works only when connected.

### 1.3 The allowed actions (seven, each justified)

Every action except Bookmark/Pin is a `CompanionCommand` sent to the Mac. The Mac validates it, applies it to its **local annotation store** (never to the repo), records provenance ("via David's iPad") and echoes a `CommandResult`. If the phone is offline, commands go to an outbox and the UI shows a "Pending" badge.

| # | Action | Where | Justification | Guard rails |
|---|--------|-------|---------------|-------------|
| A1 | **Bookmark / Pin for offline** | Device-local only | Reading queues are the core reader behaviour, and pinning is how offline works. It needs no Mac round trip and causes no knowledge mutation. | Local only, never synced to the Mac. |
| A2 | **Triage a finding**: set it to *confirmed*, *intentional exception* (reason required), *historical*, *dismissed* (reason optional) or *verified correct* | Command | Triage is pure human judgement, which is exactly what ideas.md says humans are for. It is a two-second decision that fits idle phone moments, and it clears the queue that otherwise rots. | Stored as a Mac DB annotation. Conflict policy: the Mac wins if the finding changed since `basis` and the phone shows "Finding changed. Review again." Reversible from either device. |
| A3 | **Verify a document** ("I've read this and it's correct as of now") | Command | Verification is a human statement about content, and reading a protocol spec on an iPad is real reading. It creates the dependency lockfile baseline (`verified_against`) on the Mac. | **Optimistic concurrency:** the command carries the doc `contentHash` and the commit and dependency hashes the phone displayed. The Mac **rejects** it if any has moved ("The doc or its code changed after you read it. Re-read the 2 changed sections?"). Provenance shows "Verified on iPad" so the claim is honest about the context. |
| A4 | **Acknowledge or snooze an inbox item** | Command | The inbox is a stream to drain. Acknowledging something new ("seen it, it's fine") is the most common phone gesture. | Snooze is limited to 1 day, 1 week or "until it changes". |
| A5 | **Ask the Mac to run an audit** on a doc or subsystem | Command, queued | It costs the phone nothing and the expensive work runs where the code and models live. The result arrives as a finding update and, optionally, a notification. | It uses **only the providers already consented for that repo on the Mac**. The phone cannot choose or escalate a provider, and the UI says "Runs on Studio with Apple on-device model". Rate limit: 3 queued per repo. |
| A6 | **Open on Mac** (Handoff, plus an explicit command) | Handoff or command | "Seen it on the phone, fix it at the desk" is the bridge between the two products. | The command only focuses a window, scrolls to the anchor and optionally opens the source file in the user's editor. It never runs anything. |
| A7 | **Set my notification preferences** (which repos, which alert types, digest time) | Command or CloudKit prefs record | The Mac decides what to publish, so it needs to know what this device wants. These are the phone's own settings, not repo data. | Per device. |

**Considered and rejected for the phone:**

- **Changing a doc's lifecycle or authority** (Active → Superseded): rejected because it changes what *agents* treat as truth. It is too consequential for a small screen without the diff and implementation side by side. Do it on the Mac (or send it with Open on Mac).
- **Approving an agent's `propose_change` or `supersede`:** rejected because it produces repo writes. Mac only.
- **Registering a decision or idea by hand:** rejected because decisions are derived from repo evidence, and hand-typed phone entries would create exactly the "mysterious truth database" ideas.more.md forbids.

### 1.4 What it explicitly does NOT do

- No editing of Markdown, no frontmatter changes, no file operations of any kind.
- No git: no checkout, commit, branch switch, fetch or blame computation.
- No indexing, scanning or reconciliation, and no adding or removing repos.
- **No on-device AI over repo content**, even though Foundation Models exists on iPhone. Summaries computed on the phone would diverge from the Mac's cached, reproducible analysis (ai.md.md §5: record hash, model and prompt version). Rejected for "one source of derived truth".
- No AI provider settings and no consent changes. Away Access is enabled **on the Mac** (§4.6).
- No MCP server and no REST API on the phone. Agents talk to the Mac.
- No Apple Pencil features. It is a reader, and annotation would be a second, unsynced knowledge store. Scribble works automatically in search fields, and that is all we need.
- No whole-source-tree browsing. The phone sees only **evidence excerpts** (cited line ranges ±20 lines) for privacy, size and focus.

---

## 2. Connectivity architecture

### 2.1 Options weighed

| Option | Verdict | Why |
|--------|---------|-----|
| **LAN direct: Bonjour + Network.framework (TLS 1.3, pinned certs, `includePeerToPeer`)** | **PRIMARY** | Sub-10 ms latency, full fidelity (any branch, on-demand diffs, search on Mac, Ask), nothing leaves the network, no account, works for App Store and Developer ID builds alike. Peer-to-peer (AWDL) means it works with no shared router (train, plane, client site). |
| **CloudKit private DB, encrypted read-only mirror ("Away Access")** | **FALLBACK, opt-in per repo** | Works when the Mac is asleep, off or elsewhere. Uses the user's own iCloud, so there is no server of ours. CKSyncEngine handles the bookkeeping. CloudKit subscriptions give us push notifications without an APNs provider server. |
| Multipeer Connectivity | Rejected | An opaque legacy session model, no Swift concurrency, awkward encryption control, and no benefit over Network.framework with `includePeerToPeer`, which uses the same AWDL radio. |
| iCloud Drive (write a snapshot file) | Rejected | It has no change semantics (whole-file rewrites), unpredictable sync latency, conflict copies, files visible to the user in Files, and no way to wake the reader. |
| Wi-Fi Aware (iOS 26) | Rejected | iPhone/iPad only, not macOS (verify). AWDL already covers the infrastructure-less case. |
| Exposing the loopback REST Knowledge API on the LAN | Rejected | It would need TLS certificates and an auth scheme for HTTP, it widens the attack surface for every local-API client, and URLSession can't do custom pinning plus mutual auth as cleanly as Network.framework. |
| Our own relay or APNs provider server | Rejected | Violates "no third-party servers". Shipping an APNs `.p8` key inside the Mac app would leak it. |

### 2.2 Path selection (what the client does, in order)

```
open app / foreground / pull-to-refresh
        │
        ▼
1. Cached data renders immediately (≤ 400 ms cold launch). Never block on the network.
        │
        ▼
2. LAN: browse _repoatlas._tcp (Bonjour, incl. peer-to-peer) for each paired Mac
   + in parallel try remembered addresses (last LAN IPs, optional manual host such as a
     Tailscale/VPN name). The first connection whose pinned cert verifies wins.
        │  connected within 3 s?  ──yes──► LIVE (green dot). Subscribe to events.
        │no
        ▼
3. Mac might be asleep: if the Bonjour Sleep Proxy answered for it, show "Waking Studio…"
   for up to 8 s (best effort; works only if the Mac has "Wake for network access").
        │ still nothing
        ▼
4. Away Access enabled for any of this Mac's repos?  ──yes──► CloudKit fetch (CKSyncEngine)
        │                                                     → "AWAY · snapshot 2 h old"
        │no
        ▼
5. OFFLINE · cached snapshot "from 3 Nov, 18:42", with a clear explanation and "Try again".
```

While connected over the LAN, the CloudKit mirror is *not* read (the LAN is fresher). Both feed the same local store, keyed by `(macID, repoID, view)` and deduplicated by content hash, so switching between them never shows duplicates or flicker.

### 2.3 The trade-offs, precisely

| Concern | LAN direct | CloudKit Away Access |
|---------|-----------|----------------------|
| **Mac asleep** | Fails unless the Bonjour Sleep Proxy wakes it (needs an Apple TV, HomePod or AirPort-class proxy on the network and "Wake for network access" turned on). Best effort only. | Works: you read the last mirror. The Mac publishes before sleep (`NSWorkspace.willSleepNotification` → flush) so the mirror is as fresh as possible. |
| **Mac app not running** | Fails. The companion service must live in the always-running part of the Mac app (the menu bar resident process). **Requirement for Priya:** the companion server runs wherever the indexer runs, not tied to an open window. | Works (last mirror). |
| **Off network / cellular** | Fails, except through a user-provided VPN address (power-user "Also try: studio.tailnet.ts.net"). The same TLS pinning applies, so it is no less safe. | Works. It respects a "Use cellular data" toggle (`CKOperation.Configuration.allowsCellularAccess`). |
| **Fidelity** | Everything: all branches and worktrees, line diffs on demand, evidence excerpts, search on Mac, Ask, live agent sessions. | **Primary view only** (usually `main`). Docs, findings, timeline (90 days), decisions, ideas, systems, semantic change reports, health and digest. No on-demand diffs, no Ask, no source excerpts beyond those already attached to findings. |
| **Latency** | Live: changes reach the phone within ~1 s of the Mac indexing them. | Minutes. CloudKit pushes are coalesced and best-effort. |
| **Privacy** | Never leaves the LAN (or the user's VPN). | Ciphertext in the user's own iCloud. Apple sees record counts, sizes, timestamps and record types, never content, paths or titles (§10). |
| **App Store vs Developer ID (Mac)** | Identical. A sandboxed MAS build needs `com.apple.security.network.server` and `.client`. A Developer ID build does too if sandboxed (recommended). | Both distributions are supported. **Developer ID needs a Developer ID provisioning profile** for the iCloud/CloudKit and push capabilities (Apple's Developer ID page lists CloudKit and push as supported). Both builds must use the **same Team ID and the same CloudKit container** as the iOS app. Handoff also needs the same team. |
| **Quotas** | None. | It uses the **user's** iCloud storage, not ours. Record non-asset data is ≤ 1 MB. Assets are larger (Apple's web docs say 50 MB; native limits are reported to be higher, so verify, but we cap ourselves at 8 MB per asset anyway). 1,000 custom zones per DB is ample. Per-request operation limits are around 200 to 400 (verify), and CKSyncEngine batches for us. Rate limiting (`CKError.requestRateLimited`, `.zoneBusy`) honours `retryAfterSeconds`, which CKSyncEngine handles. |
| **Typical size** | n/a | A 150-doc repo: ~0.3 MB metadata, ~4 MB bodies, ~0.5 MB findings, timeline and decisions. Images and diagrams are excluded by default. With them, the repo cap is 200 MB and the default image budget is 25 MB. The Mac warns before exceeding the cap. |

---

## 3. Pairing UX

### 3.1 Principles

- The **Mac is the trust authority.** A phone can *ask*; only someone at the Mac can *allow*.
- One scan is all that's required. A typed code exists only for accessibility.
- The **per-repo allowlist is chosen at pairing time** with everything pre-ticked except repos marked "Confidential" on the Mac. A client repo shouldn't leak to a family iPad by default.
- Bonjour advertising happens **only when at least one device is paired or the pairing window is open**. A Mac with no companions advertises nothing.

### 3.2 Step by step

**On the Mac:** Settings → Companion → **Pair iPhone or iPad…** (also offered in onboarding and in the menu bar extra).

```
┌──────────────────── Pair an iPhone or iPad ─────────────────────┐
│                                                                 │
│   ┌───────────────────┐     1. Open RepoAtlas on your iPhone    │
│   │ ▄▄▄▄▄ ▄ ▄▄ ▄▄▄▄▄  │        or iPad and tap "Pair with Mac". │
│   │ █   █ ▀█▄▀ █   █  │     2. Point it at this code.           │
│   │ █▄▄▄█ ▄▀█▄ █▄▄▄█  │                                         │
│   │ ▄▄ ▀▄▄█▀▄▀▄ ▄▄▄▄  │     ◔ Code refreshes in 1:42            │
│   │ █▄▄▄█ ▀▄█▀ █▄█▄█  │                                         │
│   └───────────────────┘     Can't scan?  Show text code         │
│                                                                 │
│   This Mac appears as  "Studio"   (edit)                        │
│                                                     [ Cancel ]  │
└─────────────────────────────────────────────────────────────────┘
```

- The QR is generated with Core Image's `CIQRCodeGenerator`, rendered at integer scale (crisp), with error-correction level M, Liquid Glass card, high contrast.
- **The QR payload** (custom scheme, so the system Camera app can also open it):
  `repoatlas-pair://v1?m=<macID>&n=<instanceName>&f=<SHA-256 SPKI fingerprint of the Mac cert, b64url>&s=<256-bit one-time secret, b64url>&e=<expiry unix>&h=<optional comma-separated LAN addresses:port>`
- The secret rotates every 2 minutes and is **single-use**. It is closed after one successful pairing or after Cancel.
- **Text-code fallback** (VoiceOver users, or a broken camera): `macID-short + secret` as 10 groups of 4 Crockford base32 characters (`7K3Q-…`), roughly 160 bits. The phone does a Bonjour lookup by instance name and the Mac shows its fingerprint in words for confirmation.

**On the iPhone:**

1. First launch: **Welcome.** "RepoAtlas on your iPhone reads what RepoAtlas on your Mac knows. Your Mac does the indexing; nothing is uploaded unless you turn on Away Access." Tap **Pair with Mac**.
2. **Local Network pre-prompt** (our own sheet explaining why) → we start an `NWBrowser`, which triggers the system Local Network prompt. If the user denies it, we show the recovery screen in §11.
3. **Camera scanner:** VisionKit `DataScannerViewController` (`recognizedDataTypes: [.barcode(symbologies: [.qr])]`) with `NSCameraUsageDescription`. We validate the scheme, version and expiry. An unknown QR gives a gentle "That's not a RepoAtlas pairing code".
4. **Connect:** browse for `n=<instanceName>` and try the `h=` addresses in parallel. The TLS handshake runs with *our verify block*: **the Mac's leaf certificate SPKI must hash to `f`**, otherwise it aborts with "This doesn't look like the right Mac".
5. **Prove and request:** inside TLS the phone sends `PairRequest { deviceID, deviceName, model, deviceCertFingerprint, devicePublicKeyForAwayAccess, proof = HMAC-SHA256(s, "pair-v1" ‖ macFP ‖ deviceFP ‖ nonces) }`. The phone presented its own self-signed client certificate in the same handshake.
6. **Confirmation code:** both devices display `SAS = first 6 digits of HMAC(s, "sas" ‖ macFP ‖ deviceFP ‖ nonces)`.

```
 Mac                                            iPhone
┌──────────────────────────────────────┐       ┌──────────────────────┐
│ "David's iPhone" wants to read       │       │   Confirm on Mac     │
│ your documentation.                  │       │                      │
│                                      │       │     4 8 1 · 0 9 3    │
│ Code on the iPhone:  481 093         │       │                      │
│                                      │       │ Check that your Mac  │
│ Allow access to:                     │       │ shows the same code, │
│  ☑ Telltale                          │       │ then click Allow     │
│  ☑ helm-ui                           │       │ there.               │
│  ☐ client-volvo   (Confidential)     │       │                      │
│                                      │       │      ◌ waiting…      │
│        [ Deny ]   [ Allow ]          │       └──────────────────────┘
└──────────────────────────────────────┘
```

7. **Mac → Allow:** the Mac pins the device certificate fingerprint, stores the device record (name, model, allowlist, Away public key) and returns `PairAccepted { macCert (for future pinning, matching f), allowedRepos }`. Both sides store the peer pin in the Keychain (`kSecAttrAccessibleAfterFirstUnlockThisDeviceOnly`, **non-synchronizable**).
8. **iPhone: Paired ✓.** The next sheet is "Read when away from your Mac?". It explains Away Access and, for each repo, shows its current state ("Off. Turn on from your Mac", with **Ask Mac** sending a request that pops a confirmation on the Mac). Then "Notify me about…" (A7) and the system notification permission.
9. **Initial sync** with determinate progress ("Telltale · 148 documents · 3.1 MB") → **Today**.

Target: **under 30 seconds from tapping "Pair with Mac" to reading.**

### 3.3 Identity material

| Item | Where | Notes |
|------|-------|-------|
| Mac companion identity (P-256 key and self-signed cert, 10-year validity, CN = macID) | Mac data-protection Keychain | Generated on first enable with Apple's open-source **swift-certificates** and swift-crypto packages. The cert and key are added to the Keychain and the `SecIdentity` is retrieved via `kSecClassIdentity` (verify the exact steps on both platforms in the day-one spike). |
| Device identity (P-256 key and self-signed cert) | iOS Keychain, ThisDeviceOnly | Same approach. |
| Device Away key (Curve25519 key agreement) | iOS Keychain, shared access group with the NSE and widget | The Mac wraps repo mirror keys to it with **CryptoKit HPKE**. |
| Peer pins | Both Keychains | SHA-256 of SPKI. Revocation deletes the pin. |
| Repo mirror keys (AES-256-GCM `SymmetricKey`, one per repo per key epoch) | Mac Keychain; phones after unwrap | §10.3. |

### 3.4 Trust revocation

- **Mac → Settings → Companion → Devices:** a list showing name, model, last seen, connection (LAN, Away or never), allowed repos and Away grants. **Revoke** does five things at once. It closes live sessions immediately, deletes the pin (future TLS fails at the verify block), **rotates the key epoch** of every Away repo that device could read, re-encrypts the mirror, deletes that device's `KeyGrant` records, and writes a signed `Revocation` record into the device's grant zone.
- **The phone on its next contact** gets a TLS failure on the LAN plus a `Revocation`, or finds its `KeyGrant` missing in CloudKit. It wipes that Mac's cache, keys and outbox and shows: "Access to Studio was removed on the Mac. Cached documentation from Studio has been deleted from this iPad."
- **Phone → Settings → Macs → Forget This Mac:** wipes locally and sends `Goodbye(.unpaired)` if connected so the Mac removes the device too. If not connected, the Mac shows it as "not seen for 30 days" and suggests removing it.
- **A lost device:** Revoke on the Mac (as above). Copy tells the truth: "Content already downloaded to that device can't be recalled; use Find My to erase it."

### 3.5 Multiple Macs, multiple devices

- A phone can pair with **up to 8 Macs**, and a Mac with **up to 10 devices**. Each Mac is a **Source** with its own pins, cursors, cache partition and Away zones.
- The repo list is **grouped by Mac**. If the same repository (identity = root commit hash plus normalised remote URL hash) is indexed by two Macs, it appears once with a source picker ("Studio · 2 min ago / MacBook Air · 3 days ago") that defaults to the freshest. **Indexes are never merged**, because the two Macs may be on different branches or have different annotations.
- Commands always go to the source the user is viewing.
- A Mac with several macOS user accounts: each account's app is a separate Source, and the instance name includes a per-user ID.

---

## 4. Sync protocol

### 4.1 Layering

```
 ┌──────────────── iOS ────────────────┐            ┌──────────────── macOS ───────────────────────┐
 │ SwiftUI views (@Observable models)  │            │ KnowledgeService  (one query engine)         │
 │        │                            │            │   ▲            ▲              ▲              │
 │ CompanionStore (GRDB, FTS5)         │            │   │            │              │              │
 │        │                            │            │ MCP adapter  REST adapter   CompanionFacade  │
 │ SyncCoordinator (actor)             │            │ (stdio/HTTP) (127.0.0.1)    (read-only       │
 │   ├── LANClient (actor) ────────────┼── TLS 1.3 ─┼──────────────────────────►  profile + 7      │
 │   └── CloudMirrorReader (CKSyncEng.)│   framed   │                              commands,      │
 │                                     │            │                              allowlist,     │
 │ Shared packages:                    │            │                              rate limits)   │
 │  KnowledgeModels (DTOs)             │            │   ChangeFeed ──► CompanionServer (NWListener)│
 │  CompanionProtocol (frames, crypto) │            │             └──► CloudMirrorWriter (CKSyncEng)│
 │  DocRenderer, DesignSystem          │            │                                              │
 └─────────────────────────────────────┘            └──────────────────────────────────────────────┘
```

**Decision: reuse the Knowledge API *service layer and DTOs*, not its HTTP transport.** `KnowledgeModels` is one Swift package imported by the Mac (REST, MCP and companion) and by iOS. A REST `GET /documents/{id}` and a companion `.documentBody(id)` return the **same Codable struct**. The `CompanionFacade` enforces three things on top: (a) the read-only profile, (b) the per-device repo allowlist on **every** request (not just at listing time), and (c) excerpt limits (no whole source files). Rejected alternatives: a separate companion query layer (it would drift), and HTTP/2 over the LAN (URLSession can't present client certs with our pin semantics as simply, and we'd need Network.framework on iOS anyway).

### 4.2 Transport

- **Network.framework classic API** (`NWListener`, `NWBrowser`, `NWConnection`) wrapped in Swift 6 actors with `AsyncStream`s.
  - Why not the iOS/macOS 26 `NetworkConnection`/`NetworkListener`/`NetworkBrowser` structured-concurrency API (WWDC25 session 250)? We need three things together: a custom TLS verify block for pinning, a custom framer for blob chunks, and `includePeerToPeer`. The classic API is proven for all three. **Day-one spike:** if the new API exposes `sec_protocol_options` verify blocks and custom framing, switch to it (it would remove our wrapper code). Mark: *(verify)*.
- `NWParameters(tls: tlsOptions, tcp: tcpOptions)`, `includePeerToPeer = true`, TCP keepalive at 15 s, `noDelay = true`.
- TLS: `sec_protocol_options_set_min_tls_protocol_version(.TLSv13)`, `sec_protocol_options_set_local_identity(...)`, `sec_protocol_options_set_peer_authentication_required(true)` on the server, and `sec_protocol_options_set_verify_block` comparing the peer leaf SPKI SHA-256 against pins (or against `f` during pairing).
- **Bonjour:** service type `_repoatlas._tcp`. The instance name is a **non-identifying** short ID plus the user-chosen Mac label (default "Mac"; we suggest the computer name but never auto-publish it without the pairing sheet showing it). The TXT record is `v=1` and `id=<macID-short>` only. **There are never repo names in TXT**, because TXT is broadcast in cleartext.
- A **dedicated ALPN-like string** in the first frame ("repoatlas-companion/1") guards against accidental cross-talk.

### 4.3 Framing

A custom `NWProtocolFramer` with an 8-byte header:

```
 0      1      2      3      4      5      6      7      8 …
┌──────┬──────┬─────────────┬───────────────────────────┬────────────┐
│ kind │flags │  reserved   │   payload length (UInt32) │  payload   │
└──────┴──────┴─────────────┴───────────────────────────┴────────────┘
 kind:  1 hello  2 helloAck  3 request  4 response  5 event  6 blobChunk
        7 cancel 8 ping      9 pong     10 goodbye
 flags: bit0 = LZFSE-compressed (Apple Compression framework), bit1 = final chunk
```

- **Payload:** JSON via `JSONEncoder` with ISO 8601 dates and sorted keys in debug builds. Frames over 1 KB are compressed with LZFSE (`(data as NSData).compressed(using: .lzfse)`). Why JSON: it is debuggable, it is what the REST API emits, and compression removes most of the size penalty. Rejected: MessagePack/CBOR (a third-party dependency for marginal gain) and Protobuf (a toolchain dependency, and DTO duplication versus Codable).
- **Maximum frame:** 4 MB. Larger blobs are streamed as `blobChunk` frames of 256 KB, keyed by `contentHash`, and resumable by offset.
- **Multiplexing:** each request has a `UInt32 id`. Responses can arrive out of order, events are unsolicited, and `cancel(id)` aborts long work (search, Ask).
- **Flow control:** the client keeps at most 8 outstanding requests. The server bounds per-session queue depth, and the TCP window handles the rest.

### 4.4 Versioning

- `ProtocolVersion(major, minor)`. Each side sends its `current` and `minSupported`. **Major mismatch:** connect, exchange `Hello`, then refuse with `.incompatibleVersion(needsUpdate: .mac | .device)` so the UI can say *which* device to update. **Minor:** negotiated down, and features are gated by an explicit `capabilities` set (`.semanticDiff`, `.ask`, `.liveAgentSessions`, `.ideas`, …). The UI hides or labels features the Mac doesn't offer ("Requires RepoAtlas 1.3 on your Mac").
- DTOs evolve additively: new optional fields only. `Codable` decoding tolerates unknown enum cases through a `.unknown(String)` fallback on every open enum.
- The CloudKit mirror records carry `schema` (Int) in plaintext, and a newer schema than the reader understands produces "Update RepoAtlas to read the latest Away snapshot". Cached data stays readable.

### 4.5 Snapshot plus delta

**Mac-side requirements (for Priya):**

```sql
-- Append-only change feed per repo view; the companion and the cloud mirror both consume it.
CREATE TABLE change_feed (
  seq          INTEGER PRIMARY KEY AUTOINCREMENT,
  repo_id      TEXT NOT NULL,
  view_id      TEXT NOT NULL,      -- primary branch, other branch, worktree
  entity_kind  TEXT NOT NULL,      -- doc_meta, doc_body, finding, timeline_event, decision, idea,
                                   -- subsystem, health, digest, change_report, agent_session, inbox_item
  entity_id    TEXT NOT NULL,
  op           TEXT NOT NULL,      -- upsert | delete
  content_hash TEXT,               -- SHA-256 of the canonical DTO or raw bytes
  at           REAL NOT NULL
);
-- plus: index_epoch (UUID) in repo state; regenerated whenever the index is rebuilt.
-- Compaction: drop rows older than 30 days or beyond 200k per repo; cursors older than that → reset.
```

**The cursor** is `SyncCursor(indexEpoch: UUID, seq: Int64)`.

1. **First sync or reset:** `repoManifest(repo, view)` returns every entity `(kind, id, contentHash)` in pages of 2,000, plus the current cursor. The phone diffs against its store: it deletes what's gone, fetches what changed (metadata inline, bodies via blobs), and keeps what matches. **Because the blob store is content-addressed, an index rebuild on the Mac (new epoch, possibly new internal IDs) re-downloads only metadata, not unchanged bodies.**
2. **Delta:** `changes(repo, view, since: cursor, limit: 500)` returns a `ChangeSet` with small payloads inline (metadata, findings, timeline events) and body hashes by reference, plus `hasMore` and `next`. A **coalescing rule** on the Mac side returns only the latest change per `(kind, id)` within the page.
3. **Reset:** if `since.indexEpoch != current` or `since.seq < compactedThrough`, the server returns `.resetRequired`, and the client does step 1 while continuing to show the old data.
4. **Blobs:** `haveBlobs([hash])` returns the missing ones, then `blobs([hash])` streams them. Hashes are SHA-256 of the raw bytes, identical to the Mac's `content_hash` (design.md schema). Images and diagrams are blobs too.
5. **Pagination everywhere** is keyset-based (`after: sortKey`), never offset-based, so pages stay stable while the Mac indexes.

**Prefetch policy (LAN):** metadata for all allowed repos; bodies for pinned repos fully, and for other repos: authoritative docs, docs with open findings, docs changed in the last 14 days, and anything read on this device. Everything else is fetched on open (a first paint under ~150 ms on the LAN).

### 4.6 What is mirrored

| Data | LAN | Away (CloudKit) | Form |
|------|-----|-----------------|------|
| Repo summary, health, quality benchmark breakdown | ✓ | ✓ | DTO |
| Doc metadata (title, path, category or intent, lifecycle, authority, freshness, age, validity, last verified, provenance, summary) | ✓ | ✓ | DTO |
| **Doc bodies: raw Markdown** | ✓ | ✓ | blob |
| **Render sidecar** (link resolution, heading anchors, finding and claim ranges, diagram and image references, frontmatter parsed) | ✓ | ✓ | DTO keyed by body hash |
| Diagrams (Mermaid etc.) **pre-rendered on the Mac** as vector PDF, light and dark | ✓ | optional | blob. The phone has no Mermaid engine, and rendering it there would need a web view, which we refuse. |
| Images referenced by docs | ✓ | optional (25 MB budget) | blob, downscaled by the Mac to max 2048 px |
| Findings with evidence (excerpts attached to the finding) | ✓ | ✓ | DTO |
| Timeline events | ✓ all | ✓ last 90 days | DTO, bucketed per day in CloudKit |
| Graph neighbourhoods (1–2 hops, ≤ 60 nodes) | ✓ on demand | ✓ for docs and systems only, 1 hop | DTO |
| Semantic Change Reports | ✓ | ✓ | DTO |
| Line diffs between revisions | ✓ on demand | ✗ | DTO (hunks) |
| Evidence excerpts beyond findings | ✓ on demand | ✗ | DTO |
| Systems, Decisions, Ideas, Plans, Investigations, Specs, onboarding, handover | ✓ | ✓ | DTO |
| Agent sessions | ✓ live | ✓ summary | DTO |
| Other branches and worktrees | ✓ on demand | ✗ | same DTOs with a `view` |
| Search on Mac / Ask | ✓ | ✗ | request/response |

**Why raw Markdown plus the shared renderer rather than pre-rendered output:** Dynamic Type, dark mode, Increase Contrast, find in page, VoiceOver headings rotor and reading width all need the semantic structure. Pixel or HTML output loses it, and HTML would mean a WKWebView reader, which is "a web app in a window" and is rejected. Raw Markdown is also 3 to 10× smaller than rendered attributed strings. **The sidecar** carries everything the phone *cannot* compute because it lacks the repo: where `../src/trim.cpp#L40` points, whether a link is broken, which paragraphs carry findings or claims, and which document supersedes this one.

### 4.7 Message types (Swift Codable sketches)

These live in `CompanionProtocol` and reuse DTOs from `KnowledgeModels`. Swift 6: all types are `Sendable`.

```swift
import Foundation

// MARK: - Versioning & handshake

public struct ProtocolVersion: Codable, Sendable, Comparable, Hashable {
    public var major: Int
    public var minor: Int
    public static func < (a: Self, b: Self) -> Bool { (a.major, a.minor) < (b.major, b.minor) }
}

public enum Capability: String, Codable, Sendable {
    case semanticDiff, lineDiff, ask, searchOnMac, liveAgentSessions,
         ideas, decisions, systems, branchViews, evidenceExcerpts, auditRequests
}

public struct Hello: Codable, Sendable {
    public var alpn = "repoatlas-companion/1"
    public var current: ProtocolVersion
    public var minSupported: ProtocolVersion
    public var appVersion: String           // "1.2 (412)"
    public var deviceID: UUID
    public var deviceName: String
    public var deviceKind: DeviceKind       // .iPhone, .iPad
    public var capabilities: Set<Capability>
    public var locale: String
}

public struct HelloAck: Codable, Sendable {
    public var negotiated: ProtocolVersion
    public var macID: UUID
    public var macName: String
    public var macAppVersion: String
    public var capabilities: Set<Capability>
    public var serverTime: Date             // clock-skew display only; never used for auth
    public var repos: [RepoSummary]         // already filtered by this device's allowlist
}

public enum Refusal: Codable, Sendable, Error {
    case incompatibleVersion(needsUpdate: Side, macVersion: String)
    case notPaired, revoked
    case pairingWindowClosed, pairingProofInvalid
    case busy(retryAfter: TimeInterval)
}
public enum Side: String, Codable, Sendable { case mac, device }

// MARK: - Pairing

public struct PairRequest: Codable, Sendable {
    public var deviceID: UUID
    public var deviceName: String
    public var model: String                // "iPad Pro 13-inch (M5)"
    public var deviceCertFingerprint: Data  // SHA-256(SPKI)
    public var awayPublicKey: Data          // Curve25519.KeyAgreement.PublicKey.rawRepresentation
    public var clientNonce: Data
    public var proof: Data                  // HMAC-SHA256(secret, "pair-v1"‖macFP‖deviceFP‖nonces)
}
public struct PairAccepted: Codable, Sendable {
    public var macID: UUID
    public var macCertFingerprint: Data
    public var allowedRepoIDs: [RepoID]
}

// MARK: - Identifiers & cursors

public typealias RepoID = String
public typealias DocID = String
public typealias FindingID = String
public struct ContentHash: Codable, Sendable, Hashable { public var sha256: String }

public struct ViewRef: Codable, Sendable, Hashable {
    public var repo: RepoID
    public var view: String                 // "primary" | "branch:feature/can-v2" | "worktree:<id>"
}
public struct SyncCursor: Codable, Sendable, Hashable {
    public var indexEpoch: UUID
    public var seq: Int64
}
public struct Page<T: Codable & Sendable>: Codable, Sendable {
    public var items: [T]
    public var next: String?                // opaque keyset token
}

// MARK: - Requests

public struct RequestEnvelope: Codable, Sendable {
    public var id: UInt32
    public var method: Method
}

public enum Method: Codable, Sendable {
    case listRepos
    case repoManifest(ViewRef, after: String?)
    case changes(ViewRef, since: SyncCursor, limit: Int)
    case haveBlobs([ContentHash])
    case blobs([ContentHash], resumeOffset: Int64?)
    case documents(ViewRef, DocumentQuery, after: String?)
    case renderContext(DocID, bodyHash: ContentHash)
    case findings(FindingQuery, after: String?)
    case timeline(ViewRef, TimelineQuery, after: String?)
    case graphNeighbourhood(NodeRef, depth: Int, limit: Int)
    case system(ViewRef, systemID: String)
    case decisions(ViewRef, DecisionQuery, after: String?)
    case ideas(ViewRef, IdeaQuery, after: String?)
    case changeReport(DocID, fromCommit: String, toCommit: String)
    case lineDiff(DocID, fromCommit: String, toCommit: String)
    case evidenceExcerpt(EvidenceRef, contextLines: Int)   // capped at 20 server-side
    case healthDigest(RepoID, day: DateComponents?)
    case searchOnMac(SearchQuery)
    case ask(Question)                                     // AI on the Mac; streams events
    case subscribe(Subscription)
    case command(CompanionCommand)
}

public struct Subscription: Codable, Sendable {
    public var views: [ViewRef]
    public var topics: Set<Topic>
    public enum Topic: String, Codable, Sendable {
        case changes, indexState, agentSessions, alerts, commandResults
    }
}

// MARK: - Responses & events

public struct ResponseEnvelope: Codable, Sendable {
    public var id: UInt32
    public var outcome: Outcome
    public enum Outcome: Codable, Sendable {
        case ok(ResponseBody)
        case failed(ProtocolError)
    }
}

public enum ResponseBody: Codable, Sendable {
    case repos([RepoSummary])
    case manifest(ManifestPage)
    case changes(ChangeSet)
    case missingBlobs([ContentHash])
    case blobStreamStarted(count: Int, totalBytes: Int64)  // followed by blobChunk frames
    case documents(Page<DocumentMeta>)
    case renderContext(RenderContext)
    case findings(Page<Finding>)
    case timeline(Page<TimelineEvent>)
    case graph(GraphNeighbourhood)
    case system(SystemPage)
    case decisions(Page<Decision>)
    case ideas(Page<Idea>)
    case changeReport(SemanticChangeReport)
    case lineDiff(LineDiff)
    case excerpt(EvidenceExcerpt)
    case digest(HealthDigest)
    case searchResults(SearchResults)
    case answerStarted(answerID: UUID)                     // tokens arrive as events
    case subscribed
    case commandAccepted(CommandResult)
}

public enum ProtocolError: Codable, Sendable, Error {
    case resetRequired(current: SyncCursor)
    case notAllowed(RepoID)            // allowlist
    case notFound
    case capabilityUnavailable(Capability)
    case rateLimited(retryAfter: TimeInterval)
    case macBusy(reason: String)       // e.g. full re-index in progress
    case `internal`(message: String)
}

public enum Event: Codable, Sendable {
    case changesAvailable(ViewRef, upTo: SyncCursor)       // a hint; the client pulls
    case indexState(RepoID, IndexState)                    // indexing 42%, reconciling, idle
    case agentSession(AgentSessionSnapshot)
    case alert(Alert)
    case commandResult(CommandResult)
    case answerDelta(answerID: UUID, text: String, citations: [Citation])
    case answerFinished(answerID: UUID, derivation: Derivation)
    case goodbye(GoodbyeReason)
}
public enum GoodbyeReason: String, Codable, Sendable {
    case macSleeping, macQuitting, revoked, unpaired, protocolUpgrade
}

// MARK: - Change feed

public struct ChangeSet: Codable, Sendable {
    public var view: ViewRef
    public var from: SyncCursor
    public var to: SyncCursor
    public var changes: [EntityChange]
    public var hasMore: Bool
}
public struct EntityChange: Codable, Sendable {
    public var kind: EntityKind
    public var id: String
    public var op: Op
    public var hash: ContentHash?
    public var payload: EntityPayload?   // inline for small entities; nil for bodies (fetch the blob)
    public enum Op: String, Codable, Sendable { case upsert, delete }
}
public enum EntityKind: String, Codable, Sendable {
    case docMeta, docBody, renderContext, finding, timelineEvent, decision, idea,
         system, health, digest, changeReport, agentSession, inboxItem
}
public enum EntityPayload: Codable, Sendable {
    case docMeta(DocumentMeta), finding(Finding), timelineEvent(TimelineEvent),
         decision(Decision), idea(Idea), system(SystemPage), health(HealthSummary),
         digest(HealthDigest), changeReport(SemanticChangeReport),
         agentSession(AgentSessionSnapshot), inboxItem(InboxItem)
}

// MARK: - Commands (identical over LAN and CloudKit)

public struct CompanionCommand: Codable, Sendable, Identifiable {
    public var id: UUID                 // idempotency key; the Mac dedupes for 30 days
    public var deviceID: UUID
    public var issuedAt: Date
    public var basis: SyncCursor        // what the user was looking at
    public var action: Action

    public enum Action: Codable, Sendable {
        case setFindingState(FindingID, to: FindingState, reason: String?, expectedRevision: Int)
        case verifyDocument(DocID, bodyHash: ContentHash, commit: String,
                            dependencyHashes: [String: ContentHash])
        case acknowledgeInboxItem(String)
        case snoozeInboxItem(String, until: SnoozeUntil)
        case requestAudit(AuditTarget, depth: AuditDepth)
        case openOnMac(NodeRef, anchor: String?, alsoOpenSourceInEditor: Bool)
        case setNotificationPreferences(NotificationPreferences)
    }
}

public struct CommandResult: Codable, Sendable {
    public var commandID: UUID
    public var status: Status
    public var appliedAt: Date?
    public var cursorAfter: SyncCursor?
    public enum Status: Codable, Sendable {
        case applied
        case queued(jobID: UUID, estimatedStart: Date?)    // audits
        case rejected(Rejection)
    }
    public enum Rejection: Codable, Sendable {
        case staleBasis(changedSections: [String])         // verifyDocument: doc or code moved
        case findingChanged(currentState: FindingState)
        case reasonRequired
        case notAllowed, rateLimited, providerNotConsented
    }
}
```

**Core DTOs** (in `KnowledgeModels`, shared with REST and MCP):

```swift
/// How a fact was derived. Every derived DTO carries one, per the ideas.more.md principle
/// that the knowledge database is derived, explainable and rebuildable.
public enum Derivation: Codable, Sendable, Hashable {
    case deterministic(rule: String)                        // "link-target-missing"
    case heuristic(rule: String, confidence: Double)
    case aiHypothesis(model: String, promptVersion: String, analysedHash: ContentHash, at: Date)
    case human(actor: String, device: String?, at: Date)    // "David · iPad"
}

public enum FindingState: String, Codable, Sendable {
    case suspected, confirmed, historical, intentionalException, dismissed, verifiedCorrect
}

public struct DocumentMeta: Codable, Sendable, Identifiable {
    public var id: DocID
    public var repo: RepoID
    public var path: String
    public var title: String
    public var intent: String            // architecture, adr, investigation, plan, agentInstructions…
    public var lifecycle: String         // draft, active, needsReview, superseded, archived
    public var authority: Authority      // authoritative, competing, proposed, historical, unknown
    public var supersededBy: DocID?
    public var supersedes: [DocID]
    public var age: DateInterval?        // the three concepts are never conflated:
    public var freshness: Score?         //   age, freshness, validity
    public var validity: Score?
    public var lastVerified: Verification?
    public var summary: Summary?         // carries its own Derivation (usually aiHypothesis)
    public var bodyHash: ContentHash
    public var openFindingCount: Int
    public var modifiedAt: Date
    public var branchState: BranchState? // "only in feature/can-v2", "modified locally"
}

public struct RenderContext: Codable, Sendable {
    public var bodyHash: ContentHash
    public var links: [LinkResolution]       // keyed by source range in the Markdown
    public var headings: [HeadingAnchor]
    public var annotations: [RangeAnnotation] // findings and claims, by source range
    public var diagrams: [DiagramAsset]       // block index → light/dark PDF blob hashes, size
    public var images: [ImageAsset]           // src → blob hash, pixel size, cached?
    public var frontmatter: [String: String]
}
public struct LinkResolution: Codable, Sendable {
    public var range: SourceRange
    public var target: Target
    public enum Target: Codable, Sendable {
        case document(DocID, anchor: String?)
        case sourceFile(path: String, lines: ClosedRange<Int>?)   // opens an evidence excerpt
        case external(URL)
        case broken(reason: String, derivation: Derivation)
    }
}
```

`Finding`, `Evidence`, `TimelineEvent`, `GraphNeighbourhood`, `SystemPage`, `Decision`, `Idea`, `SemanticChangeReport`, `HealthSummary`, `HealthDigest`, `AgentSessionSnapshot` and `InboxItem` follow the same pattern. Each has a stable ID, a `Derivation`, evidence references (`EvidenceRef { kind: sourceRange | commit | docSection | test | humanVerification, ref, stillValid: Bool? }`) and `asOf`. Their schemas are owned by the core data-model design. The companion just mirrors them.

---

## 5. On-device storage (iOS / iPadOS)

### 5.1 Store

- **SQLite via GRDB.swift** (an existing, widely used library with FTS5 support, `DatabasePool` WAL concurrency and `ValueObservation` for SwiftUI). If the Mac picks GRDB too, we share migration tooling. If the Mac uses raw SQLite, the iOS side still uses GRDB, since it is independent.
  - Rejected: **SwiftData**, because it has no FTS5, gives less control over keyset pagination and migrations, and the cache is disposable, so we gain nothing from its persistence model.
- **Location:** the App Group container (`group.com.example.repoatlas`), shared with the widget extension, the Notification Service Extension and the App Intents extension. The DB is `Companion.sqlite` and the blobs are in `Blobs/ab/cd/<sha256>`, both `isExcludedFromBackup = true`. **It is a cache, rebuildable from the Mac**, so it never consumes the user's iCloud Backup.
- **Data protection:** `NSFileProtectionCompleteUntilFirstUserAuthentication` by default, so widgets, background refresh and the NSE work while the device is locked. Setting **"Protect cached documentation while locked"** switches to `.complete`. In that mode lock-screen widgets show "Unlock to view" and notifications stay generic. The trade-off is explained in the setting's footer.
- **Optional App Lock** (Face ID / Touch ID / passcode via LocalAuthentication) for people who read client repos on a shared iPad. It gates the UI only.

### 5.2 Schema (abridged)

```sql
sources(mac_id PK, name, pinned_fp, last_seen_lan, last_seen_away, protocol_major, capabilities)
repos(mac_id, repo_id, alias, allowed, away_enabled, pinned, PRIMARY KEY(mac_id, repo_id))
cursors(mac_id, repo_id, view, index_epoch, seq, last_sync_at, channel)   -- per channel
doc_meta(...), render_context(body_hash PK, json), findings(...), timeline_events(...),
decisions(...), ideas(...), systems(...), health(...), digests(...), change_reports(...),
agent_sessions(...), inbox_items(...)
blobs(hash PK, bytes, kind, last_access, pin_refcount)
outbox(command_id PK, json, created_at, attempts, channel_preference, status)
bookmarks(doc_id, mac_id, repo_id, created_at)
read_positions(doc_id, anchor, fraction, updated_at)     -- also drives Handoff
fts_docs USING fts5(title, headings, body, path, content='', tokenize='unicode61 remove_diacritics 2')
```

### 5.3 Caps and eviction

| Setting | Default | Range |
|---------|---------|-------|
| Total cache cap | **1 GB** | 250 MB to 10 GB, or "No limit" |
| Per-repo Away image budget | 25 MB | 0 to 200 MB (set on the Mac) |
| Timeline retention for unpinned repos | 180 days | — |

**Eviction order** (LRU, run after each sync and on `UIApplication.didReceiveMemoryWarning` plus a low-storage check): (1) unpinned images and diagrams, (2) unpinned bodies not read for 30 days, (3) unpinned timeline older than 90 days, (4) line diffs and excerpts. **Never evicted:** metadata, findings, health and digests for allowed repos (they are tiny and they *are* the app), anything pinned, and the outbox. If pinned content alone exceeds the cap, the app shows "Pinned repos use 1.4 GB of your 1 GB limit", offering to raise the limit or unpin.

**Pinned repos for offline reading:** pin (a swipe action or the repo menu) gives a full body, image and diagram download. On iOS 26 this runs as a **`BGContinuedProcessingTask`** so a 300 MB repo finishes even if the user leaves the app, with system progress UI (verify API details). If unavailable, it runs in the foreground with progress.

Storage settings show the per-repo breakdown as a simple bar plus a list, and **Clear cache for this Mac** (which keeps pairing).

---

## 6. Live updates

### 6.1 On the LAN (foreground)

- After `subscribe`, the Mac pushes **`changesAvailable(view, upTo:)` hints**, never data, coalesced to at most one every 500 ms per view. The client pulls `changes`. Hints keep the server simple and the client in control of bandwidth.
- `indexState` drives a subtle progress line under the navigation bar ("Studio is indexing Telltale · 42%"). Content stays readable throughout.
- **The open document live-reloads in place** when its body hash changes. Scroll position is preserved by anchor, changed sections pulse once (Reduce Motion: a static highlight instead), and a toast reads "Updated 3 sections · Show changes".
- **Background:** iOS suspends us, so there is no persistent socket. `BGAppRefreshTask` (opportunistic, system-scheduled) does a quick LAN delta if a paired Mac answers within 2 s, otherwise a CloudKit fetch if Away is on. We don't fight the OS.

### 6.2 Away: CloudKit subscriptions and notifications

- iOS registers a **`CKDatabaseSubscription`** on the private DB (silent, `shouldSendContentAvailable = true`), which triggers a CKSyncEngine fetch so widgets refresh.
- **Important-issue alerts:** the Mac writes an encrypted `Alert` record into the device's zone. iOS has a **`CKQuerySubscription`** on record type `Alert` with `NotificationInfo(alertBody: "New documentation alert", shouldSendMutableContent: true, soundName: "default")`. Our **Notification Service Extension** fetches the referenced record, decrypts it with the device key (shared Keychain group) and rewrites the visible text, for example "Telltale · ENGINE_ARCHITECTURE.md (authoritative) now references deleted code". **Neither Apple nor APNs ever sees plaintext.** If the NSE times out (~30 s), the generic text shows and the app decrypts on open. *(Verify: that `shouldSendMutableContent` on CloudKit subscriptions triggers the NSE, and query-subscription support in custom zones of the private DB. Fallback: silent push → background fetch → local notification, which is less reliable because silent pushes are throttled.)*
- **What counts as important** (decided on the Mac, filtered by A7 preferences): a high-severity finding on an **authoritative** doc; a previously verified claim or doc losing its evidence (lockfile divergence); an agent session ending with documentation debt ("8 source files changed, IMPLEMENTATION_PLAN.md not updated"); an agent proposing something previously **rejected** in the Decision Explorer; a duplicate burst (3 or more new overlapping docs). There is a hard limit of **5 alerts per repo per day**; the rest roll into the digest. Notifications use `threadIdentifier = repoID` for grouping and `interruptionLevel = .passive` except for authoritative-doc breaks (`.active`). Nothing is ever `.timeSensitive`, because documentation is not urgent.
- **The daily health summary:** the Mac composes a `HealthDigest` at the user's chosen time (default 08:30 local) per repo, then one notification: "3 repos · 2 need you · Telltale 87 (−2)". Tapping opens Today. It requires the Mac to be awake at that time. Otherwise it is composed at next wake and labelled "Summary for Thu, prepared 10:12". Over the LAN only (no Away), the digest appears in Today on next connect, but there is no notification. The setting says so.

### 6.3 Live Activity for agent sessions (v1.1, opt-in, best effort)

- **What it shows** (lock screen and Dynamic Island): the agent name ("Claude Code"), repo, elapsed time (`Text(timerInterval:)`, which updates itself with no pushes), and a doc tally (+3 created · ~2 updated · 1 warning). When the session ends: "Session finished · 1 issue · View".
- **The constraint, stated honestly:** remote Live Activity updates (ActivityKit push tokens) need an APNs provider, which is our own server, and we refuse to run one. So updates come from (a) the live LAN connection while the app is running or recently backgrounded, and (b) silent CloudKit pushes when the Mac updates the `AgentSession` record. Those are throttled by iOS, so expect updates every few minutes at best. We set `staleDate` to now + 10 min so the system greys it as stale rather than lying, and the content shows "updated 6 min ago".
- **Started** by the phone (`Activity.request`) when it learns of a session start while in the foreground or via a background fetch, only if the user enabled "Show agent sessions as Live Activities" for that repo. It ends on the session-end event, or automatically at the system's maximum duration.
- Rejected: an always-on Live Activity for repo health. It is not an event with a beginning and an end, so it is the wrong tool. Health belongs in widgets.

---

## 7. iPad UI

### 7.1 Structure

- **`NavigationSplitView` with 3 columns:** Sidebar (sources, repos, sections, pinned) → Content (list) → Detail (Reader or knowledge page), plus a trailing **`.inspector`** (Outline, Info and provenance, Connections, History, Findings) that is collapsible (⌥⌘I).
- **The window is a Liquid Glass sidebar and toolbar over a calm, paper-like reading surface.** Glass is for chrome, never behind body text (consistent with Kenji's system).
- **Stage Manager and the iPadOS 26 windowing system:** `WindowGroup(for: DocRef.self)` so any doc opens in its own resizable window ("Open in New Window" from the context menu, or drag a row to the screen edge). State restoration uses `@SceneStorage` (selected section, doc and anchor). The layout adapts: under ~700 pt wide it collapses to two columns, and under ~500 pt to the iPhone-style stack.
- **Split View / Slide Over:** fully supported through the same size-class adaptation. The classic pairing is the reader next to Xcode-on-iPad-free tools such as Notes or Mail, or next to a terminal app connected to the Mac.
- **The iPadOS 26 menu bar:** populated via SwiftUI `.commands`. File (Open on Mac, Pin for Offline), Edit (Find…), View (sections, inspector, text size, reading mode), Go (Back, Forward, Quick Open), Repository (switch repo, sync), Window.
- **Pointer:** hover effects on rows and chips; link hover shows a preview popover after 0.5 s (the same content as the long-press preview); a right-click context menu everywhere; `.pointerStyle` link cursor on resolvable links.
- **Drag and drop:** dragging a doc yields a `repoatlas://` URL plus its title as text (pasteable into notes). Dropping a doc onto another window opens it there. Repo content files are never exported via drag; only the link is.
- **Apple Pencil: none, by decision.** A reader shouldn't grow a second, unsynced annotation store, and finding triage is better as explicit buttons. Pencil works as a pointer and Scribble works in search, both automatically.

### 7.2 Keyboard shortcuts

| Shortcut | Action |
|----------|--------|
| ⌘1 … ⌘6 | Today, Systems, Decisions, Library, Findings, Activity |
| ⌘K or ⌘⇧O | Quick Open (docs, systems, decisions; fuzzy) |
| ⌘F / ⌘G / ⌘⇧G | Find in page / next / previous |
| ⌘⌥F | Search everywhere |
| ⌘[ / ⌘] | Back / Forward |
| ⌘↑ / ⌘↓ | Previous / next document in list |
| Space / ⇧Space | Page down / up in the reader |
| ⌘+ / ⌘− / ⌘0 | Text size relative to Dynamic Type / reset |
| ⌘⇧R | Reading mode |
| ⌥⌘I | Toggle inspector |
| ⌘⇧T | Table of contents popover |
| ⌘R | Sync now |
| ⌘⇧M | Open on Mac |
| ⌘D | Bookmark |
| C / I / X / V (in Findings, with a selection) | Confirm / Intentional exception / Dismiss / Verified correct, each with a confirmation sheet for the reason |
| ⌘. | Cancel search or Ask |

### 7.3 iPad wireframes

**Home (Today), landscape, 3 columns:**

```
┌───────────────┬────────────────────────────────┬────────────────────────────────────────────────┐
│ ◉ Studio  LIVE│ Today              Telltale ▾  │  Daily summary · Fri 13 Nov · 08:30            │
│───────────────│────────────────────────────────│                                                │
│ TODAY         │ ┌────────────────────────────┐ │  Telltale is healthy, but the authoritative    │
│ ▸ Today       │ │  87  ◔  Healthy   ▁▂▃▅▆▆▇  │ │  engine architecture lost evidence overnight.  │
│               │ │  −2 since yesterday  Why?  │ │                                                │
│ KNOWLEDGE     │ └────────────────────────────┘ │  ● Needs you (2)                               │
│ ▸ Systems     │ NEEDS YOU                    2 │   ENGINE_ARCHITECTURE.md references deleted    │
│ ▸ Decisions   │ ● ENGINE_ARCHITECTURE.md       │   trim_gateway.cpp  · deterministic            │
│ ▸ Ideas       │   refs deleted code · High     │   CAN_PROTOCOL.md: 2 claims lost evidence      │
│ ▸ Plans       │ ● CAN_PROTOCOL.md              │                                                │
│ ▸ Start here  │   2 claims lost evidence       │  ◆ Agent activity                              │
│               │ INBOX                        4 │   Claude Code · 2 sessions · +3 docs ~5 docs   │
│ LIBRARY       │ ○ TRIM_INVESTIGATION_2.md      │   1 plan not updated after 8 source changes    │
│ ▸ Documents   │   new · looks like investigation│                                               │
│ ▸ Bookmarks   │ AGENT SESSIONS                 │  ◇ Knowledge changes                           │
│ ▸ Pinned      │ ◆ Claude Code · running 23m    │   ENGINE_ARCHITECTURE: polling → event-driven  │
│               │   +2 docs ~1 doc               │   (semantic change report ›)                   │
│ HEALTH        │ RECENT KNOWLEDGE CHANGES       │                                                │
│ ▸ Findings  12│ ◇ Engine Trim: decision added  │  Score breakdown: Coverage 82 · Consistency 91 │
│ ▸ Activity    │ ◇ CAN Decoder: 3 docs changed  │  Traceability 74 · Authority 88  (why ›)       │
│───────────────│                                │                                                │
│ ⚲ Search  ⌘K  │                                │  as of 14:02 · from Studio                     │
└───────────────┴────────────────────────────────┴────────────────────────────────────────────────┘
```

**Document list (Library):**

```
┌───────────────┬────────────────────────────────┬────────────────────────────────────────────────┐
│ …sidebar…     │ Documents  148      ⌕  ⚙ ▾     │                                                │
│               │ [All][Authoritative][Stale]    │       (select a document)                      │
│               │ [Investigations][Plans][Drafts]│                                                │
│               │ Sort: Recently changed ▾       │                                                │
│               │────────────────────────────────│                                                │
│               │ ★ ENGINE_ARCHITECTURE.md       │                                                │
│               │   Architecture · Authoritative │                                                │
│               │   Fresh 64 · verified 3 wk ● 1 │                                                │
│               │ ─────────────────────────────  │                                                │
│               │   CAN_PROTOCOL.md              │                                                │
│               │   Specification · Active       │                                                │
│               │   Fresh 41 · never verified ●2 │                                                │
│               │ ─────────────────────────────  │                                                │
│               │   architecture-final-v2.md     │                                                │
│               │   Superseded → ENGINE_ARCH…    │                                                │
│               │ ─────────────────────────────  │                                                │
│               │ ⎇ TRIM_V2_PLAN.md              │                                                │
│               │   Plan · only in feature/trim  │                                                │
└───────────────┴────────────────────────────────┴────────────────────────────────────────────────┘
  Toggle: [List ▤ | Cards ▦]  (knowledge cards from ideas.md §9; cards are the default on iPad)
```

**Reader with inspector (sidebar hidden, which is the most common reading layout):**

```
┌──────────────────────────────────────────────────────────────────┬────────────────────────────┐
│ ‹ Documents   ENGINE_ARCHITECTURE.md          ⌕  ☆  ⇪  ⋯  ◫     │ [Outline|Info|Links|Hist|●]│
│──────────────────────────────────────────────────────────────────│────────────────────────────│
│  ┌─ Authoritative · Architecture · Active ───────────────────┐   │ OUTLINE                    │
│  │ Fresh 64 · Valid ? · Verified 23 Oct against a83f21d      │   │  1 Overview                │
│  │ Supersedes OLD_ENGINE_ARCHITECTURE.md                     │   │ ▸2 Control flow     ◀ you  │
│  └───────────────────────────────────────────────────────────┘   │  3 Telemetry               │
│                                                                  │  4 Trim interface    ●     │
│   Engine Architecture                                            │  5 Open questions          │
│                                                                  │                            │
│   2 Control flow                                                 │ INFO                       │
│   The controller receives trim commands from the helm and…       │  Intent: architecture      │
│                                                                  │   (heuristic 0.9)          │
│ ● The gateway forwards position frames via trim_gateway.cpp,     │  Created by agent · 12 Oct │
│   which polls at 10 Hz.        ← finding: file deleted 12 Nov    │  Authority: authoritative  │
│                                                                  │   (frontmatter + inbound   │
│   ┌──────────── diagram (pre-rendered on Mac) ──────────────┐    │    links 14)               │
│   │   [Helm] ──► [Controller] ──► [Gateway] ──► CAN         │    │                            │
│   └─────────────────────────────────────────────────────────┘    │ [ Verify… ] [ Open on Mac ]│
│                                                                  │ [ Ask Mac to audit ]       │
│  ⌕ Find: "gateway"  3 of 7  ‹ ›                         Done     │ as of 14:02 · Studio       │
└──────────────────────────────────────────────────────────────────┴────────────────────────────┘
```

**Findings (triage):**

```
┌───────────────┬────────────────────────────────┬────────────────────────────────────────────────┐
│ …sidebar…     │ Findings  12          ⌕  ▾     │ Incorrect file reference          High ●       │
│               │ [Open][Suspected][Exceptions]  │ ENGINE_ARCHITECTURE.md › Control flow          │
│               │ Origin: [All|Deterministic|AI] │                                                │
│               │────────────────────────────────│ The document references trim_gateway.cpp,     │
│               │ ● High · refs deleted code     │ deleted in 9c1e44b (12 Nov, Claude Code        │
│               │   ENGINE_ARCHITECTURE.md       │ session).                                      │
│               │   deterministic                │                                                │
│               │ ● Med · 2 claims lost evidence │ Derivation: deterministic · link-target-missing│
│               │   CAN_PROTOCOL.md              │                                                │
│               │ ◌ Med · possible contradiction │ EVIDENCE                                       │
│               │   TRIM.md vs TRIM_V2.md        │  ▸ commit 9c1e44b  delete src/trim_gateway.cpp │
│               │   AI hypothesis · on-device    │  ▸ ENGINE_ARCHITECTURE.md L42–L47 (excerpt)    │
│               │ ○ Low · orphaned doc           │                                                │
│               │   SESSION_NOTES_0412.md        │ ┌────────────────────────────────────────────┐ │
│               │                                │ │ Confirm  ·  Intentional…  ·  Historical    │ │
│               │                                │ │ Dismiss… ·  Verified correct               │ │
│               │                                │ └────────────────────────────────────────────┘ │
│               │                                │ ⏳ Pending: will apply when Studio connects    │
└───────────────┴────────────────────────────────┴────────────────────────────────────────────────┘
```

**Timeline (Activity):**

```
┌───────────────┬────────────────────────────────┬────────────────────────────────────────────────┐
│ …sidebar…     │ Activity   [Timeline|Sessions| │ Semantic change report                         │
│               │            Not in main]        │ ENGINE_ARCHITECTURE.md · a83f21d → 9c1e44b     │
│               │ ▁▂▁▃▇▅▂▁▁▂▆▃  heatmap (30 d)   │                                                │
│               │────────────────────────────────│  + Added · New subsystem                       │
│               │ TODAY · 13 NOV                 │    Independent telemetry processing service.   │
│               │ ◆ Claude Code session 14:10    │  ~ Changed · Communication model               │
│               │   +2 ~1  · 1 warning           │    Polling → event-driven.                     │
│               │ ◇ ENGINE_ARCHITECTURE.md       │  − Removed · Legacy telemetry gateway          │
│               │   3 sections changed · report ›│                                                │
│               │ ◇ README.md install updated    │  AI hypothesis · Apple on-device · prompt v3   │
│               │ 12 NOV                         │  Based on section diff (deterministic) ›       │
│               │ ✚ SMARTCRAFT.md created        │                                                │
│               │ ✚ CAN_CAPTURE_ANALYSIS.md      │  [ Show line diff ]  (LAN only)                │
│               │ − PROTOCOL_NOTES.md 2 sections │                                                │
└───────────────┴────────────────────────────────┴────────────────────────────────────────────────┘
```

**Connection state.** It is always visible as a small glass pill at the bottom of the sidebar, and in the iPhone `tabViewBottomAccessory`:

```
 ◉ Studio · LIVE              (green dot; tap for details)
 ◐ Studio · AWAY · 2 h ago    (iCloud snapshot)
 ○ Studio · OFFLINE · 3 Nov   (cached; amber after 24 h, red-outlined after 7 d)
 ⟳ Studio · syncing 34/148
 ⚠ Update RepoAtlas on Studio (protocol 2 required)
```

---

## 8. iPhone UI

### 8.1 Tabs and navigation

An iOS 26 `TabView` with the Liquid Glass tab bar, `.tabBarMinimizeBehavior(.onScrollDown)` for reading, and a **`Tab(role: .search)`** that renders as the separate trailing search button.

| Tab | Content | Why it's a tab |
|-----|---------|----------------|
| **Today** | Health card, digest, **Needs you** (findings plus inbox = the attention queue), agent sessions, recent knowledge changes | The phone's job is "what changed, what needs me". Findings live here because triage is a Today activity. The full Findings list is one tap away ("All findings ›"). |
| **Knowledge** | Systems · Decisions · Ideas · Plans · Investigations · Specs · Start here | The knowledge-first interface from ideas.more.md, which is best on a phone because pages are summaries. |
| **Library** | Documents (filters, cards or list), Bookmarks, Pinned | Classic browse, kept because a reader must let you find "that file". |
| **Activity** | Timeline · Sessions · Not in main | Time-ordered views together. |
| **Search** (role) | Local FTS instantly, then "On Studio" results, then Ask | System-standard placement. |

- **Repo switching:** `.toolbarTitleMenu` on every tab's navigation title ("Telltale ▾") lists repos grouped by Mac, with "All repos" for Today and Findings.
- **The connection pill** sits in `.tabViewBottomAccessory` (iOS 26), so it is always visible and collapses with the tab bar.
- Navigation uses `NavigationStack` per tab with typed `navigationDestination(for:)` routes. Deep links (`repoatlas://doc/<mac>/<repo>/<doc>#anchor`) are shared by Handoff, Spotlight, widgets, notifications and Shortcuts.

### 8.2 iPhone wireframes

```
 HOME (Today)                    DOCUMENT LIST (Library)          READER
┌──────────────────────────┐    ┌──────────────────────────┐     ┌──────────────────────────┐
│ Today          Telltale ▾│    │ Documents      Telltale ▾│     │ ‹         ☆   ⌕   ≡   ⋯  │
│┌────────────────────────┐│    │ ⌕ Filter                 │     │┌Authoritative · Active ─┐│
││ 87 ◔ Healthy   ▁▃▅▆▇   ││    │[All][Auth][Stale][Plans]›│     ││Fresh 64 · verified 3 wk││
││ −2 · Why?              ││    │──────────────────────────│     │└────────────────────────┘│
│└────────────────────────┘│    │★ ENGINE_ARCHITECTURE.md  │     │ Engine Architecture      │
│ NEEDS YOU              2 │    │  Architecture · Auth  ● 1│     │                          │
│ ● ENGINE_ARCHITECTURE.md │    │──────────────────────────│     │ 2  Control flow          │
│   refs deleted code  High│    │  CAN_PROTOCOL.md         │     │ The controller receives  │
│ ● CAN_PROTOCOL.md        │    │  Spec · never verified ●2│     │ trim commands from the   │
│   2 claims lost evidence │    │──────────────────────────│     │ helm and…                │
│ INBOX                  4 │    │  architecture-final-v2.md│     │●The gateway forwards     │
│ ○ TRIM_INVESTIGATION_2.md│    │  Superseded → ENGINE_AR… │     │ position frames via      │
│ AGENT                    │    │──────────────────────────│     │ trim_gateway.cpp, which  │
│ ◆ Claude Code · 23m      │    │⎇ TRIM_V2_PLAN.md         │     │ polls at 10 Hz.          │
│   +2 ~1                  │    │  Plan · feature/trim only│     │                          │
│ CHANGES                  │    │                          │     │ ┌──── diagram ─────────┐ │
│ ◇ Engine Trim: decision  │    │                          │     │ │ Helm→Ctrl→Gateway    │ │
│   added                  │    │                          │     │ └──────────────────────┘ │
│  ◉ Studio · LIVE         │    │  ◉ Studio · LIVE         │     │                          │
│ ▣Today ◫Know ▤Lib ⧖Act ⌕ │    │ ▣Today ◫Know ▤Lib ⧖Act ⌕ │     │   (bars minimized)       │
└──────────────────────────┘    └──────────────────────────┘     └──────────────────────────┘
   "Why?" → score breakdown        swipe: ☆ bookmark, ⤓ pin          ≡ = Contents sheet
   (every number explainable)      long-press: preview + menu       ● in margin → finding card
```

```
 FINDINGS                        TIMELINE (Activity)              CONNECTION / PAIRING
┌──────────────────────────┐    ┌──────────────────────────┐     ┌──────────────────────────┐
│ ‹ Today  Findings 12   ▾ │    │ Activity       Telltale ▾│     │                          │
│[Open][Suspected][Except.]│    │[Timeline|Sessions|Not in │     │        ◉ ◉ ◉             │
│──────────────────────────│    │ main]                    │     │   Pair with your Mac     │
│● High                    │    │ ▁▂▁▃▇▅▂▁▁▂▆▃             │     │                          │
│ References deleted code  │    │ TODAY                    │     │ On your Mac, open        │
│ ENGINE_ARCHITECTURE.md   │    │◆ Claude Code 14:10       │     │ RepoAtlas › Settings ›   │
│ deterministic            │    │  +2 ~1 · 1 warning       │     │ Companion › Pair.        │
│──────────────────────────│    │◇ ENGINE_ARCHITECTURE.md  │     │ ┌──────────────────────┐ │
│● Medium                  │    │  3 sections · report ›   │     │ │                      │ │
│ 2 claims lost evidence   │    │◇ README.md · install     │     │ │   [ camera view ]    │ │
│ CAN_PROTOCOL.md          │    │12 NOV                    │     │ │      ┌──────┐        │ │
│──────────────────────────│    │✚ SMARTCRAFT.md           │     │ │      │ QR   │        │ │
│◌ Medium · AI hypothesis  │    │✚ CAN_CAPTURE_ANALYSIS.md │     │ │      └──────┘        │ │
│ Possible contradiction   │    │− PROTOCOL_NOTES.md       │     │ └──────────────────────┘ │
│ TRIM.md ↔ TRIM_V2.md     │    │  2 sections removed      │     │ Enter code instead       │
│                          │    │                          │     │                          │
│ swipe →  Confirm         │    │                          │     │ Your Mac does the work.  │
│ swipe ←  Dismiss…        │    │                          │     │ Nothing is uploaded      │
│                          │    │                          │     │ unless you turn on Away  │
│ ◉ Studio · LIVE          │    │ ◉ Studio · LIVE          │     │ Access.                  │
└──────────────────────────┘    └──────────────────────────┘     └──────────────────────────┘
  tap → detail with evidence      tap event → doc at that commit     after scan: 6-digit code
  + all five state buttons        (time machine: read-only, LAN)     screen (§3.2)
```

**Swipe actions are limited to the two reversible, reason-free states** (Confirm, Verified correct). Exception and Dismiss open a small sheet with a reason field (required for exceptions, so the Mac can tell agents *why* it's intentional). Each triage shows an Undo toast for 5 s before the command leaves the outbox.

---

## 9. Reader quality on iOS

- **The same renderer as the Mac:** the shared `DocRenderer` Swift package (owned with Kenji and Priya) parses with **swift-markdown** (Apple's open-source package) to an AST and lays out native blocks (TextKit 2 text, tables, code blocks, callouts, diagram attachments) using the shared `DesignSystem` type scale. The input is the raw Markdown plus the `RenderContext`. **Parity test:** a golden corpus rendered on macOS and iOS snapshot-compares block structure (not pixels, since metrics differ).
- **Dynamic Type:** every style maps to a text style (`.body`, `.title2`…) with `relativeTo:` and works up to AX5. Code blocks scale too, scrolling horizontally with a "Wrap lines" toggle. Tables scroll horizontally with a sticky first column and an "Open table full screen" option. The reading column is capped at ~70 characters on iPad with generous margins (`readableContentGuide` behaviour).
- **Reading mode** (⌘⇧R, or tap the title): hides the bars, inspector and gutters except finding dots, and offers a serif option (New York) and a line-spacing control. The Liquid Glass chrome fades. Tapping toggles it.
- **Text size** in the reader menu changes size relative to Dynamic Type for this app only, and is remembered per device.
- **Find in page:** a custom find bar (⌘F, ⌘G, ⇧⌘G, a match count, all matches highlighted, the current match emphasised and scrolled to centre). It searches the AST text, so it works across blocks, tables and code. Rejected: `UIFindInteraction`, because it assumes a single text view and our block layout (tables, diagrams, gutters) spans many views. The same `FindController` is used on the Mac.
- **Table of contents:** on iPhone, the **≡ Contents** sheet (medium/large detents) shows the outline with the current section highlighted and a reading-progress bar. On iPad it is the Outline tab of the inspector, or the ⌘⇧T popover. **Heading anchors** are stable (from the sidecar), shared with Handoff and deep links.
- **Document health strip** at the top: lifecycle, authority, freshness, validity, last verified. **If the document is superseded, a prominent banner reads "Superseded by ENGINE_ARCHITECTURE.md. Read current ›"**, because the product exists to stop people trusting outdated knowledge.
- **Findings and claims in the margin:** dots in the leading gutter at paragraph level (from `annotations`). Tapping opens a finding card with evidence and triage buttons. VoiceOver gets a **custom "Findings" rotor** (`accessibilityRotor`) alongside the headings rotor (`.accessibilityAddTraits(.isHeader)`).
- **Links:** doc links open in-app (pushed, with a long-press preview via `contextMenu(menuItems:preview:)`). Source links open an **evidence excerpt** sheet (line range ±20, syntax-highlighted by the shared highlighter, "Open on Mac in editor"). External URLs open in the in-app browser (`SFSafariViewController`) after a domain preview. Broken links render with a dashed underline plus the reason.
- **History and time machine (read-only):** "History" lists revisions from the timeline. Tapping a revision renders that version (LAN: the Mac serves the body at that commit). "Compare" shows the semantic change report first and the line diff second.
- **Performance:** first paint under 100 ms for cached docs up to 50 KB, with incremental layout for 1 MB documents (a `LazyVStack` of blocks, with heights estimated and then measured).
- **Accessibility:** Reduce Transparency switches glass to solid materials, Increase Contrast strengthens finding colours and the health ring, Reduce Motion removes the section pulse, Bold Text is honoured, and severity is never shown by colour alone (shape and text too).

---

## 10. Security

### 10.1 In transit (LAN)

- **TLS 1.3 only, mutual authentication, pinned self-signed certificates** on both sides (SPKI SHA-256). There is no CA and no trust-on-first-use beyond the QR channel.
- **Pairing binds to an out-of-band 256-bit secret** (QR) plus a **SAS confirmation** plus **Mac-side approval**. A device that learns the QR still needs the person at the Mac to click Allow.
- **TLS-PSK rejected:** Network.framework supports PSK only with TLS 1.2 (DTS-confirmed on the Apple developer forums), so there is no TLS 1.3, and there is an open feedback about undetectable PSK failure in Bonjour service mode (FB13548312). Pinned certificates give us TLS 1.3's ECDHE forward secrecy with no custom crypto.
- **Rejected:** a hand-rolled Noise-style handshake over plain TCP with CryptoKit. It is possible, but it is custom crypto, and TLS 1.3 already does it.

### 10.2 Authorisation on the Mac

- **The per-device repo allowlist** is enforced in `CompanionFacade` on **every** request and every change-feed row, not just in `listRepos`.
- The read-only profile means no method in `Method` can mutate anything except the seven commands, each validated (state machine, reason rules, basis checks).
- Limits: at most 4 concurrent sessions, a per-device request rate limit, excerpts capped at ±20 lines, no path traversal (excerpts are resolved from evidence references the index already knows, never from raw paths sent by the client).
- **Advertising only when needed** (paired devices exist or the pairing window is open). The listener only accepts pinned clients outside the pairing window.
- **Audit log:** "David's iPad verified CAN_PROTOCOL.md at 14:22" lands in the Mac's provenance and verification events, visible in the Devices pane.

### 10.3 Away Access encryption (CloudKit)

- **App-level end-to-end encryption.** Every record has plaintext fields only for `kind`, `schema`, `keyEpoch`, `updatedAt` and `seq` (the minimum CKSyncEngine needs), plus `payload: Data` = AES-256-GCM(JSON DTO) with the record ID as associated data. Bodies over 512 KB go in a `CKAsset` holding the encrypted file.
- **Per-repo `SymmetricKey`** (key epoch N) is generated on the Mac. For each authorised device, a `KeyGrant` record = **CryptoKit HPKE** (Curve25519, SHA-256, AES-GCM) sealed to that device's Away public key. The phone unwraps it into its Keychain.
- **Why not `CKRecord.encryptedValues`?** Those keys are account-wide (tied to the user's iCloud Keychain), so we couldn't revoke *one* device, and encryption would vary with the user's Advanced Data Protection setting. Our scheme is E2E regardless of ADP and supports per-device revocation.
- **Revocation** = new epoch, re-encrypt and re-upload (a few MB per repo, done by CKSyncEngine in the background), delete the old grants. Old-epoch records are deleted after re-upload.
- **What Apple can see:** that the user has N records of a few kinds and their sizes and timestamps. It sees no titles, paths, text, finding descriptions or repo names. **Repo names in notifications** are added only by the NSE after on-device decryption.
- **Consent UX (on the Mac, per repo):** Repo Settings → Companion → **Away Access via iCloud**: off by default. Turning it on shows the exact data list ("documents, findings, timeline (90 days), decisions, ideas, health; images: off"), the size estimate, that it is end-to-end encrypted in *your* iCloud, and that it counts against *your* iCloud storage. Turning it off deletes the repo's zone from CloudKit (we tell the user deletion propagates within minutes). **"Confidential" repos cannot enable Away Access without unmarking them first.**

### 10.4 At rest

- iOS: data protection class as in §5.1, keys in the Keychain (`…ThisDeviceOnly`, non-synchronizable, access group shared only with our extensions), optional App Lock, and the cache excluded from backups.
- Mac: companion identity and repo mirror keys in the data-protection Keychain. The device list lives in the app DB (rebuildable? No: **device trust is the one piece of companion state that isn't derived**, so it lives in the Keychain plus a small `devices` table that survives index rebuilds. Rebuilding the index never unpairs devices).

### 10.5 Entitlements and Info.plist

**iOS app:**

```xml
<key>NSLocalNetworkUsageDescription</key>
<string>RepoAtlas connects directly to RepoAtlas on your Mac over your local network to read the documentation it has indexed. Nothing is sent to any other device.</string>
<key>NSBonjourServices</key>
<array><string>_repoatlas._tcp</string></array>
<key>NSCameraUsageDescription</key>
<string>Scan the pairing code shown by RepoAtlas on your Mac.</string>
<key>NSUserActivityTypes</key>
<array><string>com.example.repoatlas.read-document</string>
       <string>com.example.repoatlas.view-knowledge</string></array>
<key>BGTaskSchedulerPermittedIdentifiers</key>
<array><string>com.example.repoatlas.refresh</string>
       <string>com.example.repoatlas.pin-download</string></array>
<key>UIBackgroundModes</key>
<array><string>remote-notification</string><string>fetch</string></array>
```

Capabilities: iCloud (CloudKit, container `iCloud.com.example.repoatlas`), Push Notifications, App Groups, Keychain Sharing (app plus NSE, widgets and intents), and Background Modes. **Multicast Networking entitlement (`com.apple.developer.networking.multicast`): not needed.** We use Bonjour through Network.framework, not raw multicast.

**Mac app:** `NSLocalNetworkUsageDescription` ("RepoAtlas lets the iPhone and iPad you pair read your indexed documentation over your local network.") and `NSBonjourServices` (the same type). Since macOS 15, Mac apps are also subject to Local Network privacy (Apple TN3179), and **registering a Bonjour service requires it**. Sandbox entitlements: `com.apple.security.network.server` and `com.apple.security.network.client`, iCloud/CloudKit (same container), `aps-environment` (to receive Command-record pushes), and Keychain access groups. For Developer ID: a Developer ID provisioning profile with iCloud and push.

**No third-party servers, SDKs, analytics or crash reporters** in the companion. MetricKit is used for on-device diagnostics only, and is shared only if the user sends a report.

---

## 11. Failure modes and their UX

The principle is **never blank, never lying.** Cached content always renders, and its age is always visible.

| Situation | Detection | UX |
|-----------|-----------|----|
| **Mac asleep** | Bonjour gone, or the Sleep Proxy answers; a `goodbye(.macSleeping)` was received earlier | Pill: "Studio went to sleep at 18:42". "Waking…" for up to 8 s if the proxy is present, then Away or Offline. Cached reading continues. Commands go to the outbox: "Will apply when Studio wakes". |
| **Mac app quit** | `goodbye(.macQuitting)` or a connection refusal | "RepoAtlas isn't running on Studio. It normally runs in the menu bar; check it's set to open at login." |
| **Different network** | No Bonjour result, remembered IPs time out | If Away is on: "Away · snapshot 2 h old". If not: "Offline · from 3 Nov". A one-time tip about Away Access and the VPN address option. |
| **Snapshot age** | `cursors.last_sync_at` | It is shown in the pill on every screen, and as "as of …" on Today, findings and health. Neutral under 1 h, grey text 1–24 h, amber over 24 h, an amber banner over 7 d ("This is a week old. Findings may have changed."). |
| **Version mismatch (major)** | `Refusal.incompatibleVersion(needsUpdate:)` | A banner naming *which* device to update, with an App Store link when it is this device. The cache stays readable. Commands are held. |
| **Feature not on the Mac (minor)** | Capabilities | The feature is shown disabled with "Requires RepoAtlas 1.3 on Studio". |
| **Trust revoked** | TLS verify fails, `Refusal.revoked`, or the KeyGrant is missing | The cache for that Mac is wiped, then a full-screen explanation with "Pair again". |
| **Local Network denied** | `NWBrowser` state `.waiting` with a policy-denied error (verify the exact error code; note that DTS says the first browser update can report ready irrespective of status) | A screen showing what was denied, why it's needed, and a button to Settings (`UIApplication.openSettingsURLString`). Away Access still works. |
| **Mac re-indexing / index rebuilt** | `indexState`, or `resetRequired` | "Studio is rebuilding its index (42%)". Old content stays and the swap happens atomically when the manifest sync completes. Unchanged bodies aren't re-downloaded. |
| **Repo removed from Mac or allowlist** | Missing from `listRepos` | The repo is greyed "No longer shared by Studio". Content is kept read-only for 7 days (pinned ones show a delete prompt), then purged. |
| **Mac working copy on another branch** | `view` | No effect: the companion follows the repo's *primary view* by default. The branch picker shows others. |
| **Verify rejected (stale basis)** | `CommandResult.rejected(.staleBasis)` | "CAN_PROTOCOL.md changed after you read it. 2 sections changed: Review them ›" (jumps to the changed sections). |
| **Finding changed meanwhile** | `.findingChanged` | The card refreshes with "Updated on the Mac: now Confirmed. Your change wasn't applied." |
| **iCloud signed out / CloudKit unavailable** | `CKAccountStatus` | Away is disabled with a reason. The LAN works normally. |
| **User's iCloud full** | `CKError.quotaExceeded` (on the Mac) | The Mac notifies: "Away Access paused for Telltale: iCloud storage full". The phone shows the snapshot age growing, with the reason. |
| **Device storage low** | Write failures, or the low-storage check | Aggressive eviction of unpinned content, then a banner. Pinned content is never deleted silently. |
| **Clock skew** | `serverTime` vs local | Relative times use the Mac's clock for Mac-derived events. Skew never affects auth (certificates aren't time-checked beyond validity, which is 10 years). |

---

## 12. System integration

### 12.1 Widgets (WidgetKit)

They read only from the App Group SQLite, are refreshed via `WidgetCenter.shared.reloadTimelines(ofKind:)` after each sync, and use `.privacySensitive()` on doc titles so they are redacted on the lock screen while the device is locked.

| Family | Content |
|--------|---------|
| systemSmall | Health ring (87), trend arrow, "2 need you", repo alias, "as of 14:02" |
| systemMedium | Ring plus the top 3 attention items (tapping deep-links to each) |
| systemLarge (iPad) | Daily digest: 3 repos with scores, attention items, agent session summary |
| accessoryCircular | Gauge with the score |
| accessoryRectangular | "Telltale 87 · 2 high · 14:02" |
| accessoryInline | "Telltale 87 ▾2" |

It is configurable per repo via an `AppIntentConfiguration` (repo picker), and the score breakdown is a tap away. **No interactive triage buttons in widgets.** Triage needs evidence on screen, and a one-tap "Dismiss" from the lock screen would invite unthinking dismissal.

### 12.2 Handoff (both ways)

- **Mac → iPhone/iPad:** the Mac reader publishes an `NSUserActivity` (`com.example.repoatlas.read-document`, `isEligibleForHandoff = true`, `userInfo = {macID, repoID, docID, view, anchor}`, `targetContentIdentifier` = the deep link). The iOS app continues by opening the doc from cache, or by fetching it over the LAN or Away. **If the repo isn't allowed for this device, it shows "This repository isn't shared with this iPad", and nothing leaks** (userInfo carries IDs only).
- **iPhone/iPad → Mac:** the same activity type with the current anchor, kept current as you scroll (debounced 1 s). The Mac opens the doc in the main window at that heading. Also available: the explicit **Open on Mac** command over the LAN (A6), which works even when Handoff's Bluetooth proximity doesn't.
- Requirements: the same Team ID across the Mac (App Store or Developer ID) and iOS apps, the same iCloud account, and Bluetooth and Wi-Fi on. This is standard Handoff.

### 12.3 Spotlight

- `CSSearchableIndex.default()` items for cached docs (title, summary, intent, path, repo alias as `contentDescription` and keywords), plus systems and decisions. `domainIdentifier = "<macID>/<repoID>"` so unpairing, revoking or removing a repo calls `deleteSearchableItems(withDomainIdentifiers:)`.
- **Per-repo setting, "Show in Spotlight & Siri Suggestions"**: by default titles and summaries only, and body text only for pinned repos. It is off for Confidential repos. Everything stays on the device.
- Entities adopt **`IndexedEntity`** (App Intents) so Spotlight results are actionable and the same entities back Shortcuts.

### 12.4 Shortcuts / App Intents

| Intent | Returns or does | Notes |
|--------|-----------------|-------|
| Get Repository Health | `RepoHealthEntity` (score, counts, asOf) | Enables automations ("if Telltale < 70, remind me") |
| Get Daily Summary | Text plus entity | For a morning Shortcut |
| Find Documents | `[DocumentEntity]` from local FTS | Works offline |
| Open Document / Open System / Open Decision | Opens the app | `OpenIntent` |
| List Findings Needing Attention | `[FindingEntity]` | Read-only |
| Ask Mac to Audit | Queues A5 | Needs the LAN, or Away with commands. Returns "Queued on Studio" |
| Open on Mac | A6 | LAN only |

There are **no triage intents.** Same reasoning as widgets: it needs eyes on the evidence. These intents also make the companion usable by Siri and Apple Intelligence on iPhone *through App Intents* without us running any AI on the phone.

---

## 13. Knowledge-first surfaces on the companion

These are the views ideas.more.md asks for, and a phone is the ideal place to *read* them. All of them are read-only and all are composed on the Mac.

### 13.1 System (subsystem) page, which doubles as the memory capsule

```
┌──────────────────────────┐
│ ‹ Systems                │
│ Engine Trim              │
│ Implemented · Subsystem  │
│ 12 docs · 8 source files │
│──────────────────────────│
│ OVERVIEW                 │
│ Controls engine trim     │
│ positioning and exposes  │
│ trim state to the helm.  │
│ AI summary · on-device ⓘ │
│──────────────────────────│
│ HEALTH                   │
│ Coverage Good · Fresh-   │
│ ness Review · Conflicts 1│
│──────────────────────────│
│ IMPORTANT DECISIONS    2 │
│ ▸ Use SmartCraft trim    │
│   position messages      │
│ ▸ Control interface      │
│   independent of gateway │
│ OUTSTANDING QUESTIONS  2 │
│ ▸ Is calibration         │
│   persisted?             │
│ IDEAS (deferred)       1 │
│ ▸ Event subscriptions    │
│ KNOWLEDGE                │
│ 3 architecture · 2 specs │
│ 4 investigations · 3 plan│
│ RECENT CHANGES        ›  │
│ CONNECTIONS (1 hop)   ›  │
│ [ Share capsule… ]       │
└──────────────────────────┘
```

- **Share capsule** exports the compact context package (Markdown) through the share sheet. This is an explicit user export, so it is allowed. Typical use: pasting into an agent on another machine.
- **Connections:** a list grouped by relationship type with confidence chips (**Direct**, **Structural**, **Semantic · AI**), per ideas.md §8. On iPad there is also a small radial 1-hop graph drawn with SwiftUI `Canvas` (≤ 30 nodes). **There is no full force-directed graph on the companion.** It is unreadable at phone scale and the Mac owns graph exploration.

### 13.2 Decision Explorer and decision page

- Browse by subsystem, date, status (proposed, accepted, superseded, rejected) and "reasoning still valid?". A decision page shows the statement, date, origin (ADR, commit message, investigation §), alternatives considered (**rejected ones with their reasons**), assumptions with evidence status, related implementation, and a decision tree view (an indented outline on iPhone, a horizontal tree on iPad).
- "Previously rejected" warnings that the Mac raised against agents appear in Activity → Sessions, linked to the decision.

### 13.3 Idea Registry

- Filters: proposed · alternative · rejected · deferred · abandoned. The card shows origin, original reasoning, alternatives, why deferred, related implementation and **revisit condition**. If the Mac detects that a revisit condition may now hold (an AI hypothesis, labelled), the idea appears in Today under "Worth revisiting".

### 13.4 Semantic Change Reports

- Shown in Activity and in a doc's History: Added, Changed and Removed concept items, each linking to the sections, with the derivation ("AI hypothesis · on-device · prompt v3, based on a deterministic section diff"). "Show line diff" is LAN only. On iPhone, the report is the default and the line diff is a secondary, horizontally scrollable view.

### 13.5 Daily health summary and quality benchmark

- The Today header card, plus a full "Report" (discoverability, coverage, consistency, traceability, completeness, maintainability, authority), **each with a "Why" sheet listing its contributing evidence** (for example "Traceability 74: 41 of 55 claims link to implementation"). It satisfies "every score explainable" on a 6-inch screen.

### 13.6 Start here (onboarding and handover)

- The Mac's "Understand this repository" output as a readable guide: what it does, major systems, read-first list, active work, weak areas, abandoned docs. Knowledge handover for a subsystem appears as a section on its System page. This is perfect phone reading before you sit down at an unfamiliar codebase.

---

## 14. Mac-side companion service (requirements for Priya and Mara)

1. **`CompanionServer`** runs inside the always-running indexer process (menu bar resident), not a window. It uses `ProcessInfo.beginActivity(options: .userInitiatedAllowingIdleSystemSleep, reason: "Serving companion")` only while a session is active, which avoids App Nap but never blocks system sleep.
2. **`ChangeFeed`** table and **`indexEpoch`** as in §4.5, consumed by both the LAN server and `CloudMirrorWriter` (CKSyncEngine). It is also useful for REST long-polling.
3. **`CompanionFacade`** over `KnowledgeService`: the allowlist, the read-only profile, the command validation state machine, and provenance stamping (`Derivation.human(actor:device:at:)`).
4. **`DiagramPrerenderer`**: renders diagram blocks to light and dark vector PDF blobs at index time (whatever Mermaid strategy the Mac uses for itself), keyed by block content hash.
5. **Settings → Companion pane:** Pair…, the Devices list (last seen, channel, allowed repos, Away grants, Revoke), the per-repo Away Access toggle with the data list and size, the "Advertise on local network" status, and the address list for manual or VPN use.
6. **Menu bar extra:** a small device row ("iPad · connected") and "Pair iPhone or iPad…".
7. **Sleep and wake hooks:** before sleep, send `goodbye(.macSleeping)` and flush the CloudKit mirror. On wake, re-advertise, publish any missed digest, and process the CloudKit command zone.

---

## 15. Milestones and acceptance criteria (companion track)

| Milestone | Contents | Acceptance criteria |
|-----------|----------|---------------------|
| **C0 · Spike (1 week)** | Identity generation, pinned mutual TLS 1.3 over NWListener/NWBrowser with `includePeerToPeer`, framer, Hello. Evaluate the WWDC25 `NetworkConnection` API for verify-block support. | iPhone ↔ Mac connect on the same Wi-Fi *and* with Wi-Fi off-network (AWDL). A wrong-pin peer is rejected. Measured RTT < 10 ms. |
| **C1 · Reader MVP** | Pairing (QR, SAS, allowlist), manifest and delta sync, the blob store, Today, Library, Reader (shared renderer, TOC, find), Findings (read-only), Timeline, the connection pill, the Offline state. | Pair in < 30 s. A 150-doc repo syncs in < 3 s on the LAN. Cold launch to cached Today < 400 ms. A doc edit on the Mac appears on the phone in < 2 s. Index rebuild on the Mac → the phone re-syncs with **zero** body re-downloads for unchanged docs. Revoke → access fails within 1 s and the cache is wiped on next contact. |
| **C2 · Triage and iPad polish** | Commands A2–A7 with the outbox, idempotency and conflict UX; iPad 3-column, inspector, Stage Manager windows, menu bar, keyboard shortcuts, pointer; Handoff both ways; widgets; Spotlight. | A command sent offline applies exactly once after reconnect (fuzz test with duplicate delivery). Verify with a stale basis is rejected with changed sections listed. Every shortcut works. Handoff opens the same heading within 2 s. |
| **C3 · Away Access** | CKSyncEngine mirror (Mac writer, iOS reader), HPKE key grants, the command zone, alert query subscription plus NSE decryption, the daily digest, key rotation on revoke. | With the Mac asleep, the phone shows a snapshot ≤ the last Mac activity. A CloudKit dashboard inspection shows **no plaintext** titles or paths. Revoking device B leaves device A readable and B unable to decrypt new records. The notification shows the decrypted text when the NSE succeeds and generic text when it fails. |
| **C4 · Knowledge-first and extras** | System, Decision, Idea and Report pages, Start here, Semantic Change Reports, Search on Mac and Ask, the Live Activity (opt-in), App Intents. | Every score and AI item shows its derivation. Ask answers cite sources and are labelled AI. Live Activity shows staleness honestly when updates stop. |

**Testing:** `CompanionProtocol` ships with an in-process `FakeMac` server for unit and UI tests. Golden protocol fixtures are kept per version (a minor-version compatibility matrix in CI). Network chaos tests drop the connection mid-blob, reorder responses, and expire the cursor mid-page. The renderer parity corpus covers macOS and iOS. Accessibility audits use XCUITest `performAccessibilityAudit()`.

---

## 16. Open questions and items to verify

1. *(verify)* Whether the WWDC25 `NetworkConnection` TLS configuration exposes a custom verify block and custom framing. If yes, adopt it and drop the NW* wrappers.
2. *(verify)* The exact steps to create a `SecIdentity` from a swift-certificates-generated cert and key on iOS 26 and macOS 26 (Keychain add, then `kSecClassIdentity` query).
3. *(verify)* That `CKSubscription.NotificationInfo.shouldSendMutableContent` triggers our NSE for CloudKit pushes, and `CKQuerySubscription` behaviour in private-DB custom zones. The fallback is defined in §6.2.
4. *(verify)* The native `CKAsset` size limit (we self-cap at 8 MB, so it's low risk) and per-operation batch limits (CKSyncEngine batches).
5. *(verify)* `BGContinuedProcessingTask` details for pinned downloads on iOS 26.
6. *(verify)* The Local Network denial signal on iOS 26 for `NWBrowser` (DTS notes the first update can say ready regardless).
7. **Product decision:** should bookmarks sync between the user's iPhone and iPad? I'd say no for v1 (local only); revisit with `NSUbiquitousKeyValueStore` (IDs only) if users ask.
8. **Product decision:** Ask while away (queued question → answer arrives later through the CloudKit command zone). It is cheap to add after C3, but I'd hold it until we see whether people want it.

---

*Sources consulted for verification: Apple Developer Forums on TLS 1.3 PSK in Network framework ([thread 688508](https://developer.apple.com/forums/thread/688508), [thread 768961](https://developer.apple.com/forums/thread/768961), [thread 744260](https://developer.apple.com/forums/thread/744260)); WWDC25 session 250 "Use structured concurrency with Network framework" ([video](https://developer.apple.com/videos/play/wwdc2025/250/)); CloudKit data size limits ([Apple reference](https://developer-mdn.apple.com/library/archive/documentation/DataManagement/Conceptual/CloudKitWebServicesReference/PropertyMetrics.html), [forum 756898](https://developer.apple.com/forums/thread/756898)); CKSubscription.NotificationInfo ([Apple docs](https://developer.apple.com/documentation/cloudkit/cksubscription/notificationinfo-swift.class/init(alertbody:alertlocalizationkey:alertlocalizationargs:title:titlelocalizationkey:titlelocalizationargs:subtitle:subtitlelocalizationkey:subtitlelocalizationargs:alertactionlocalizationkey:alertlaunchimage:soundname:desiredkeys:shouldbad-47rj5.md)); Developer ID capabilities ([Apple Developer ID](https://developer.apple.com/support/developer-id)); Local network privacy ([TN3179](https://developer.apple.com/tutorials/data/documentation/technotes/tn3179-understanding-local-network-privacy.md), [forum 770563](https://developer.apple.com/forums/thread/770563)).*
