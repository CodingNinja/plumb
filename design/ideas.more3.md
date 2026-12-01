I think we've now covered most of the obvious documentation-management features. I'd take the next step and explore some more ambitious ideas — things that could make this app genuinely indispensable rather than just a nice developer utility.

The question I'd ask is:

**What if the app could understand the entire lifecycle of knowledge in a software project, from the moment an idea is proposed until the implementation is retired?**

Here are some new directions.

## **1. A black box recorder for software projects**

Very interesting

Imagine being able to rewind your repository and understand not just what changed, but what happened.

The app continuously builds a timeline from:

- Git commits and branches.
- Markdown document creation and modification.
- Agent-generated changes.
- Architectural decisions.
- Tests added or removed.
- Dependencies introduced or removed.
- Features implemented or abandoned.
- Documentation verification events.

You could select any point in time and ask:

> What did we know about this subsystem on 14 August?

Or:

> Why did we change from approach A to approach B?

This is essentially a flight recorder for software development.

It becomes particularly valuable when a project has been heavily developed by AI agents and nobody remembers why something was done.

## **2. A knowledge debt calculator**

Technical debt is widely understood. Knowledge debt is less visible.

Knowledge debt accumulates when:

- Code exists without explanation.
- Decisions have no recorded rationale.
- Multiple documents describe different architectures.
- Important discoveries exist only in chat histories.
- An agent makes a change without documenting the implications.
- Nobody can confidently explain a subsystem.

I'd introduce a concept called **Knowledge Debt**.

**Repository knowledge health**

# **72/100**

Illustrative score, not a universal quality metric.

Undocumented implementation

High

Unexplained decisions

Medium

Contradictory documentation

Low

Unverified assumptions

High

Orphaned knowledge

Medium

More importantly, show the cost of the debt:

- How long does it take to understand a subsystem?
- How often do developers rediscover existing decisions?
- How many agent tasks require clarification?
- How many changes cause unexpected regressions because of undocumented dependencies?

The objective isn't to produce a meaningless score. It's to identify where missing knowledge is slowing development.

## **3. A repository question-answering debugger**

Most AI coding tools can answer questions about code, but they don't necessarily distinguish between fact, intention and speculation.

Build a question interface that answers with evidence.

For example:

**Question:** Why does the engine controller send this message every 100ms?

**Answer**

Partially verified

The controller transmits the message at approximately 10Hz. The current implementation uses a periodic scheduler.

**Evidence**

- **Implementation**

  `EngineController.swift` — timer configured for 100ms.
- **Capture**

  `idle-engine-01.asc` — observed transmissions at approximately 100ms intervals.
- **Documentation**

  `protocol-timing.md` — describes a 10Hz transmission rate.

The reason for choosing 10Hz has not been established.

The last sentence is important.

A system that confidently says "we don't know why" is more useful than one that invents a plausible explanation.

## **4. A documentation change impact simulator**

Instead of just detecting that a file changed, let developers explore the consequences of a proposed change.

For example:

> What if we replace SQLite with PostgreSQL?

The app could identify:

- Architecture documents affected.
- Setup guides affected.
- Environment variables that would change.
- Agent instructions that reference SQLite.
- Tests that assume SQLite.
- Diagrams that show the existing database.
- Decisions that previously rejected PostgreSQL.

This could work against an uncommitted proposed change, too.

Think of it as a change impact preview, before the developer or agent commits to an implementation.

## **5. An AI agent activity monitor**

I think this could be a very strong feature given how repositories are being developed now.

The app observes what coding agents are doing and builds a readable history of their activity.

**Agent activity**

Codex

Completed

11:42 AM · Implemented authentication middleware

Claude Code

Working

11:51 AM · Refactoring API handlers

**Documentation consequences**

- 4 source files modified.
- 1 architecture document potentially affected.
- 2 API documents potentially affected.
- No decision record created.
- No documentation verification performed.

  Illustrative activity view.

The app could eventually answer:

- What did the agents change today?
- Which agent introduced this design?
- Did an agent modify a decision that had previously been rejected?
- Which changes haven't been documented?
- Which generated files have never been reviewed?

This would require integrations with agent lifecycle hooks where available, supplemented by Git and filesystem observation. Don't pretend that filesystem observation alone can reliably identify which agent made a change.

## **6. A knowledge inheritance system**

This is a different way to think about documentation.

Rather than each document independently describing everything, allow documents to inherit context from higher-level knowledge.

For example:

```
Project
  └── Engine subsystem
       ├── Architecture
       ├── Communication protocol
       │    ├── Message definitions
       │    └── Timing requirements
       └── Device implementation
            ├── Hardware interface
            └── Firmware
```

A document about a particular message shouldn't need to repeat the entire communication architecture.

The app could show inherited context, detect when a child document contradicts its parent, and explain which assumptions it relies on.

This could make large documentation repositories considerably easier to maintain.

## **7. Documentation as a queryable database**

Markdown is a fantastic authoring format, but a fairly poor format for querying complex relationships.

I would consider extracting structured information from documents into a local database while preserving Markdown as the human-readable source.

For example, a document might describe a protocol message.

The app extracts:

- Message identifier.
- Bus.
- Transmitter.
- Receiver.
- Frequency.
- Payload length.
- Byte definitions.
- Confidence.
- Evidence references.

Now you can query:

- Show every message transmitted by the engine ECU.
- Find messages with undocumented bytes.
- Find identifiers observed in captures but absent from documentation.
- Find messages whose timing differs between engine variants.

The Markdown remains the source of truth for the authored explanation. The database becomes a queryable index of its contents.

This is especially powerful for technical documentation with repeated structured concepts.

## **8. A knowledge marketplace inside the repository**

Not a public marketplace — a way to package and distribute useful knowledge.

Imagine being able to export a subsystem as a self-contained knowledge package:

```
engine-controller.knowledge/
├── overview.md
├── architecture.md
├── decisions.md
├── protocols/
├── source-map.json
├── evidence.json
├── dependencies.json
└── context.md
```

This package could be:

- Supplied to a new AI agent.
- Shared with another developer.
- Attached to an issue.
- Used in a code review.
- Imported into another repository.
- Archived alongside a release.

It would be a portable knowledge snapshot, not just a collection of Markdown files.

## **9. Make the app understand uncertainty**

This is one of the more important ideas.

Documentation systems generally treat information as either present or absent.

But software projects contain enormous amounts of uncertainty.

For example:

| Statement                                   | Confidence        |
| ------------------------------------------- | ----------------- |
| The device uses CAN                         | Confirmed         |
| Message is transmitted at 10Hz              | Observed          |
| Byte 3 represents trim position             | Strong hypothesis |
| Byte 4 is reserved                          | Unknown           |
| Message is supported on all engine variants | Unverified        |

Imagine an uncertainty map showing which parts of the project are well understood and which are still based on assumptions.

It could also distinguish:

- Unknown because nobody investigated.
- Unknown because evidence is unavailable.
- Unknown because evidence conflicts.
- Unknown because implementation differs by version.
- Unknown because the behaviour hasn't been tested.

This is far more meaningful than a generic documentation completeness percentage.

## **10. A repository memory that survives the team**

Consider the lifecycle of a project:

1. Someone discovers something.
2. They discuss it with an AI agent.
3. An implementation is created.
4. A decision is made.
5. A workaround is introduced.
6. The original developer leaves.
7. Six months later, another agent changes the workaround.

The reasoning is gone.

Your app could capture the important knowledge transitions and preserve them independently of the people or AI sessions involved.

Not every conversation needs to be stored. The goal is to capture durable knowledge:

- Decisions.
- Discoveries.
- Rejected approaches.
- Unresolved questions.
- Assumptions.
- Verified behaviour.
- Reasons for workarounds.

This could be the foundation of a genuine project memory.

## **11. Five ideas I'd investigate before committing to the product**

These are the ideas I think have the greatest potential to change the product's direction.

| Concept                             | Why it matters                                                        |
| ----------------------------------- | --------------------------------------------------------------------- |
| **Project flight recorder**         | Preserves the history and reasoning behind changes.                   |
| **Instruction debugger**            | Prevents bad instructions from corrupting future AI-generated work.   |
| **Knowledge debt**                  | Makes the cost of undocumented systems visible.                       |
| **Evidence and uncertainty engine** | Distinguishes facts from assumptions and guesses.                     |
| **Executable documentation**        | Provides actual verification rather than subjective freshness scores. |

My bigger product thesis is this:

**The next generation of software repositories won't just contain code and documentation. They'll contain a continuously maintained model of how the software works, why it works that way, and how confident we are in that understanding.**

Your app could be the interface and infrastructure for that model.

And I would deliberately keep the underlying knowledge model independent of Markdown. Markdown is how people currently write knowledge; it shouldn't dictate how the application understands it.