One more dimension we haven't designed for: **who is reading.**

Everything so far assumes one kind of consumer, a developer sitting in the repository. But the knowledge inside a repository is consumed by very different people (and machines), and they need very different things from the same underlying facts.

# **1. The idea: audience lenses**

I'd introduce **lenses**: different views of the same knowledge model, tuned to the consumer.

"I'm a PM." "I'm a developer." "I'm the tech lead." "I'm new here." Each gets a different home screen, a different emphasis and different language, but **the same derived, explainable, rebuildable knowledge underneath**.

A lens is NOT a separate app, a separate database or a permission system. It's a presentation layer over the same evidence.

# **2. Who consumes repository knowledge?**

| Consumer | What they're trying to do | What they care about | What they don't care about |
| --- | --- | --- | --- |
| **Developer / builder** | Change code safely | Docs affected by my change, freshness, broken references, "show me the implementation", agent sessions, diffs | Roadmap framing, plain-language digests |
| **Tech lead / architect** | Keep the system coherent | Authority and conflicts, decisions, supersession, contradictions, coverage map, quality scorecard | Individual typo-level findings |
| **Product manager / owner** | Know what exists, what's planned, what was decided | Features and their status, plans (proposed → in progress → done), decisions and rejected ideas, open questions, "what changed this week" in plain English | Symbols, commit SHAs, file paths, line diffs |
| **Newcomer / onboarding** | Get productive fast | "Understand this repository", a reading path in order, glossary of concepts, subsystem handovers | Health metrics, triage |
| **Reviewer / auditor / due diligence** | Judge the state of the knowledge | Quality benchmark report, traceability, verification coverage, risk areas | Day-to-day inbox |
| **AI coding agent** | Get correct context cheaply | Authoritative docs only, memory capsules, token budget, previously rejected decisions | Anything visual |

That last row is the interesting one: **we've already designed a lens.** MCP tools, memory capsules and the knowledge API are just the agent's lens. Treating human roles the same way unifies the whole design.

# **3. What a lens actually changes**

Keep lenses declarative (a `LensDefinition`), composed from the same components, so they're cheap to build and maintain:

- **Home screen:** which modules appear and in what order (PM: "This week in plain English", plans board, decisions; Dev: inbox, "affected by your working changes", broken references).
- **Sidebar:** which sections are visible and in what order. The knowledge-first sections (Systems, Decisions, Plans) suit PMs and leads; the documents and timeline sections suit developers.
- **Default filters:** e.g. the PM lens hides session notes, scratchpads and agent instruction files by default.
- **Detail level:** whether commit SHAs, paths, symbols, hashes and line diffs are shown or abstracted ("updated 3 times this week by agents").
- **Language:** terminology mapping ("Findings" → "Things to check", "Superseded" → "Replaced by").
- **AI summaries:** an `audience` parameter on summary/semantic-diff generation. The same doc gets a PM summary vs a developer summary. Generate on demand and cache per content hash + model id + prompt version + **audience**.
- **Reader adornments:** claim highlights, evidence gutters and freshness markers are on for dev/lead and quieter for PM.
- **Notifications and digests:** a PM gets a weekly digest; a developer gets "your change affected 3 docs"; a lead gets "new conflict between authoritative docs".

**Anti-hiding rule:** lenses change emphasis, never truth. A critical finding (for example, the authoritative architecture doc references deleted code) surfaces in every lens, phrased for that audience.

# **4. A feature that falls out of this: audience coverage**

Once documents are classified by which audiences they serve (intent → audience mapping, plus AI assist), we can detect **audience gaps**:

- "Engine Trim has 12 developer docs but nothing a PM can read."
- "There is no newcomer entry point for the CAN subsystem."
- "Every plan document is written for agents, not humans."

This is a genuinely new kind of documentation-coverage insight, and it's cheap once lenses exist.

# **5. Is it worth it? Is it possible?**

**Possible:** yes, and cheaply, *if* it's designed in from the start. The knowledge model already has intents, subsystems, decisions, ideas, plans, findings and health. A lens is mostly configuration plus an audience parameter on a few AI tasks. Bolting it on later would be expensive (hard-coded home screens, hard-coded terminology).

**Worth it:** yes, but with an important reality check:

1. **The solo vibe-coder wears every hat.** The most common user is one person who is their own PM, lead and developer. For them, lenses are really **modes**: *Build* (I'm changing code), *Plan* (what's planned/decided/next), *Review* (what did my agents write, is it coherent?), *Learn* (I've forgotten how this part works). That alone justifies the feature.
2. **Real PMs often don't have the repo cloned or a dev setup.** A PM lens only matters if PMs can reach it. Paths, in order of cost:
   - The PM clones the repo and points the app at it (works in v1, no extra infrastructure).
   - The PM reads through the iPhone/iPad companion paired with *their own* Mac (v1).
   - **Export a read-only knowledge report / static snapshot** (HTML/PDF) from the Mac for stakeholders (v1.x).
   - True team sharing (shared annotations, a hosted read-only knowledge site) is Later, and would need its own privacy design.
3. **Don't make the user configure anything.** Ask one optional question at onboarding ("What brings you here? Building / Planning / Reviewing / Learning"), offer a lens switcher in the toolbar and command palette (⌘1–⌘4 or similar), and remember the choice per window and per device.

# **6. What I'd put in v1 vs later**

| Scope | Lenses |
| --- | --- |
| **v1** | The `LensDefinition` architecture plus an `audience` parameter on AI summaries. Built-in lenses: **Build (developer)**, **Plan (product)**, **Review (lead/architect)**, **Learn (newcomer)**. The agent lens already exists via MCP/API. A lens switcher on the Mac and the companion. |
| **v1.x** | Audience coverage gaps; audience-targeted exports (PM weekly report, onboarding pack); user-customisable lenses (saved sidebar, filters, home modules). |
| **Later** | Shareable lens definitions checked into the repo (e.g. `.<app>/lenses/*.json`), team sharing, hosted read-only knowledge site. |

# **7. Questions for the design team**

- Do lenses map 1:1 to roles, or to modes (Build/Plan/Review/Learn)? I lean toward **modes, named so roles recognise themselves**.
- Is the knowledge-first navigation (Systems/Decisions/Plans) the *Plan/Review* lens's default, with document-first as the *Build* lens's default? That could resolve the IA debate neatly.
- Which AI tasks need an audience parameter? Probably summaries, semantic change reports, handovers and onboarding, but NOT classification, claims or findings, which must stay audience-independent facts.
- How does the iPhone app present lenses? A PM on a phone reading the weekly "what changed" digest may be the single best companion use case.
