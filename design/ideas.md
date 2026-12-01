I think we've covered the obvious features, but there are some much bigger opportunities — and a few architectural problems that could completely change how I'd build this.

The biggest thing I think we've overlooked is this:

**A repository isn't just a collection of files. It's a history of decisions, experiments, implementations, assumptions and abandoned ideas.**

Markdown happens to be where a lot of that knowledge gets written down.

If we only build a better Markdown browser, we'll miss a lot of the value.

I'd think about the following areas before committing to the architecture.

# **1. We're overlooking the different types of knowledge**

Not all Markdown files are documentation.

This is a really important distinction.

Consider a repository that's been heavily developed with AI agents. It might contain:

| File                     | What it actually represents |
| ------------------------ | --------------------------- |
| `README.md`              | Project introduction        |
| `ARCHITECTURE.md`        | Current system description  |
| `ADR-001.md`             | An architectural decision   |
| `INVESTIGATION.md`       | Research and hypotheses     |
| `IMPLEMENTATION_PLAN.md` | Intended future work        |
| `TODO.md`                | Outstanding work            |
| `AGENTS.md`              | Instructions for AI agents  |
| `CLAUDE.md`              | Agent-specific context      |
| `CHANGELOG.md`           | Historical record           |
| `SESSION_NOTES.md`       | Temporary working memory    |
| `PROTOCOL.md`            | Technical specification     |
| `DESIGN.md`              | Proposed design             |

These are fundamentally different knowledge objects.

For example, an implementation plan shouldn't be considered stale simply because the code has changed. It might be completed.

An investigation might contain hypotheses that were never validated.

An architecture document might be authoritative.

An agent instruction file might be actively influencing every future coding session.

**I'd introduce the concept of document intent.**

Every document gets an inferred intent, lifecycle and authority level.

This would allow us to build much smarter tools than simply categorising files by folder.

# **2. The missing concept: authority and conflicting truth**

Very important

Imagine these four documents:

- `docs/architecture.md`
- `docs/architecture-new.md`
- `docs/architecture-final.md`
- `docs/architecture-final-v2.md`

All describe the same system, but differently.

Which one should an AI agent trust?

Which one should a developer trust?

Which one represents the actual implementation?

We need to distinguish:

- What was proposed.
- What was decided.
- What was implemented.
- What was verified.
- What was superseded.

I'd introduce an **Authority Engine**.

For every document, the application tries to establish:

1. Is this authoritative?
2. Does another document supersede it?
3. Is it describing current or proposed behaviour?
4. Has it been verified against the implementation?
5. Is there evidence supporting its claims?
6. Are there competing descriptions?

An example:

**Engine Architecture**

Authoritative

Architecture

**Supersedes**

`OLD_ENGINE_ARCHITECTURE.md`

**Supported by**

- `engine_controller.cpp`
- `engine_config.hpp`
- Git commit `a83f21d`

**Conflicts detected**

\- `ENGINE_DESIGN_PROPOSAL.md` describes a different control flow.

Illustrative example.

This is especially important when agents consume documentation. We don't want an agent reading an abandoned investigation and treating it as the project's current architecture.

# **3. Branch-aware documentation**

This is a substantial architectural consideration.

Repositories have branches, worktrees, pull requests and sometimes multiple agents working simultaneously.

Imagine:

- Agent A is implementing a new CAN decoder.
- Agent B is documenting the existing CAN protocol.
- You're experimenting with a new architecture in another worktree.
- Main contains the previously released implementation.

A single documentation index could easily mix these realities together.

I'd make the knowledge index branch-aware.

[GitKraken’s Git Tools Free For Students - GitHub Student Dev Pack | GitKraken](https://images.openai.com/static-rsc-4/2N3Ip9Xx4QYnbGzEviG8OGWgdFI9ISVIT8BqpJ-EAvPZwj_DOg1VVpWH1HRv9SJ1IR-9dZ7EwR7Cg26QhuvCzd-1dEQdKDbUlLzMywG3VhZd7X7KhVLDPsPYz1gmeBD3WuAtsnWsFVESfKPpVAMrV5fbXvAbwY0VwSnnKjz0Y5I?purpose=inline)

[gitkraken.com](https://www.gitkraken.com/github-student-developer-pack-bundle?utm_source=chatgpt.com)

For every document, understand:

- Which branch contains it?
- Which commit introduced it?
- Is it modified locally?
- Does it exist in another worktree?
- Has it been merged?
- Does it conflict with documentation on the main branch?

This also creates a very interesting feature:

**Documentation changes that haven't made it into main.**

You could see documentation being written by different agents before their work is merged.

I'd make the index repository-centric, with branch-specific snapshots rather than one global record of the current file state.

# **4. Document claims and evidence**

This might be my favourite new idea.

Instead of treating a Markdown file as one blob of text, we could extract individual claims.

Consider this statement:

> The engine broadcasts trim position at 10Hz using CAN identifier 0x1F201.

That's a factual claim.

It should ideally have supporting evidence:

- A packet capture.
- A source-code implementation.
- A protocol specification.
- A test.
- A human verification.

Now imagine the application maintaining a relationship between that claim and its evidence.

**Claim: Trim position broadcasts at 10Hz**

Evidence supported

**Supporting evidence**

`trim_broadcast.cpp`

`capture_20261110.md`

`a83f21d`

**Evidence status**

The source implementation has changed since the claim was last verified.

Reverification recommended

This is much more sophisticated than document-level staleness.

A document might have 30 claims, of which 27 remain correct and three need investigation.

We could show exactly which paragraphs need attention.

I'd call this a **Knowledge Provenance System**.

It would be particularly powerful for technical repositories, protocol reverse engineering, security documentation and architecture decisions.

# **5. AI agents need a documentation contract**

We've talked about agents reading our knowledge base, but we haven't fully addressed how agents should contribute to it.

I would build an integration layer that coding agents can use.

Not just MCP search tools.

A proper documentation lifecycle API.

For example:

```
documentation.search()
documentation.get()
documentation.find_related()
documentation.check_freshness()

documentation.propose_change()
documentation.register_decision()
documentation.supersede()
documentation.verify()
```

An agent completing a task could:

1. Retrieve relevant existing documentation.
2. Understand which documents are authoritative.
3. Identify the documentation affected by its implementation.
4. Propose updates.
5. Register any architectural decisions.
6. Report what it couldn't verify.

The app then observes what actually changed and reconciles the agent's claims against Git.

I would also introduce a documentation quality gate.

For example, a pull request that changes 15 source files but makes no corresponding documentation updates could receive a warning.

Not necessarily a failure. Sometimes documentation genuinely doesn't need updating.

But it should be an explicit decision.

# **6. We haven't considered documentation outside Markdown**

This is a big one.

AI-generated repositories have knowledge scattered across many formats.

**Knowledge sources**

**Markdown**

README, ADRs, plans

**Agent instructions**

AGENTS.md, CLAUDE.md

**Source code**

Comments, docstrings

**OpenAPI**

API specifications

**Mermaid**

Architecture diagrams

**Configuration**

YAML, JSON, TOML

**Tests**

Executable specifications

**Git**

Commits and decisions

I'd make Markdown the first-class viewing experience, but not the limit of what we index.

For example, a `package.json` might reveal dependencies that contradict an installation guide.

A test might reveal functionality that isn't documented.

An `AGENTS.md` file might contain instructions that directly contradict the architecture document.

These are incredibly valuable relationships.

I'd use a plugin-style indexing architecture so new file types can be introduced without changing the core database.

# **7. The application needs to understand time properly**

We have talked about timelines, but I think there's an opportunity for something much more interesting.

A repository has several different kinds of time:

- When a document was created.
- When something was proposed.
- When a decision was made.
- When something was implemented.
- When something was verified.
- When something was superseded.

These dates aren't interchangeable.

Imagine a document created in January describing a proposed architecture. The implementation doesn't arrive until March. The architecture is verified in April.

The document's modification date doesn't tell us much about its actual lifecycle.

I'd introduce **temporal knowledge**.

You could ask:

- What did we believe the architecture was in February?
- When did we decide to change the protocol?
- When was this feature actually implemented?
- Which documents were authoritative at a particular commit?
- What knowledge did the repository contain when a particular release was made?

This is almost like having a historical knowledge browser.

And because we have Git, much of the underlying data is already available.

# **8. A documentation dependency map**

The knowledge graph we discussed needs another dimension: impact.

Imagine a developer changes a source file.

The application knows:

```
engine_controller.cpp
    |
    +-- ENGINE_ARCHITECTURE.md
    |
    +-- ENGINE_SETUP.md
    |
    +-- TRIM_CONTROL.md
            |
            +-- PROTOCOL_REFERENCE.md
```

The application could calculate the potential documentation impact.

But I'd distinguish direct references from inferred relationships.

For example:

- Direct: `TRIM_CONTROL.md` explicitly links to `engine_controller.cpp`.
- Structural: `TRIM_CONTROL.md` describes the same subsystem.
- Semantic: an AI model believes the two files discuss related concepts.

These need different confidence levels.

This could become a fantastic feature:

**Show me everything potentially affected by this change.**

It could work for individual files, Git commits, pull requests and entire subsystems.

# **9. Documentation shouldn't just be read — it should be experienced**

I think there's a UX opportunity beyond a traditional three-column file browser.

I'd introduce a few alternative ways to explore the repository.

[Views · KnowledgeCanvas/knowledge Wiki · GitHub](https://images.openai.com/static-rsc-4/qbyNJyv9xzIn7wdC5k20RmubCMLOiQKzTFMC3R2gVrd1lVeAqvMDm5S0-smG0JUSg-c7pBcfGWXxBL1dcTiBHyVqFK4wj75uvv-hzLuGwx_BU7ek-iBskpruwZsXXsvvWbOIwowGGG8GPUjEYOZBzlvCR1n5F_t_Tnrm5zvRkks?purpose=inline)

**Knowledge cards**

Browse documents as cards with summaries, categories, lifecycle states and relationships. Much easier to scan than filenames.

[Visual Mode for Your Context Management: Manage Your Team Knowledge like Wiki](https://images.openai.com/static-rsc-4/vNYfZOv0SEposYRFwtYQ8s5m5h5yc03JqWQOhtBYDIzEY2O9N8-0aByw9j6yQNyktUglOp43UTUJ3sEUieVN6zl5N4UdzUZTZz7StgZ0TEH9vTW_lv5d3GM7aAYQE-uvnwPlSRyg_AspRkW-xO3w649byljHdc4uO8UIJmuIBIU?purpose=inline)

**Time machine**

Explore documentation as it existed at different points in the repository's history.

[GitHub - KnowledgeCanvas/knowledge: Knowledge is a tool for saving, searching, accessing, exploring and chatting with all of your favorite websites, documents and files.](https://images.openai.com/static-rsc-4/g8gi0-kROIr11Q7oigqW_IzGB-qD0Z7qQMjT9jnvyVrgrZzmExKdofcDxcqJ2lI0T3zYTOXpbzFXFu2qrHGZQ95vxMVSd1S6CDCJspZ5A6OJWoc6ZWVeUyX1W9mjFfx8Z34M7yO6meqPb5eA0X2zj26EOWMG8We3BoDeZ8dvhpM?purpose=inline)

**Knowledge map**

Navigate concepts, documents, source files and decisions visually.

[Building an inbox to simplify support | Knock](https://images.openai.com/static-rsc-4/GEr4OR6X2H18Tj-GqlCimk3LgNiOCgC0dnTvRzvaDegJTDxdVYgt70OvUdMD2WIiyIpxRFz1CHE9qi0p5DCxn7jzreKvTWnu08IiaZzT7n8wgnvt0_tdIQEIidNkCX2oXbjjUE9etK6Mht3Q7_JzUOrUva9b-x-gf0lcfghkAyU?purpose=inline)

**Documentation inbox**

Review new documents, conflicts, stale content and suggested changes.

I'd also build a particularly useful interaction:

Select any source-code file and choose **Show me its documentation**.

Select a Markdown document and choose **Show me its implementation**.

These two directions should be equally easy.

# **10. What happens when the application is wrong?**

This is something we haven't discussed enough.

AI-generated findings can be wrong. Even deterministic staleness checks can produce false positives.

For example:

- A document references a deprecated API intentionally.
- A protocol document describes a historical version.
- An architecture document describes an intended future state.
- A source file has changed but its externally observable behaviour hasn't.
- A document is intentionally duplicated for offline use.

We need a way to distinguish:

- Confirmed issue.
- Suspected issue.
- Historical information.
- Intentional exception.
- Dismissed finding.
- Verified correct.

Every finding should have evidence and a reason.

And users should be able to say:

> This document is intentionally describing the old protocol. Don't flag it as stale.

The application should learn that this is intentional, without requiring the user to edit the actual Markdown.

I'd store these annotations in the local application database, with an optional way to share them with the repository.

# **11. Repository onboarding could be a killer feature**

Here's another idea.

You open a repository you've never seen before.

Instead of simply indexing the files, the app offers:

**Understand this repository.**

It builds an interactive introduction:

- What does this project do?
- What are its major subsystems?
- Where does the architecture live?
- What are the important design decisions?
- Which documents should I read first?
- What is currently being worked on?
- Which areas have poor documentation?
- Which documents appear abandoned?
- Where are the entry points into the code?

This could be generated progressively.

First, use deterministic analysis to identify the structure. Then use Apple Foundation Models for lightweight summaries and classification. Finally, optionally use a more capable model for a deeper architectural investigation.

Imagine being able to open an unfamiliar codebase and get a useful knowledge map within minutes.

That's a compelling standalone feature.

# **12. A few architectural decisions I'd make before writing code**

These are the things I'd be careful not to get wrong.

| Decision          | My recommendation                              |
| ----------------- | ---------------------------------------------- |
| Database          | SQLite, entirely local                         |
| File monitoring   | FSEvents with periodic reconciliation          |
| Git               | Treat Git as historical source of truth        |
| Document identity | Stable internal IDs, track renames             |
| Branches          | Separate branch/worktree snapshots             |
| AI analysis       | Cache against content hashes                   |
| Relationships     | Explicit, typed relationship records           |
| Evidence          | Store source locations and commit references   |
| File support      | Extensible indexing adapters                   |
| User annotations  | Keep separate from repository files by default |
| AI provider       | Provider abstraction, Apple by default         |
| Privacy           | No repository uploads without explicit consent |

One particularly important implementation detail: FSEvents isn't a guaranteed event-by-event audit log. Events can be coalesced or dropped. The app must periodically reconcile its index against the actual filesystem.

Also, don't make AI analysis part of the critical indexing pipeline. The app must remain perfectly usable if Apple Intelligence is unavailable.

# **13. The three biggest opportunities I think we've missed**

If I were prioritising the ideas above, these are the three I'd elevate above almost everything else.

1

**Knowledge provenance**

# **Don't just store documents. Understand why we believe them.**

Every important technical claim should ideally have evidence, an origin, a verification state and a history.

This makes the application useful for engineering knowledge, not just documentation management.

2

**Agent integration**

# **Make documentation part of the coding agent's workflow.**

Agents should query existing knowledge, respect authoritative documents, register decisions and report documentation changes.

This turns the application from a passive observer into an active participant in development.

3

**Repository time machine**

# **Understand how the repository's knowledge evolved.**

Reconstruct what was known, decided, implemented and documented at any historical point.

This could be extraordinarily useful when investigating why a system works the way it does.

# **14. The product I'd actually aim to build**

I would expand the original vision slightly.

Rather than:

*Markdown file management application.*

I'd describe it as:

**A local intelligence layer that continuously observes, organises and understands the knowledge inside software repositories.**

The product has four layers:

## **1. Observe**

Filesystem, Git, worktrees, branches, source code and documentation.

## **2. Understand**

Classification, extraction, relationships, claims, provenance and lifecycle.

## **3. Evaluate**

Freshness, conflicts, completeness, evidence and documentation debt.

## **4. Act**

Search, explain, audit, recommend, notify and integrate with coding agents.

## **What I'd put in the first release**

I'd actually keep the initial release quite focused:

1. Multi-repository management.
2. Automatic Markdown discovery and indexing.
3. Beautiful Markdown browser and editor.
4. Git-backed document history and timeline.
5. Document classification and summaries using Apple Foundation Models.
6. Internal links and relationship discovery.
7. Orphan and duplicate detection.
8. Basic freshness monitoring.
9. Documentation inbox.
10. MCP server exposing the indexed knowledge.

I'd deliberately leave complex claim extraction, historical knowledge reconstruction and autonomous documentation maintenance until the foundation is proven.

**One final thought:** I'd make sure the application never becomes another place where developers have to maintain things manually. If using the tool requires developers to constantly tag files, update statuses, write metadata or maintain relationships, we've just created another documentation problem.

The application should do the observing and organising itself. Humans should only need to intervene when a decision, interpretation or verification actually requires human judgement.

That's the product I'd be excited to build.

I'd also keep an eye on Apple's Foundation Models releases as the framework evolves; improvements to context capacity, tool calling and model capabilities could materially change how much of this can run locally.

🍎Track Apple on-device AI updatesTap to set up