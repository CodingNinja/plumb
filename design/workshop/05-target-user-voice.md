# 05 · Voice of the User: Jordan Reyes

> Senior indie/startup developer. I vibe-code all day with Claude Code, Codex and Cursor. I have 6 active repos and 400+ AI-generated Markdown files. I'll pay for a tool that fixes this. I'll uninstall one that becomes another inbox I have to maintain.

Workshop date: 2026-11-13. Sources read in full: `design.md`, `ai.md.md`, `ideas.md`, `ideas.more.md`.

---

## 0. The one-paragraph version (read this if nothing else)

My problem isn't that I have too many Markdown files. My problem is that **my agents read them and believe them**. A stale `ARCHITECTURE.md` used to be a cosmetic problem. Now it's an input to every coding session I run, so a wrong doc turns into wrong code at machine speed. The product that wins does three things. It tells me **which doc is true** right now. It **stops my agents creating the 5th copy** of the same doc, and it stops them trusting a dead one. And it gives me a **10-minute morning review** of what they wrote overnight. Everything else (graphs, scores, time machines, simulations) is a nice-to-have that I'll open on a rainy Sunday. Build the first three to Apple Design Award quality and I'll pay on day one.

---

## 1. My day: before and after

### Before (today, a real Tuesday)

| Time | What happens | Cost |
|---|---|---|
| 07:40 | Coffee. I open the `orbit-api` repo. Last night I left Claude Code running a "refactor billing to use the ledger service" task in a worktree. It made 31 commits and left `BILLING_REFACTOR_PLAN.md`, `LEDGER_INVESTIGATION.md`, `MIGRATION_NOTES.md` and `SESSION_SUMMARY_2026-11-12.md` at the repo root, plus `docs/billing/ARCHITECTURE-v2.md`. A `docs/billing/ARCHITECTURE.md` already exists. | I don't read any of them. I skim the code diff instead. |
| 08:15 | I start a new Claude Code session: "add proration to annual plans". It reads `docs/billing/ARCHITECTURE.md`, the old one, which still says invoices are computed in `invoice_builder.ts`. That file was deleted last night. The agent rebuilds a mini invoice builder. | 40 min wasted, plus a revert. |
| 09:30 | I ask "why did we not use Stripe Billing's native proration?" I know we decided this in August. I grep for "proration" and get 23 hits across 9 files, three of which contradict each other. I give up and re-derive it. | 25 min, and the decision is re-litigated. |
| 11:00 | Switch to `helm-ios`. Cursor follows `.cursor/rules/architecture.mdc`, which says "use Combine for state". Six weeks ago `CLAUDE.md` was changed to "use Observation; Combine is banned". The two agents now write different patterns into the same codebase. | I find out in a PR review three days later. |
| 14:00 | A contractor starts on `edge-proxy`. They follow `SETUP.md`, which says `npm install`. The repo moved to pnpm in July. `README.md` says Node 20, `.nvmrc` says 22. | Their first hour, my Slack time, and my credibility. |
| 17:30 | I kick off two overnight agent tasks. I have no idea what documentation they'll leave behind. | Tomorrow's 07:40 problem, compounding. |
| Monthly | "Doc cleanup day": I open the `docs/` folder, feel dread, archive 12 random files based on vibes, and probably archive a real one. | Half a day. Zero confidence. |

### After (same Tuesday, with the app)

| Time | What happens |
|---|---|
| 07:38 | On the couch with my phone. Notification: **"Overnight: 2 agent sessions · 6 docs created · 1 needs you."** I open the companion. The Morning Review card for `orbit-api` says: 4 new root-level docs are session artifacts (investigation, plan, notes, summary). `ARCHITECTURE-v2.md` **overlaps 81% with `docs/billing/ARCHITECTURE.md` and contradicts it on where invoices are computed.** The evidence: v1 references `invoice_builder.ts`, deleted in `c41e9a0`. I tap "Mark session reviewed" and flag the architecture conflict for the Mac. |
| 08:05 | At the Mac, the flagged item sits at the top of the review. I click **"Copy fix prompt"** and paste it into Claude Code. It reads: *"Merge docs/billing/ARCHITECTURE-v2.md into docs/billing/ARCHITECTURE.md. v2 is newer and matches the code (evidence: …). Remove references to invoice_builder.ts. Then delete v2."* The agent does it and the app sees the commit. The finding closes itself with "resolved by `9f2b1d4`". |
| 08:15 | New session: "add proration to annual plans". My SessionStart hook injects 6 lines: *"Authoritative for billing: docs/billing/ARCHITECTURE.md (verified 08:12 today). Do not use: LEDGER_INVESTIGATION.md (investigation, superseded). Prior decision: native Stripe proration REJECTED 2026-08-14, see docs/decisions/0007…"* The agent goes straight to the ledger service and doesn't touch Stripe proration. |
| 09:30 | I type "did we ever decide on proration?" into the app's search, or ask the agent, which calls MCP `find_decisions`. I get one card: **Decision 0007, Rejected Stripe native proration**, with the reasons, the date, the source doc and line range. 15 seconds. |
| 11:00 | Opening `helm-ios` shows an **Agent Context conflict**: `.cursor/rules/architecture.mdc` says Combine and `CLAUDE.md` says Observation is required. It's a high-impact doc conflict, because those two files feed every agent session. Fix prompt copied, Cursor rule fixed, done. |
| 14:00 | The contractor gets a **handover pack** for `edge-proxy`: what to read first, what's stale, and known setup traps. The pnpm/npm and Node 20/22 mismatches were caught deterministically from `pnpm-lock.yaml` and `.nvmrc` last week and fixed. |
| 17:30 | I kick off agent tasks. The PreToolUse hook later stops one of them creating `docs/AUTH_ARCHITECTURE.md`, because `docs/auth/OVERVIEW.md` exists and is authoritative. The agent updates the existing doc instead. **No duplicate is ever born.** |
| Monthly | There's no doc cleanup day. The Graveyard view lists 37 docs that are safe to archive, each with a reason. I review them in 6 minutes and the app produces one previewed `git mv` commit into `docs/_archive/`. |

The shape of the change: **I stop reading docs to find out whether they're true, and only read the ones the app says need a human.**

---

## 2. My top 12 pain points, ranked

Ranked by (frequency × damage). The first five are why I'd buy; the rest are why I'd stay.

| # | Pain | Real example | What I need |
|---|---|---|---|
| 1 | **Agents act on stale or wrong docs** | `CLAUDE.md` in `orbit-api` still says "tests live in `/spec`". They moved to `/tests` in September, and the agent created `/spec/proration.spec.ts`. | Deterministic detection of broken path, symbol and command references in **agent instruction files first**, because they have 100× the blast radius. |
| 2 | **No idea which doc is authoritative** | `docs/architecture.md`, `architecture-new.md`, `ARCHITECTURE-final.md`, `ARCHITECTURE-final-v2.md`. The "final" one is the oldest. | One answer per topic: **Current: X**, with a one-line reason and the evidence. If it's unsure, say "unsure" and name the 2 candidates. |
| 3 | **Overnight agent output I never review** | 4–15 new `.md` files per long session, mostly at the repo root. My `orbit-api` root has 19 Markdown files. | A session-grouped Morning Review that I can finish in 10 minutes, with a clear "keep / archive / merge" per item. |
| 4 | **Duplicates are born constantly** | Every new agent session that "documents the auth flow" writes a fresh file instead of editing the existing one. 7 auth docs in one repo. | Prevention at creation time (hook), not detection three weeks later. |
| 5 | **Agent instruction files drift and contradict each other** | `CLAUDE.md` vs `AGENTS.md` vs `.cursor/rules/*.mdc` vs `.github/copilot-instructions.md`. Each was edited by a different agent at a different time. | An **Agent Context** view: what each agent actually loads, conflicts between the files, dead references, token cost. |
| 6 | **Re-litigating settled decisions** | The agent proposed Redis for rate limiting for the third time. We rejected it in June (single-box deploy, no ops budget). The reasoning lives in a session note at the root. | A decision lookup that agents call themselves, with a warning when a proposal matches a rejected one. |
| 7 | **Zombie plans** | `IMPLEMENTATION_PLAN.md` has "Phase 3: TODO" items that were finished in October. A new agent "resumed Phase 3" and redid work. | Plan task reconciliation: "7/9 tasks appear done (evidence: commits X, Y)". Completed plans labelled **Completed**, not Stale. |
| 8 | **I can't find the thing I know exists** | "That investigation into the flaky websocket test." Grep returns 40 hits; Spotlight is useless for repo content. | Instant FTS across all 6 repos with intent filters (Investigations only). It must be faster than grep and smarter about titles and headings. |
| 9 | **Context waste** | Claude Code reads 12 Markdown files (~60k tokens) to "get oriented" before a 5-line change. | Compact context packages served over MCP, token-budgeted by default. |
| 10 | **Invisible rot until it bites a human** | Contractor and `SETUP.md` (npm vs pnpm, Node 20 vs 22). | Deterministic manifest-vs-doc checks: lockfiles, `.nvmrc`, `package.json` scripts, `Makefile` targets, Dockerfile versions. |
| 11 | **Unreadable doc rewrites in PRs** | The agent "improved" `PROTOCOL.md`: 800 lines changed, 3 of which matter (a timeout went from 5s to 30s). | A semantic diff that surfaces the 3 changed **facts**, above the rewording noise. |
| 12 | **Cross-repo duplication** | The same "code style" block is copy-pasted into 6 `CLAUDE.md` files and has diverged into 6 versions. | Cross-repo similarity: "these 6 blocks are 90% identical; candidate for `~/.claude/CLAUDE.md`". |

Things that are **not** my pain, so don't build for them: Markdown editing (Cursor does it), pretty graph visualisations, "documentation quality scores" for their own sake, and collaborative commenting.

---

## 3. Jobs to be done

1. **When** I sit down in the morning after agents ran overnight, **I want to** see what knowledge they created, changed or broke, grouped by session, **so I can** accept or clean it up in under 10 minutes and trust my repo again.
2. **When** an agent starts a task, **I want it to** automatically get the current, authoritative docs for that area and be told which docs to ignore, **so that** it doesn't build on dead knowledge or waste tokens orienting.
3. **When** an agent is about to create a new doc, **I want it to** be told that one already exists, **so that** duplicates never get created.
4. **When** I ask "why is it like this?", **I want to** get the decision, its date, the alternatives rejected and the source, **so I can** stop re-deriving decisions and stop my agents re-proposing rejected ones.
5. **When** code changes, **I want to** know which docs just became wrong, citing the specific line in the doc, **so I can** fix the few that matter and ignore the rest.
6. **When** I open a repo I haven't touched in 2 months, or hand it to someone, **I want** a "start here" briefing, **so that** neither of us reads 40 files to get oriented.
7. **When** I'm away from my desk (couch, train, before a meeting), **I want to** read and triage what my Mac knows, **so that** the desk time goes to decisions, not reading.
8. **When** I clean up, **I want** a defensible list of what's safe to archive, with reasons, applied as a reviewable git change, **so that** I never delete something load-bearing by accident.

---

## 4. Every feature, rated by how often I'd actually use it

**Legend:** **D** = daily, **W** = weekly, **R** = rarely (monthly or when needed), **N** = never directly. "Plumbing" means I'd never look at it, but it makes something I use daily work. Plumbing is fine; just don't give it a sidebar item.

### 4.1 From `design.md`

| Feature | Freq | Why |
|---|---|---|
| Documentation inventory (indexed record per doc) | D (plumbing) | The foundation. I use it through search, filters and the inspector, never as a giant table. |
| Auto-classification into categories | D (plumbing) | Only matters because it powers intent and authority. I'll never browse "Category: Testing documentation". |
| Doc-centric git timeline | W | Good for "what happened last week across all repos". The Morning Review is the daily version of this. |
| View historical versions / compare any two | R | When I need it I really need it, but it's maybe twice a month. |
| Section-level diffs (vs line-level) | W | Much better than line diffs for agent rewrites. Feeds the semantic diff. |
| Commits that changed docs | W (plumbing) | I want it inside the timeline, not as its own screen. |
| AI-burst detection | D (plumbing) | Becomes "agent session" grouping. Hugely useful as grouping; useless as a chart. |
| Created-but-never-updated docs | W | Good Graveyard signal. |
| Activity heatmap | N | GitHub-contribution-graph eye candy. Cut it or bury it in a report. |
| Freshness engine (signals table) | D (plumbing) | The core. I consume it as "needs review because X", not as a score. |
| 0–100 freshness score | N | I don't trust "42/100". I trust "references 2 deleted files: `a.ts`, `b.ts`". Show reasons, and a 3-state badge at most. |
| Age vs freshness vs validity distinction | D (plumbing) | Correct and important. Expose it as wording ("old but fine", "recent but wrong"), not three numbers. |
| Mark as verified (against commit) | W | Yes, but only if it's one click and records the dependency hashes. On the authoritative docs only, about 10 per repo. |
| Knowledge graph (data) | D (plumbing) | Powers impact, "show me its docs", authority. Essential. |
| Knowledge graph (visualisation) | R | Every graph view I've used becomes a hairball by 200 nodes. A local 1-hop neighbourhood view in the inspector: yes. A global graph: once, to show off. |
| Orphan detection | W | Useful in the Graveyard. An orphan isn't a problem by itself; it's a signal. |
| Exact duplicate detection | W | Cheap, deterministic, always right. Ship it. |
| Substantial overlap detection | D | The #4 pain. Must be fast and precise. |
| Same topic, different conclusions (contradiction) | W | The most valuable AI finding. Must always be labelled "suspected" with both quotes side by side. |
| Documentation Debt view | W | Fine as a filter over findings. Don't make it a guilt dashboard. |
| Lifecycle states (Draft/Active/Needs review/Superseded/Archived) | D (plumbing) | Must be **inferred**, never asked of me. I'll correct maybe 1 in 20. |
| Frontmatter support | R | Respect it if present. If the app ever *asks* me to add frontmatter, I'm gone. |
| AI auditor ("Audit against repository") | W | For the ~10 authoritative docs per repo before I verify them. Must show evidence per finding. |
| Agent activity tracking | D | The #3 pain. Top-3 feature. |
| "Coding session completed" summary | D | That's the Morning Review unit. The example "plan not updated despite 8 related source files changing" is exactly right. |
| FTS5 exact search | D | Must be instant (<50 ms) across all repos. This is how I'll open the app 10×/day. |
| Semantic search | W | Nice for "where did we talk about X"; FTS plus good ranking covers 80%. |
| Natural-language questions | W | Mostly through my agent over MCP, rarely in the app. |
| Rendered/raw/split viewer | D | Reading must be gorgeous. **Editing is rare** for me; I edit in Cursor or via agents. A basic raw editor is enough. |
| Context-aware inspector | D | The most-used surface after search. "Everything the app knows about this doc" is right. |
| Multi-repo | D | Non-negotiable. 6 repos, one window, one search. |
| Decision registry | W | See Decision Explorer (§4.4). |
| Supersession | D (plumbing) | Core of authority. |
| Knowledge coverage / coverage map | R | Interesting at repo takeover or before a fundraise. Not daily. |
| Change impact analysis | D (via hooks/MCP) | "Your diff touches code referenced by these 3 docs." I want it in the agent loop and the pre-push hook, not a screen. |
| Documentation ownership | N | It's me and my agents. Matters for teams, later. |
| Temporary doc detection | D (plumbing) | Feeds Morning Review: "session artifact". Very important. |
| Doc quality (missing examples etc.) | N | Busywork generator. I don't want my investigation notes graded. |
| Broken anchor detection | W (plumbing) | Deterministic, zero false positives. Ship it as a finding type. |
| Documentation snapshots | R | Part of the time machine. |
| Documentation inbox | D | Yes, **but** call it a review queue and make it session-grouped and finishable. An inbox that grows forever is the thing I hate most. |
| Provenance (who/which commit/which agent) | W | Most useful when the answer is "agent session on Nov 12, prompt: …". |
| MCP server | D | Probably the single most valuable integration. See §7. |
| Non-Markdown sources (OpenAPI, configs, tests) | W (plumbing) | Manifest-vs-doc checks (lockfiles, `.nvmrc`, scripts) are high value and deterministic. Do those first. |

### 4.2 From `ai.md.md`

| Feature | Freq | Why |
|---|---|---|
| On-device Foundation Models for classification, summaries, topics | D (plumbing) | Perfect fit. Private, free, and runs while I work. Never block on it. |
| One-line doc summaries | D | Show them in lists and search results. This is the "knowledge card" text. |
| Tool calling ("is our trim doc still accurate?") | W | Fine in-app, but I mostly ask through Claude Code. |
| Continuous background intelligence feed | N as a feed / D as plumbing | A live activity feed is noise. Fold its output into Morning Review and the menu bar. |
| Optional larger providers (BYO key) | W | I'd plug in my Anthropic key for deep audits, but only per action, with a preview of exactly what gets sent. |
| Reproducible cached analysis (hash, model, prompt version) | D (plumbing) | This is what makes me trust it. Expose it as "analysed with on-device model, Nov 12, doc hash …" under a disclosure triangle. |

### 4.3 From `ideas.md`

| Feature | Freq | Why |
|---|---|---|
| Document intent (plan vs investigation vs spec vs agent instructions) | D (plumbing) | The most important conceptual upgrade. A completed plan is **Completed**, not stale. An investigation is **hypotheses**, not truth. |
| Authority Engine | D | The #2 pain. Its answer has to appear everywhere: search results, the inspector, MCP responses, hook injections. |
| Branch/worktree-aware index | D | I run 2–3 agent worktrees in parallel. If the app mixes worktree docs into main, it lies to me. **Must-have**, even in a basic form. |
| "Docs not yet in main" view | W | Useful in Morning Review: "this session's docs live on branch `agent/ledger`, not merged." |
| Claims and evidence (per-claim provenance) | W | Great for the ~10 authoritative docs. Overkill for session notes. Scope it to authoritative and verified docs. |
| Agent documentation contract (propose_change/register_decision/supersede/verify) | D | `register_decision` and `supersede` I'd use daily via agents. `verify` by an agent is suspicious; see §6. |
| Documentation quality gate (PR touches 15 files, no doc change) | W | As a **non-blocking** pre-push or CI comment with "explicitly skip" support. Never a hard fail by default. |
| Non-Markdown indexing adapters | W (plumbing) | Start with agent rule files, `package.json`/lockfiles, `.nvmrc`/`.tool-versions`, `Makefile`, Dockerfile, OpenAPI. |
| AGENTS.md contradicts architecture | D | High blast radius. Top-tier finding. |
| Temporal knowledge / repo time machine | R | Twice a month, "what did we believe in August?", and it's magic when it works. Not v1. |
| Impact map with direct/structural/semantic confidence | D (plumbing) | Showing the confidence tier is what keeps it trustworthy. Direct = solid line; semantic = dotted and labelled "AI". |
| Knowledge cards | W | Good for scanning a repo's decisions or investigations. A view mode, not a whole paradigm. |
| Time machine UI | R | See above. |
| Knowledge map | R | Same as the graph visualisation. |
| "Show me its documentation" / "Show me its implementation" | D | **Huge.** Wire it to a global hotkey and a Finder/Services action. In Xcode or Cursor I want "docs for this file" in one keystroke. |
| Finding states (confirmed/suspected/historical/intentional/dismissed/verified) | D | Essential for trust. Dismissals must **generalise** ("don't flag historical docs under `docs/protocol/v1/`"). |
| Annotations stored locally, optionally shared | W | Local by default, yes. "Share" = an opt-in committed file. See idea #9 in §10. |
| "Understand this repository" onboarding | R (per repo) / huge first-run value | It's the "holy shit" moment for new or old repos. Once per repo plus handovers. |
| FSEvents plus reconciliation | D (plumbing) | I don't care how, only that it's never wrong after a `git checkout`, rebase or worktree add. |
| AI never in the critical path | D (plumbing) | Correct. If I turn off Apple Intelligence I want 80% of the value still there. |
| Zero manual maintenance | D | **The prime directive.** It's in the source docs; I'm repeating it because every feature review should be tested against it. |

### 4.4 From `ideas.more.md`

| Feature | Freq | Why |
|---|---|---|
| Idea Registry | W (if extraction is good) / N (if noisy) | I *do* lose good ideas in investigations. But an extracted "idea" that's really a random sentence is noise. It needs a high precision bar: only ideas with an explicit marker ("alternative", "rejected", "deferred", "considered", "option B", "future work"). It's most valuable as **an MCP tool** for "have we considered X?" |
| Decision Archaeology / Decision Explorer | W | Yes. Browse by repo and subsystem, filter by Rejected. Decision cards must quote the source line. |
| Rejected-idea warning to agents | D (passive) | **Top-5 feature.** It happens silently in the agent loop. I just see that my agent stopped proposing Redis. |
| Semantic document diffs | D (in Morning Review) | Exactly the right answer to agent rewrites. A "3 facts changed, 41 lines reworded" headline is gold. It's AI, so label it, and let me jump to the line diff. |
| Notifications | D, max 1–2 | One morning digest notification, plus real-time alerts only for high-impact findings (agent instruction files, authoritative docs). Anything more and I turn them off in System Settings, permanently. |
| Menu bar health indicator | D | Glanceable, yes. **Not a 0–100 score.** Show a dot (clear/attention), plus "3 need you" on click. |
| Daily health summary | D | The Morning Review *is* the daily summary. One concept, not two. |
| Optional git hooks (pre-commit/pre-push) | D (once installed) | Pre-push, non-blocking, < 300 ms, offline: "this push changes code referenced by authoritative docs X, Y (not updated)." |
| Optional CI checks | W | A CLI that runs in GitHub Actions on a fresh checkout without the Mac app: yes. It must work headless. |
| Project memory capsules | D (via MCP) / N (as UI) | **Daily, invisibly.** It's the thing the SessionStart hook and the `get_context` MCP tool return. I'll never browse a capsule screen. As a UI it's just the subsystem page. |
| Knowledge decay prediction | N (directly) | Valid as an internal ranking signal ("this doc historically needs updating when `billing/` changes"). Don't give it a feature name or a screen. |
| Local HTTP knowledge API | R (personally) | I won't write REST clients. I'd use a **CLI** (which can sit on the same API) in CI, scripts and Raycast. Ship CLI + MCP; keep HTTP as the documented substrate for IDE plugins built later. |
| Documentation dependency lockfile | N (directly) / W (plumbing) | Brilliant plumbing behind "Verify". I never see it. It just makes "changed since verified" precise. Keep it in the app DB, as the doc says. |
| Documentation simulations ("what if we removed X") | R | Before a big refactor, maybe monthly. Basically impact analysis on a hypothetical. Fine as a menu item, not v1. |
| Quality benchmarking (7 metrics) | R | Once per repo takeover or due diligence. As a generated report, yes. As a permanent dashboard, it's guilt-ware. |
| Knowledge islands | R | One-off curiosity. Fold it into the Graveyard as a reason ("isolated cluster, no links in or out"). |
| Decision trees | R | Visually lovely and rarely needed. The Decision card with "alternatives considered" covers 90%. |
| Multi-source knowledge questions | W | "What's implemented but undocumented?" is a weekly question, but I'll ask it through Claude Code over MCP. |
| Project archaeology | R | Fun, rare. Not v1. |
| Knowledge handover | R (but very high value when needed) | Contractors and future-me after 2 months away. A generated "start here" for a subsystem is a v1.x feature. |
| Knowledge-first interface | see §4.5 | |

### 4.5 Knowledge-first versus document-first: my opinion

**Neither, as the landing screen. The landing screen is "Today": what changed, what's wrong, what needs me.** I open the app to answer a question or clear a queue, not to browse a taxonomy.

After that:

- **Systems (subsystem pages) should be a first-class sidebar section, but not the root of navigation in v1.** The "Engine Trim" page in `ideas.more.md` is fantastic *when the subsystem boundaries are right*. If the app splits my billing code into "Billing", "Invoices" and "Ledger Service" and gets one wrong, the whole app feels wrong on day one, and that's a trust failure you can't recover from. So derive Systems deterministically first (top-level source dirs, package or workspace boundaries, doc folder names, link clusters), let AI *name* them, and let me merge or rename them with one drag. That's a one-time, optional correction, not upkeep.
- **Documents stay one keystroke away** (⌘O quick open, ⌘K search). Documents are the source of truth and I need to land on them constantly.
- **Decisions get their own section** because they cross subsystems and I search them by topic.
- **Rejected as primary nav:** Concepts/Investigations/Specifications/Plans/History/Issues as eight peer top-level items. That's my folder structure again, organised by intent. Make intent a **filter chip** on search and lists, not eight sidebar rows.

Recommended sidebar from my seat:

```
┌──────────────────────────────┐
│ ◉ Today            3         │  ← review queue + overnight sessions
│ ⌕ Search                 ⌘K  │
│ ─ REPOS ─────────────────────│
│ ▸ orbit-api        ● 2       │
│ ▸ helm-ios         ● 1       │
│ ▸ edge-proxy                 │
│ ─ IN orbit-api ──────────────│
│   Systems                    │  ← Billing · Auth · Ledger · Webhooks
│   Decisions          14      │
│   Agent Context      ⚠       │  ← CLAUDE.md / AGENTS.md / rules
│   Documents         112      │
│   Graveyard          37      │  ← safe-to-archive candidates
│   Timeline                   │
└──────────────────────────────┘
```

Version 2 can test making Systems the default per-repo landing view, once the derived subsystems have earned it on real repos.

### 4.6 Would I use these four? Straight answers

| Feature | Would I use it? | How |
|---|---|---|
| **Local HTTP API** | Not directly. | Give me a CLI and MCP. The HTTP API is right as the substrate; publish it for third-party IDE plugins. Don't spend v1 polish on REST docs. |
| **Memory capsules** | Yes, every session, without knowing it. | Via the SessionStart hook and the `get_context(topic or paths)` MCP tool. Token-budgeted (default ~1.5k tokens), authority-labelled, and linking to the docs rather than inlining them. |
| **Idea Registry** | Weekly, only if precise. | Mostly "have we considered X?" through MCP, plus a "Deferred ideas with met revisit conditions" list (rare, but magic). |
| **Decision Explorer** | Weekly, plus daily via agents. | Search by topic, filter Rejected, see the reasons quoted. Agents call `find_decisions` before proposing architecture. |

---

## 5. The first 60 seconds and the first week

### The first 60 seconds: what makes me say "holy shit"

The bar: **no setup, no account, no tagging, and something true and scary within a minute.**

```
 0s   Open app. One sheet: "Add your code folder." I drag ~/code (or pick it).
      It finds 6 git repos (shows them, all pre-ticked). One click: "Watch these."
 5s   Indexing starts. Progress is per repo, real numbers ticking:
      "orbit-api · 112 docs · 2,340 source files…"
15s   Deterministic results stream in. No AI needed yet:
      ┌──────────────────────────────────────────────────────────────┐
      │  Across 6 repos: 412 Markdown files                          │
      │                                                              │
      │  ⚠ Your agent instruction files reference 9 things that      │
      │    no longer exist. Every Claude/Cursor/Codex session reads  │
      │    these.                                       [Show me]    │
      │  ⚠ CLAUDE.md says "npm test" — orbit-api uses pnpm           │
      │  ⚠ 4 architecture docs in orbit-api · current one is         │
      │    probably docs/billing/ARCHITECTURE.md (why?)              │
      │  · 61 docs look like finished session artifacts              │
      │  · 23 broken internal links · 11 exact duplicates            │
      └──────────────────────────────────────────────────────────────┘
45s   I click "Show me". It shows CLAUDE.md with 3 lines highlighted in red,
      each with "src/legacy/auth.ts — deleted in 7d1e0aa, 3 weeks ago".
60s   "…oh no. Every agent session for three weeks read that."  ← holy shit.
```

Why it lands: it's **about my agents, not my docs**. It's deterministic, so it's correct on the first try. It's specific (file, line, commit, date). And it took no effort from me. Lead with agent instruction files every time; it's the highest-impact finding and nobody else surfaces it.

What must **not** happen in the first 60 seconds: an Apple Intelligence download prompt, a sign-in, a "choose your categories" wizard, a 0–100 health score, a graph, or an onboarding carousel.

### Second 60 seconds (still day one)

A banner: **"Connect to Claude Code / Cursor / Codex?"** It shows the exact config diff it will write and where (e.g. `.claude/settings.local.json`, not committed), with one button per tool. This is when the app goes from interesting to load-bearing.

### The first week: what keeps me opening it

| Day | Hook | What I get |
|---|---|---|
| 1 | The scary deterministic findings above. I fix agent context files with "Copy fix prompt". | Immediate payoff. |
| 2 | **First Morning Review** of overnight agent sessions, plus the companion notification. | The daily habit starts. This is the retention engine. |
| 2–3 | An agent gets blocked from creating a duplicate doc by the hook and updates the existing one. I see it in the transcript. | "It's working while I'm not looking." |
| 3 | ⌘K search across 6 repos finds the websocket investigation in 2 keystrokes. | Replaces grep for docs. Usage goes to 10×/day. |
| 4 | "Understand this repository" on `edge-proxy`, which I haven't touched in 2 months. A 1-screen briefing. | Re-onboarding in 3 minutes. |
| 5 | Graveyard: 37 archive candidates with reasons. 6-minute review, one previewed commit. | The feeling of a clean repo without a cleanup day. |
| 6–7 | The agent says "per Decision 0007 we rejected native Stripe proration" unprompted, via MCP. | The product's whole promise, proven. |

**Retention rule:** every day the app must give me something **finishable**. The review queue must hit zero. Unbounded lists kill habits.

---

## 6. Trust: what earns it and what loses it

### What makes me trust findings

1. **Deterministic findings and AI findings are visually different.** Deterministic: a solid icon, the word "Detected", and evidence as file:line@commit. AI: a sparkle icon, the word "Suspected", the quoted passages, and "on-device model, analysed Nov 12". Never mix them in one sentence.
2. **Every finding has "Why?"**: the exact rule, the evidence, and the commit that triggered it. If I can't see why, it doesn't exist.
3. **Precision over recall.** I'll forgive a missed stale doc. I won't forgive 10 false alarms. Ship conservative thresholds; for the first 7 days on a new repo, show only high-confidence findings.
4. **Dismissals generalise.** "This is intentional" offers a scope: *just this finding / this doc / this rule under `docs/protocol/v1/` / everywhere*. If I have to dismiss the same thing twice, the app failed.
5. **Self-healing.** When I or an agent fix something, the finding closes itself with "resolved by `9f2b1d4`". I never close findings manually.
6. **Network transparency.** A Privacy pane showing "Network activity: 0 bytes sent (on-device only) this week", plus an itemised log of any provider calls I explicitly made, with the payload preview.
7. **Speed is trust.** Search under 50 ms. Index update visible within ~2 s of a save. Full re-index of a 2k-file repo in under 30 s (deterministic layer). If it's slow, I'll assume it's stale.
8. **"Index as of"** stamps everywhere it matters (especially on the companion). Stale data presented as live is lying.
9. **Agents can't verify.** An agent calling `verify()` produces "agent-asserted, unverified" until a human or a deterministic check confirms it. Otherwise agents will mark their own homework correct.
10. **Rebuildable.** A "Rebuild index" button that gives the same answers proves the "derived, explainable, rebuildable" principle in one click.

### What makes me mute it (the yellow card)

- More than one non-critical notification per day.
- Findings about style or "quality" of my scratch notes ("missing examples section").
- Flagging old-but-correct docs as stale just because they're old.
- A growing badge count I can never clear.
- A `87/100` score that moves for reasons I can't see.
- Background CPU or fan noise. AI work must be throttled, wait for idle or power, and pause on battery under 30%.
- Treating every completed plan or investigation as "stale".

### What makes me uninstall it (the red card)

- **Any code or doc content leaving my machine without an explicit, per-action consent.** This includes "anonymous analytics" that contain file paths. Two of my repos are client work under NDA.
- **Writing to my repos without asking.** Frontmatter injection, auto-generated `KNOWLEDGE.md`, or hook installation without showing me the diff.
- **Requiring manual tagging or status upkeep** to be useful.
- **Deleting or moving files automatically.** Ever.
- **Index corruption after a rebase or worktree switch**, i.e. showing docs that don't exist on my branch.
- **MCP tools that dump 20k tokens into my agent's context.** That's worse than no tool.
- A required account or subscription for basic local features.

---

## 7. Agent workflow integration I'd actually use

### 7.1 Setup

- **One-click "Connect"** per agent: Claude Code, Cursor, Codex. It shows the exact config it writes and where, and writes to **local, uncommitted** config by default (e.g. `.claude/settings.local.json`; `.cursor/mcp.json` only if I tick "share with repo"). Equivalent: `claude mcp add …` (verify exact CLI flags at build time).
- MCP transport: whatever works with a sandboxed Mac app. That's the architects' call. From my seat, it must work **when the main window is closed** (menu bar agent running) and fail gracefully with "app not running" when it isn't.

### 7.2 MCP tools I'd want (small surface, strict budgets)

Fewer, sharper tools beat 20 tools. Every response has a **default token budget** (~1,500 tokens) and a `detail` parameter. Responses always carry authority and freshness labels, and **paths with line ranges rather than full content** unless asked.

| Tool | When the agent calls it | What comes back |
|---|---|---|
| `get_context(topic? , paths?)` | Start of any task | The capsule: authoritative docs (path, 1-line summary, verified/when), docs to **avoid** (superseded/investigation/stale + why), relevant decisions (incl. rejected), open questions. |
| `search_docs(query, intent?)` | "find the doc about X" | Ranked hits: path, title, intent, authority, freshness, 1-line summary, best-matching heading. |
| `find_decisions(query)` | Before proposing architecture or deps | Decision cards: status (accepted/rejected/deferred), date, reasons (quoted), alternatives, source path:lines. |
| `check_proposal(text)` | Before writing a plan | "Matches rejected decision 0007 (similarity: high). Reason: … ." Or "no prior decisions found". |
| `docs_for_paths(paths)` | After editing code | Docs referencing these files/symbols, tiered direct/structural/semantic, with the referencing line. |
| `impact_of_changes(base?)` | End of task | "Your diff (vs `main`) affects 3 docs: A (direct, line 42 mentions `createInvoice`), …" |
| `before_create_doc(title, summary)` | Before writing a new .md | "Existing authoritative doc covers this: docs/auth/OVERVIEW.md. Update it instead." Or "OK, suggested location: docs/billing/". |
| `register_decision(...)` / `supersede(old, new)` | When the agent makes or replaces a decision | Stored as **agent-asserted**, shown in Morning Review for my confirmation. |
| `report_session(summary, unverified[])` | End of task (via Stop hook or explicitly) | Attached to the session in Morning Review. "What I couldn't verify" is the most valuable field. |

**Rejected:** the agent calling `verify()` to mark docs as verified (homework problem, see §6). **Rejected:** a `get_document` that returns full content by default (the agent can read the file itself).

### 7.3 Claude Code hooks I'd install (opt-in, each one separately)

Claude Code has `SessionStart`, `PreToolUse`, `PostToolUse`, `Stop` and other hook events. A PreToolUse hook can block a tool call and feed a reason back to the model, and SessionStart output can be added to context. (Verify the exact JSON input/output contract and exit-code semantics against current Claude Code docs at build time.)

| Hook | Behaviour | Budget |
|---|---|---|
| **SessionStart** | Inject a ≤ 12-line briefing for the repo/worktree: authoritative docs, docs to avoid, open high-impact findings in agent context files. | ≤ 300 tokens, < 150 ms, silent if the app isn't running. |
| **PreToolUse** (Write of a **new** `*.md`) | Ask the app `before_create_doc`. If an authoritative doc already covers the topic, block with: *"docs/auth/OVERVIEW.md already covers this (authoritative). Update it instead, or explain why a new doc is needed."* | < 300 ms. Deterministic first pass (title/path similarity, FTS overlap); on-device model only if fast. Fail open. |
| **PostToolUse** (Write/Edit on `*.md`) | Notify the app, so the doc gets attributed to this session. | Fire-and-forget. |
| **PostToolUse** (Read on `*.md`) | Log which docs the agent read, to attribute **"agent read a stale doc"** and to power the token-waste meter. | Fire-and-forget. |
| **Stop** | Ask `impact_of_changes`. If authoritative docs reference changed code and weren't updated, print a one-paragraph nudge to the agent. **Non-blocking by default**; "block until addressed" is an opt-in per repo. | < 500 ms. |

Equivalent integrations for Cursor and Codex where their hook systems allow (verify each). MCP is the common denominator.

### 7.4 Agent instruction files are special

`CLAUDE.md` (all levels including `~/.claude/CLAUDE.md`, nested and `CLAUDE.local.md`), `AGENTS.md`, `.cursor/rules/*.mdc` and the legacy `.cursorrules`, `.github/copilot-instructions.md`, `GEMINI.md`, `.claude/commands/*`, `.claude/agents/*` and skills files (verify the current file conventions per tool at build time).

They need their own **Agent Context** view:

```
┌ Agent Context · orbit-api ─────────────────────────────────────────────┐
│ What each agent loads at session start                                 │
│                                                                        │
│ Claude Code   ~/.claude/CLAUDE.md → CLAUDE.md → src/billing/CLAUDE.md   │
│               ≈ 4,100 tokens · 2 @imports (1 broken)            ⚠ 3    │
│ Codex         AGENTS.md                         ≈ 1,900 tokens  ⚠ 1    │
│ Cursor        .cursor/rules/ (4 rules, 2 always-apply) ≈ 2,600 tok ⚠ 2  │
│                                                                        │
│ ⚠ CONFLICT  CLAUDE.md:14 "Use Observation; Combine is banned"          │
│             vs .cursor/rules/architecture.mdc:6 "Use Combine for state"│
│             [Copy fix prompt]  [Intentional]                           │
│ ⚠ DEAD REF  CLAUDE.md:22 `src/legacy/auth.ts` deleted in 7d1e0aa       │
│ ⚠ COMMAND   CLAUDE.md:9 "npm test" · repo uses pnpm (pnpm-lock.yaml)   │
│ ⓘ DRIFT     Code-style block duplicated in 6 repos, 6 variants         │
│             → candidate for ~/.claude/CLAUDE.md                        │
└────────────────────────────────────────────────────────────────────────┘
```

Real-time notifications are reserved for this file class and for authoritative architecture docs.

### 7.5 "What did my agent write overnight": the Morning Review

```
┌ Today · Fri 14 Nov ────────────────────────────────────────────────────┐
│ ▾ orbit-api · Claude Code session · 22:10–03:48 · branch agent/ledger  │
│   31 commits · 5 docs created · 2 docs changed · read 14 docs (2 stale)│
│                                                                        │
│   NEW  BILLING_REFACTOR_PLAN.md   Plan · 9/11 tasks done ✓     [Keep ▾]│
│   NEW  LEDGER_INVESTIGATION.md    Investigation · session artifact      │
│   NEW  MIGRATION_NOTES.md         Notes · session artifact   [Archive] │
│   NEW  SESSION_SUMMARY_...md      Session summary            [Archive] │
│   NEW  docs/billing/ARCHITECTURE-v2.md                                 │
│        ⚠ 81% overlap with ARCHITECTURE.md · contradicts it on          │
│          invoice computation (suspected · on-device)  [Merge → prompt] │
│   CHG  docs/billing/WEBHOOKS.md   3 facts changed, 41 lines reworded   │
│          • retry limit 5 → 8  • timeout 5s → 30s  • new event type     │
│   ⚠ Agent read docs/billing/ARCHITECTURE.md (references deleted        │
│     invoice_builder.ts) at 22:14 — 18 min before writing new code      │
│   Agent's "couldn't verify": webhook signature on staging              │
│                                            [Mark session reviewed ✓]   │
└────────────────────────────────────────────────────────────────────────┘
```

The actions never edit docs directly. **"Archive"** queues a batched, previewed `git mv` into `docs/_archive/` on a branch, which I commit. **"Merge"** produces a fix prompt for my agent. The app is the reviewer; the agent is the editor.

### 7.6 "Agent ignored the docs" warnings: deterministic first

1. **Changed code without updating its authoritative doc:** the session modified files directly referenced by authoritative doc D, and D wasn't touched. Detected.
2. **Duplicate at birth:** created a doc overlapping an authoritative one. Detected via hash/FTS; AI only refines the "how much".
3. **Read a stale doc:** a Read hook event on a doc with an open dead-reference finding. Detected.
4. **Reintroduced a rejected approach:** the diff adds a dependency or keyword that matches a Rejected decision's tripwire (e.g. adds `ioredis` to `package.json`). Detected, if the decision has tripwires (see §10, idea 7).
5. **Violated an instruction-file rule:** e.g. `CLAUDE.md` says pnpm and the session added `package-lock.json`. Detected for the small set of machine-checkable rules; everything else is "suspected".

### 7.7 Prompts I'd actually type (and what I want back)

| I type (in Claude Code) | Agent calls | I want back |
|---|---|---|
| "Before you start: what do the docs say about billing, and what should you ignore?" | `get_context("billing")` | 8–12 lines: current docs, avoid-list with reasons, 2 decisions. No essay. |
| "Did we already decide anything about rate limiting?" | `find_decisions("rate limiting")` | "Rejected Redis (2026-06-03, single-box deploy, no ops). Accepted in-process token bucket. Source: docs/decisions/0004.md:5-19." |
| "Update whatever docs this change made wrong." | `impact_of_changes()` | A precise list with line refs, then the agent edits only those. |
| "Clean up the docs you created this session." | `report_session` + `before_create_doc` history | The agent merges its own artifacts into authoritative docs and lists what it archived. |
| "Which architecture doc is real?" | `search_docs("architecture", intent: architecture)` | "Current: docs/billing/ARCHITECTURE.md (newest verified, matches code, 6 inbound links). Superseded: 3 others (why)." |
| "What's implemented but undocumented in this repo?" | `search`/coverage query | A list of subsystems with 0 direct doc references, ranked by code churn. |

In the app itself I'd mostly type into ⌘K: "proration", "websocket flaky", "decision redis", "plans in progress".

---

## 8. The iPhone/iPad companion

### When I'd actually use it

| Moment | Device | What I do | Duration |
|---|---|---|---|
| 07:30, couch, coffee | iPhone | Morning Review of overnight agent sessions: read the semantic diffs, mark sessions reviewed, flag 1–2 items for the Mac. | 5–10 min, daily |
| Train / waiting room | iPhone | Triage the review queue: dismiss, mark intentional, snooze. Read a long investigation an agent wrote. | 10–20 min, 2–3×/week |
| Before a meeting or client call | iPad | Read the subsystem page and current architecture doc, and the decisions list for "why did we…" questions. | 10 min, weekly |
| Thinking time, away from screens | iPad | Read docs **as documents**: long-form, beautiful typography, Mermaid rendered, a code reference tap shows the snippet. | Occasional |
| Sudden worry ("did that agent break the auth doc?") | iPhone | Search, open, check freshness, done. | 30 s |

### What makes it great

- **Works on the train.** Sync can't depend on the Mac being awake on the same Wi-Fi. My vote as a user: an iCloud-based sync of the **derived index and doc contents** for repos I opt in, into my own private iCloud, with a per-repo opt-out (NDA repos) and a local-network-only mode. (Verify the privacy and encryption guarantees of the chosen sync mechanism. I want field-level encryption for doc contents if the platform offers it.)
- **"As of 07:12 · Mac indexed"** stamp on every screen.
- **Reading quality** better than GitHub mobile: real typography, dark mode, Dynamic Type, Mermaid and tables rendered, code blocks highlighted, headings outline.
- **Tappable evidence:** a finding's file:line shows the code snippet the Mac captured at index time. I don't need the repo on my phone; I need the evidence.
- **Search is instant and offline.**
- **Morning Review is a native, swipeable list**, not a shrunk Mac UI.
- **Widgets:** "3 need you · 2 sessions overnight". One widget, glanceable.

### What makes it pointless

- It requires the Mac to be on and reachable.
- It shows a 0–100 score and a graph, with nothing to act on.
- It tries to be an editor.
- Its data is silently stale.
- It's just a file browser of my repo (I have Working Copy or GitHub for that).

### Lightweight actions (each with a justification)

| Action | Why it belongs on the phone |
|---|---|
| **Set finding state:** dismiss / intentional / historical / snooze | Pure annotation in the app DB, never the repo. It's the most common triage action, and doing it on the train is exactly the point. |
| **Mark agent session reviewed** | Clears the Morning Review, the daily habit loop. Annotation only. |
| **"Flag for Mac"** (pin to the top of the Mac's Today queue, with an optional note) | Bridges "I noticed this" to "I'll fix it at the desk". No repo write. |
| **Copy fix prompt / share rendered doc** (share sheet) | Lets me paste into Claude on my phone or send a doc to a colleague. Read-only output. |

**Rejected on the companion:** editing docs (no repo, no git, conflict hell); "Verify" (verification means looking at code against the doc, which is a desk job); triggering AI audits or re-indexing (the Mac does the work; queueing remote jobs adds complexity for little value). Maybe in v2: "Ask the Mac" queued questions.

---

## 9. Pricing

**What I'd pay:** $79 one-time for the Mac app with 12 months of updates, the iOS/iPadOS companion included. Updates after that are optional at about $39/year, and the app keeps working forever at the last version I paid for. Rejected: a mandatory subscription for a local-first, on-device app. There's no server cost to justify it, and indie devs hate subscription sprawl. If the business needs recurring revenue, the update plan is it.

**Free tier (must be genuinely useful, because it's the "holy shit" demo):**
- 1 repo, unlimited docs.
- All deterministic findings (dead refs, broken links, duplicates, agent context checks).
- Search, reader, timeline, Morning Review for that repo.
- Read-only MCP (`search_docs`, `get_context`) so I can feel the agent integration.

**Pro (one-time unlock):**
- Unlimited repos plus cross-repo search and cross-repo drift.
- Full MCP (write tools: register_decision, supersede, report_session, before_create_doc) and Claude Code hooks.
- iPhone/iPad companion sync.
- Branch/worktree-aware views and session attribution.
- Graveyard batch archive commits.
- On-device AI features (semantic diff, contradictions, summaries, decision and idea extraction).
- BYO-key deep audits.
- CLI for git hooks and CI.
- Time machine and reports (benchmarking, handover) when they ship.

**Later, Team tier (~$15/user/month):** shared annotations and decisions via an opt-in committed file or shared store, a CI bot that comments on PRs, and an org-wide agent-rules drift view. Don't build it in v1, but don't design it out.

Rule of thumb: **never paywall the deterministic hygiene of one repo.** That's how it spreads by word of mouth.

---

## 10. Ten ideas nobody else in the room will think of

1. **Agent Context X-ray.** For each agent (Claude Code, Codex, Cursor, Copilot), compute the *effective instruction set* it loads at session start: global, project and nested files, resolved imports, always-apply rules. Show the token cost, conflicts between files, dead references and commands that don't match the repo's toolchain (npm vs pnpm, `make test` with no such target). These are the most influential docs in the repo and nobody treats them that way.

2. **Duplicate-at-birth guard.** A PreToolUse hook that stops the agent creating a doc when an authoritative one covers the topic, and tells it which file to update. Prevention beats detection by 10×. It's also the single most visible sign that the product is working.

3. **"Copy fix prompt" on every finding: the app never edits, agents do.** Every finding generates a precise, evidence-backed prompt for Claude Code, Cursor or Codex. The app watches the resulting commit and closes the finding. This keeps the app out of the editing business, honours "never auto-modify", and turns findings into one paste.

4. **Plan reconciliation.** Parse `- [ ]` / `- [x]` tasks and "Phase N" sections in plans. Match them deterministically to commits, created files and symbols ("Add `LedgerClient`" means `LedgerClient` now exists in `src/ledger/client.ts`). Show "9/11 tasks appear done". Label done plans **Completed** and warn agents that a plan is finished before they "resume Phase 3".

5. **Stale-read tracking and a token-waste meter.** Using Read hook events, record which docs agents actually read, and how often those docs had open dead-reference findings. A weekly line: *"Agents read 1.3M tokens of docs this week; 22% were superseded or stale."* That number sells the product to every developer who sees it.

6. **Untracked knowledge at risk.** Agents write lots of notes to untracked or gitignored places (`notes/`, `tmp/`, `.claude/`, scratch files at the root that are never committed). Show "17 docs exist only on this disk, never committed; 3 are referenced by committed docs." It's the opposite of rot: knowledge that's one `git clean` from gone. Index it (locally, never synced unless opted in) and label it.

7. **Decision tripwires.** When a decision is Rejected, offer 1–3 deterministic tripwires derived from it: a package name (`ioredis`), an import, a keyword, a file pattern. The user just ticks the suggested ones once. A diff, new doc or `check_proposal` that hits a tripwire gets a warning with the original reasoning. This turns the "rejected-idea warning" from fuzzy AI into a fast, cheap, near-zero-false-positive check.

8. **Session transcript provenance (opt-in, local only).** Claude Code keeps local session transcripts (verify location and format; treat as unstable). With my consent, link each agent-created doc to the **prompt that caused it**. "Why does `LEDGER_INVESTIGATION.md` exist?" gets the answer: *"You asked at 22:10: 'figure out whether the ledger service can replace invoice_builder'."* That's real provenance, and it makes archiving decisions trivial. Commit trailers (e.g. `Co-Authored-By: Claude …`) and branch names are the deterministic fallback for attribution.

9. **Shareable annotations as a committed, human-readable file, never required.** "Intentional / historical" annotations and confirmed decisions can optionally be exported to one plain-text file in the repo (e.g. `.docscope/annotations.yaml`, name TBD), so my CI and a collaborator's app respect them. It's off by default, generated, and never hand-maintained. This also lets the headless CI check use my dismissals.

10. **Attention budget.** The app shows at most N new non-critical findings per repo per day (default 5), ranked by impact, and holds the rest. Combined with "quiet start" (only high-confidence findings for the first 7 days on a new repo), this is a product-level guarantee against becoming noise. Make it a visible promise in Settings: *"We'll never ask for more than ~5 minutes a day."*

Bonus ideas, in case the room wants more:
- **Cross-repo rule consolidation:** detect the same `CLAUDE.md` block in 6 repos and suggest moving it to the global file.
- **Root-clutter signal:** count Markdown files at the repo root over time; agents love dumping there. A gentle "12 root docs, 9 are session artifacts" in the Graveyard.
- **Manifest truth checks:** treat `package.json` scripts, lockfiles, `.nvmrc`/`.tool-versions`, `Makefile`, Dockerfile and `Package.swift` as ground truth for every setup or command claim in docs. Deterministic, high value and boring, which is the best kind of feature.
- **Global hotkey "docs for the frontmost file":** read the file from the frontmost editor window if feasible (verify Accessibility and AppleScript support per editor), falling back to the clipboard path.

---

## 11. v1 MoSCoW from the user's perspective

### Must have (I won't pay without these)

1. Multi-repo watching with folder drop and auto-discovery; FSEvents plus reconciliation; correct after checkout, rebase and worktree add.
2. **Branch/worktree-aware index**, at minimum "this doc exists on branch X / worktree Y, not on main", never mixed silently.
3. Instant FTS search across all repos (⌘K), with intent filters.
4. A beautiful native reader (rendered, raw, outline, Mermaid, code highlighting) and a context inspector.
5. Deterministic findings: dead file and symbol references, broken links and anchors, exact and near duplicates, manifest-vs-doc command mismatches.
6. **Agent Context view:** instruction files, effective context, conflicts, dead refs, token cost.
7. **Intent and lifecycle inference** (plan / investigation / architecture / agent-instructions / session artifact / decision), with Completed plans distinct from Stale.
8. **Authority:** "current doc for this topic" plus supersession candidates, with reasons.
9. **Morning Review:** session-grouped agent activity (commit trailers, branches, time windows, hook events), finishable to zero.
10. Finding states with **generalising dismissals**, and self-closing on fix.
11. **MCP server** with `get_context`, `search_docs`, `find_decisions`, `docs_for_paths`, `impact_of_changes`, `before_create_doc`, all token-budgeted.
12. **Claude Code hooks** (SessionStart briefing, PreToolUse duplicate guard, PostToolUse attribution, Stop impact nudge), opt-in, written to local settings with a diff preview.
13. "Copy fix prompt" on every finding.
14. Privacy: on-device only by default, a network activity log, per-repo exclusion.
15. iPhone/iPad companion: read, search, Morning Review, finding triage, flag for Mac. Works away from home Wi-Fi, with as-of stamps.
16. Menu bar dot plus a single daily digest notification.

### Should have (v1 if at all possible, otherwise v1.1)

1. On-device semantic diff ("3 facts changed") in Morning Review.
2. Decision Explorer, with extraction from ADRs, decision-ish headings and commit messages; Rejected status; quoted reasons; tripwires.
3. Plan task reconciliation.
4. Suspected contradictions between authoritative docs (on-device, labelled).
5. "Understand this repository" one-screen briefing.
6. Graveyard with a batched, previewed `git mv` archive commit.
7. One-click Verify with a dependency lockfile in the DB.
8. CLI for a pre-push hook (non-blocking) and headless CI.
9. Systems (derived subsystem pages) with one-drag merge and rename.
10. "Show me its documentation / implementation" plus a global hotkey.
11. Stale-read tracking and the token-waste meter.

### Could have (v1.x–v2)

1. Idea Registry (high-precision extraction only).
2. Claims and evidence for authoritative docs.
3. BYO-key deep audits with a payload preview.
4. Time machine ("docs as of commit or date").
5. Knowledge handover pack.
6. Cross-repo rule consolidation.
7. Session transcript provenance (opt-in).
8. Shareable annotations file.
9. Local HTTP API documented for third-party IDE plugins.
10. Quality benchmarking and due-diligence report.
11. Impact simulation ("what if we removed X").

### Won't have (v1), and some never

- **Never:** auto-delete or auto-move docs; injecting frontmatter; requiring tagging; uploading without per-action consent; a mandatory account.
- **Won't (v1):** a rich WYSIWYG Markdown editor (a raw editor is fine); a global knowledge-graph visualisation as a primary screen; an activity heatmap; a 0–100 aggregate health score; doc "quality" nagging; knowledge decay prediction as a visible feature (use it internally for ranking); decision trees; project archaeology; a live background-intelligence feed; editing or AI on the companion; team features.

---

## 12. Closing note to the room

Test every proposed feature with one question: **does it reduce the number of docs I have to read to know what's true, or does it add one more thing to look at?** The first kind I'll pay for. The second kind I'll mute. The guiding question in `ideas.more.md` is right. From where I sit, the answer is that the app watches, the agents edit, and I only make the decisions.
