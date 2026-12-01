An idea to explore: an **AI Router**.

**Every AI call in the app goes through one router, and rules decide which model handles it.**

The app makes many kinds of AI calls: classification, summaries, claim extraction, semantic diffs, audits, transcript reviews and onboarding. A user might want different models for different jobs, such as on-device for quick tagging and a bigger model for deep audits. The app shouldn't hard-code that. It should **route**.

# **1. The idea**

- No feature talks to a model directly. Each one asks the router: "I need *this task* done, with *these requirements*."
- The user configures models once. The app doesn't care who provides them; a model is just "an endpoint with some capabilities".
- **Rules** map calls to models.

# **2. Rules**

Simple to start, more expressive as needed:

- **By task:** "Classification → model A. Audits → model B."
- **By repository:** "This repo → on-device only."
- **By condition:** "If the input is too big for the model → chunk it, or use the larger model."
- **By budget:** "Once the monthly cap is reached → fall back to model A."
- **Fallback:** "If model B is unavailable → use model A, or queue the work for later."
- **One-off override:** "Run this audit with…" from the menu, without changing the rules.

A sensible default is three tiers (**Fast / Balanced / Deep**): tasks ask for a tier and the user picks a model per tier. Per-task rules are for people who want them.

# **3. Why a single router is worth it**

- **One privacy gate.** All AI traffic passes through one place, so "this repo never leaves the device", consent and secret redaction are enforced once, everywhere.
- **One activity log.** Every AI call is recorded: which task, which model, what was sent.
- **Provenance.** Every AI result records which model produced it, so users always know where an interpretation came from, and changing a rule never silently rewrites past results.
- **AI stays optional.** If a routed model is unavailable, the router falls back or queues the work, and the deterministic product keeps working.
- **Easy to compare.** The eval fixtures can be run through different routes to see which model is good enough for which task.

# **4. Scope**

| Scope | What ships |
| --- | --- |
| **v1** | The router abstraction: all AI calls go through it. On-device as the default. Tier-based rules. Per-repo "on-device only" rule. Fallback/queue. Activity log. Provenance labels. |
| **v1.x** | Per-task and conditional rules, budgets, "Run with…" overrides, and route comparison using the eval fixtures. |

**Guiding principle:** *Features say what they need; rules decide which model does it; the router enforces privacy and records who did what.*
