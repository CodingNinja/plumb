I think there's another level we haven't explored yet. We've been thinking about how to manage documentation, but what if we treated the repository as a **living, queryable record of everything that has happened during software development?**

There are some features here that could make this considerably more interesting than a documentation management tool.

Here are 15 more ideas I'd investigate.

# **1. The ideas we've forgotten**

Potentially very valuable

AI coding sessions generate enormous amounts of ideas that never become implementation.

An agent might investigate five approaches, choose one, and leave the other four buried in a conversation or an investigation document.

What happens to those ideas?

I'd build an **Idea Registry**.

It identifies:

- Proposed features.
- Alternative implementations.
- Rejected architectural approaches.
- Unresolved questions.
- Experiments that were abandoned.
- Ideas that were postponed.

Each idea becomes a searchable object with a lifecycle:

**Idea: Replace polling with CAN event subscriptions**

Deferred

**Origin:** `CAN_ARCHITECTURE_INVESTIGATION.md`

**Original reasoning:** Reduce unnecessary bus traffic.

**Alternatives considered:**

- Periodic polling
- Event subscriptions
- Hybrid approach

**Why deferred:** Hardware support not yet established.

**Related implementation:** `can_monitor.cpp`

**Revisit condition:** Hardware captures demonstrate subscription support.

Imagine asking:

> What good ideas have we previously discussed but never implemented?

That's a fantastic capability.

# **2. Decision archaeology**

This is related to provenance, but goes deeper.

Software repositories are full of decisions without an explicit record of why they were made.

For example:

- Why did we choose SQLite?
- Why did we reject PostgreSQL?
- Why does this subsystem use a separate service?
- Why is this function deliberately synchronous?
- Why are we using this particular protocol?

The application could identify decisions from:

- ADRs.
- Git commit messages.
- Investigation documents.
- Implementation plans.
- Code comments.
- Agent-generated discussions, if explicitly integrated.

I'd create a **Decision Explorer**.

You could browse decisions by:

- Subsystem.
- Date.
- Author or agent.
- Status.
- Alternatives considered.
- Related implementation.
- Whether the original reasoning is still valid.

A particularly useful feature: when an agent proposes something that was previously rejected, warn it and show the original reasoning.

# **3. The documentation diff nobody has built**

Git diffs are line-oriented.

But developers think in terms of concepts.

Suppose an agent changes 800 lines of Markdown.

A normal diff tells you what text changed.

Our application could tell you:

**Semantic change report**

ENGINE_ARCHITECTURE.md

12 changes

Added

**New subsystem**

The engine now has an independent telemetry processing service.

Changed

**Communication model**

Previously described as polling; now described as event-driven.

Removed

**Deprecated component**

Legacy telemetry gateway removed from the architecture.

The application could also compare the meaning of documents across commits.

This would be useful when agents rewrite entire documents instead of making small edits.

# **4. Documentation observability alerts**

Think of this as monitoring for knowledge.

Instead of requiring someone to open the application and inspect documentation health, it actively surfaces problems.

Examples:

- An authoritative architecture document now references deleted code.
- An agent created three documents with overlapping content.
- A document has changed substantially without updating its related documentation.
- A previously verified claim has lost its supporting evidence.
- A project has accumulated 20 unreviewed investigations.
- A document was renamed but external links still point to the old path.

I'd support:

- macOS notifications.
- A menu bar status indicator.
- A daily documentation health summary.
- Optional Git hooks.
- Optional CI checks.

The menu bar concept is particularly appealing.

**Repository health**

Healthy

# **87/100**

Illustrative aggregate health score

Documents indexed\
**148**

Changes awaiting review\
**4**

Broken references\
**0**

Potentially stale documents\
**7**

# **5. Project memory capsules**

This is a really interesting one.

Imagine every subsystem having its own automatically maintained memory capsule.

For example:

`/knowledge/engine-trim/`

Contains:

- What the subsystem does.
- Important architectural decisions.
- Relevant documentation.
- Relevant source files.
- Known limitations.
- Outstanding questions.
- Historical changes.
- Current implementation status.

Not necessarily a physical directory. It could be a generated view over the database.

When an AI agent starts working on engine trim, it gets a compact, relevant context package instead of reading 40 random Markdown files.

**This could dramatically improve coding-agent context efficiency.**

# **6. Knowledge decay prediction**

We discussed staleness detection, but what about predicting which documentation is likely to become stale?

Some documents are much more sensitive to code changes than others.

For example:

| Document                  | Expected stability  |
| ------------------------- | ------------------- |
| Project philosophy        | Very high           |
| Architecture overview     | Medium              |
| API reference             | Low                 |
| Implementation plan       | Very low            |
| Protocol specification    | Depends on protocol |
| Installation instructions | Medium              |

The app could learn from historical patterns.

For example, if a particular document has needed updating after 80% of changes to a subsystem, it should receive higher monitoring priority.

This gives us a predictive maintenance model rather than just reactive stale-document detection.

# **7. A repository knowledge API**

I wouldn't limit this to MCP.

I'd expose a local API that other tools can consume.

For example:

```
GET /repositories
GET /documents
GET /documents/{id}
GET /documents/{id}/history
GET /documents/{id}/relationships

GET /knowledge/search?q=engine+trim
GET /knowledge/decisions
GET /knowledge/unresolved
GET /knowledge/health

POST /audits
POST /verification
```

Potential integrations:

- VS Code extensions.
- JetBrains IDEs.
- Claude Code.
- Codex.
- Cursor.
- GitHub Actions.
- Custom developer tooling.

The Mac application becomes the local knowledge server for your development environment.

# **8. The document dependency lockfile**

This is a slightly unusual idea.

Package managers have lockfiles to record exact dependency versions.

Why shouldn't important documentation have a similar concept?

Imagine an architecture document depending on:

- `engine_controller.cpp`
- `can_protocol.hpp`
- `engine_config.yaml`

When the document is verified, record the exact commit or content hashes of those dependencies.

For example:

```
verified_against:
  commit: a83f21d
  dependencies:
    - path: src/engine_controller.cpp
      hash: 7f82a1
    - path: src/can_protocol.hpp
      hash: 2a901c
```

Now you can reliably identify whether the implementation has diverged from the state against which the document was verified.

I'd store this in the application database initially, rather than forcing metadata into every Markdown file.

# **9. Documentation simulations**

Here's a more experimental idea.

What if you could ask:

> What would happen to our documentation if we removed this subsystem?

The app could simulate the impact.

It identifies:

- Documents referencing the subsystem.
- Architecture diagrams containing it.
- API guides depending on it.
- Decisions that mention it.
- Other components that might become undocumented.

Similarly:

> What if we renamed this module?

The app could show the documentation changes that would probably be required.

This is effectively documentation impact simulation.

# **10. Documentation quality benchmarking**

I'd like to see the application measure more than freshness.

For example:

| Metric          | What it measures                                   |
| --------------- | -------------------------------------------------- |
| Discoverability | Can developers find the right information?         |
| Coverage        | Are major subsystems documented?                   |
| Consistency     | Do documents agree?                                |
| Traceability    | Are claims connected to implementation?            |
| Completeness    | Are prerequisites, examples and workflows present? |
| Maintainability | Is documentation structured and manageable?        |
| Authority       | Is there a clear source of truth?                  |

You could generate a repository documentation report.

This could even be useful in engineering due diligence or when taking over an unfamiliar codebase.

# **11. The unusual ideas**

These are less conventional, but I wouldn't dismiss them.

[Graphify: Bringing Knowledge Graphs to AI-Assisted Engineering](https://images.openai.com/static-rsc-4/YHVKUXHqRkm4eWS9Cs_LDE9nehvpkdBYCEGdbCV3TwLlzABH4qOgeIe2w7IruMxn6ZQZp-xCdXrTcbnRmp7-M8ERAimiemPf6cmzybDUbHvIxhBkhDn8lYMKCgi_1JVBi6zFUETLQF5NC275ZtgAjwpQR3qyOoH1MLDY7yJvcT8?purpose=inline)

**11. Knowledge islands**

Detect isolated groups of documentation that have no relationship to the rest of the repository. They may represent forgotten subsystems, abandoned experiments or poorly integrated features.

[Micro Labs AI - O Primeiro Copiloto Visual para Arquitetura de Software](https://images.openai.com/static-rsc-4/TyHy-FlJZm5yGftX3Rg7PFNts0FxyqFLZeoBagqwtSrVRggmwsNAOKa8trNrrtpY-6gIuAoG-axxsB5zbUR_9RDZMtnxl6ZN4YB_2eylsWyE_4qr6CpULPgLa7_Zx7_OqG1Kdms-FqRJPWbqP4jgJsVToKhNDWzwymVdPoXEUhE?purpose=inline)

**12. Decision trees**

Reconstruct why particular architectural choices were made, including alternatives rejected and assumptions that influenced the decision.

[Bytedocs - Next Generation API Documentation](https://images.openai.com/static-rsc-4/OwjZGdSYTHaknKrJGRen071-iye4R0PEPEgd6mso3IpVVhssm0x_UEQDszedpG-QEJn2xA17H5nafLEBPWXmfhJl2eTfQtUUeMARk7p6ZsVz02B9deUXmVDnDw3_SZFJHIm3AN4qeFu8mSTs30VsagO9BChjDTYn2ZAaSUSasHo?purpose=inline)

**13. Knowledge questions**

Ask questions that require multiple sources: "Which parts of this system are implemented but undocumented?" or "What assumptions have never been verified?"

[Nebulis Tech](https://images.openai.com/static-rsc-4/n7eU7TBwUDgQfwniihVoF7eWEpwoyft0zJ4FqaoOhWPh4QzzIQN7mQQrwABr3FS2TwqVBc3OW12hDIpmy1RT8eezyRkxdKD9zjXcIeYqxCpsIV20CpaoSMzvOTOIkD2xpBqy1tRSS8SpIRvbw8jqC4kMd27c76oVdaTizy8p7UM?purpose=inline)

**14. Project archaeology**

Reconstruct abandoned features, incomplete implementations and historical development trajectories.

[Porthole | Blakeist](https://images.openai.com/static-rsc-4/HEY1Wtc9IGJaH1pasfmiaFS9MokVgJbvz0dS8jxfOpfitWhX8fcfjbKeTtrOWaBbWUyE52BfgdniR_fnHmt94nEswzrMBIgowjrB2Rmo-2w3GvW1b0IttCfMIrKbgek9hn5urbOd01hzf5qr6uP-ijc4yoDPWYRMMsBxve4Xsto?purpose=inline)

**15. Knowledge handover**

Generate an automatically maintained handover for a developer or agent taking over a subsystem, including risks, open questions and important historical context.

# **12. One thing I'd seriously consider: a knowledge-first interface**

We've been designing around documents.

I wonder if that's the wrong primary navigation.

Instead of:

- Files
- Folders
- Markdown documents

What if the primary navigation became:

- Systems
- Concepts
- Decisions
- Investigations
- Specifications
- Plans
- History
- Issues

Documents would still exist, but they'd become the underlying source material.

For example, clicking **Engine Trim** would show:

# **Engine Trim**

Implemented

Subsystem · 12 related documents · 8 source files

**Overview**

Controls engine trim positioning and exposes trim state to the helm interface.

**Knowledge**

- 3 architecture documents
- 2 protocol specifications
- 4 investigations
- 3 implementation plans

**Important decisions**

- Use SmartCraft trim position messages.
- Keep the control interface independent of the engine gateway.

**Outstanding questions**

- Is position calibration persisted?
- Does the system support multiple engines?

**Health**

Documentation coverage

Good

Freshness

Review

Conflicting claims\
**1**

This would make the application feel like an interactive map of the project's knowledge rather than an elaborate file browser.

# **13. My new priority ranking**

If I were now deciding what makes it into the product roadmap, this is how I'd rank the additional concepts.

| Feature                       | Priority | Why                                        |
| ----------------------------- | -------- | ------------------------------------------ |
| Document intent and lifecycle | Critical | Understand what files actually represent   |
| Authority and supersession    | Critical | Prevent agents trusting outdated knowledge |
| Agent integration             | Critical | Makes the index actively useful            |
| Branch-aware indexing         | High     | Essential for modern agent workflows       |
| Semantic document diffs       | High     | Understand actual knowledge changes        |
| Decision archaeology          | High     | Recover lost reasoning                     |
| Knowledge capsules            | High     | Better agent context                       |
| Claim/evidence tracking       | High     | Establish confidence in documentation      |
| Documentation API             | High     | Ecosystem integration                      |
| Repository onboarding         | High     | Immediate standalone value                 |
| Knowledge decay prediction    | Medium   | Advanced maintenance                       |
| Documentation simulations     | Medium   | More advanced workflows                    |

## **14. The question I'd use to guide the entire product**

I think we've arrived at a much more interesting question than the one we started with.

Instead of asking:

*How do we help developers manage Markdown files?*

Ask:

**How do we ensure that an AI-developed software project never loses track of what it knows, why it knows it, what it has decided, and whether that knowledge is still true?**

That gives us a much stronger product identity.

And one architectural principle I'd preserve above everything else:

**The knowledge database must be derived, explainable and rebuildable.**

No mysterious AI-generated truth database. No hidden state that only this application understands. Every relationship, finding, score and conclusion should be traceable to actual repository evidence or explicitly identified as an AI hypothesis.

That will make this useful long after the novelty of AI-generated Markdown wears off.