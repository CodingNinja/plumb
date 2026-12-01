I think there are some much bigger opportunities we haven't explored yet. The interesting shift is to stop thinking about this as a tool that manages Markdown files and start thinking about it as a tool that manages the **integrity of knowledge inside a software project**.

Here are some less obvious directions.

## **1. Make documentation executable**

One of the biggest problems with documentation is that it can look completely plausible while being wrong.

Instead of only checking whether a document has changed, check whether its claims still work.

Examples:

- A setup guide contains shell commands. Run them in a disposable environment.
- A README contains code examples. Compile or execute them.
- An API document describes endpoints. Compare them against the actual OpenAPI schema or implementation.
- A Mermaid diagram describes an architecture. Compare its declared components against the actual project structure.
- A protocol document describes a packet. Validate it against known captures or test fixtures.
- A configuration guide describes environment variables. Check that they still exist in the application.



High-value idea

**Documentation tests.**



Imagine a document showing:

**Getting started**

Verified

Installation commands

Configuration variables

Code examples

One example no longer compiles against the current API.

The important distinction: the app doesn't claim that a document is correct just because its tests pass. It verifies specific, testable claims.

## **2. Build an instruction-file debugger**

This could be an unexpectedly strong feature.

AI-generated repositories increasingly contain:

- `AGENTS.md`
- `CLAUDE.md`
- `.cursor/rules`
- `README.md`
- `CONTRIBUTING.md`
- custom agent prompts
- nested instructions in subdirectories

These files can contradict each other, duplicate instructions, or contain rules that no longer make sense.

Your app could build an **instruction map**:

**Effective instructions**

**Repository root**

AGENTS.md · 18 instructions

**Sources/Engine/**

CLAUDE.md · 7 additional instructions

**Sources/UI/**

AGENTS.md · 4 additional instructions

Conflict

**Two different test commands**

Root instructions say to run `swift test`; the UI instructions say to use an obsolete Xcode scheme.

Potentially stale

**Outdated architecture rule**

An instruction references a directory that no longer exists.

Other possibilities:

- Show which instructions apply to any given file.
- Detect duplicated instructions that could be consolidated.
- Find rules that no agent seems to follow.
- Detect instructions that contradict actual tooling.
- Show how much context an agent is consuming on instructions.
- Identify instructions that have become irrelevant after code changes.

This is particularly valuable because instruction files influence future code generation. A stale README is inconvenient; a stale agent instruction can actively generate more bad code.

## **3. Give every document a trust model**

Not all Markdown deserves equal trust.

Consider these documents:

| Document           | What it actually represents |
| ------------------ | --------------------------- |
| `architecture.md`  | Intended architecture       |
| `investigation.md` | Someone's hypothesis        |
| `protocol.md`      | Potentially verified facts  |
| `plan.md`          | Proposed future work        |
| `README.md`        | User-facing explanation     |
| `session-notes.md` | Historical observations     |

A conventional Markdown browser treats them all the same.

Your app could distinguish:

- **Observed** — directly extracted from code, configuration, or captures.
- **Tested** — verified through an executable test.
- **Confirmed** — explicitly reviewed by a human.
- **Inferred** — AI believes this is true based on evidence.
- **Proposed** — intended future behaviour.
- **Historical** — once true, no longer necessarily applicable.
- **Disputed** — conflicting evidence exists.

This enables a much better experience when someone asks:

"How does authentication work?"

Instead of returning five documents, the app can say:

> The architecture document proposes JWT authentication. The implementation currently uses session cookies. An investigation document discusses a planned migration, but there is no evidence it was completed.

That is considerably more useful than semantic search.

## **4. Detect knowledge leaks between projects**

If someone works across multiple repositories, the same architectural decisions and concepts often appear repeatedly.

Imagine the app indexes five repositories and recognises:

- Three implementations of the same authentication pattern.
- Two different approaches to logging.
- A shared library that has been independently reimplemented.
- Different naming conventions for the same concept.
- Conflicting API conventions.

This could become a local, cross-repository knowledge graph.

**Potential feature: Project relationships.**

[Graphify · the code knowledge graph for AI coding assistants](https://images.openai.com/static-rsc-4/7fdcRPR0EPu-vySAra4qTLvhghoowOS4VxnzFgXnOpaMvCBCW7T26011FWF6-OlaWVBADjfCPUXZN5qbFRouJlI_KxmvxwrqqnQLXTVhJcblIzaozDgEgrBCDr_mv2AXLBWxxcYRlKNzSMRASdbfx9l6SsQtpcGzswfnQ37YgeQ?purpose=inline)

[graphify.com](https://graphify.com/?utm_source=chatgpt.com)

You could ask:

- Where have we implemented this before?
- Which repositories depend on this design decision?
- Are we solving the same problem differently?
- Which project contains the authoritative implementation?
- If this shared library changes, which documentation needs review?

This could eventually be useful for organisations with dozens or hundreds of repositories.

## **5. Introduce a documentation release process**

One thing that often gets overlooked: documentation has versions, just like software.

A document can be accurate for `v1.4` but wrong for `v2.0`.

Imagine a release view:

**Release 2.0 readiness**

3 outstanding

# **87%**

Architecture documentation

Ready

API reference

Ready

Migration guide

Needs review

Installation guide

Outdated

Agent instructions

Needs review

Before a release, the app could generate a documentation change report based on the commits between releases.

It could also preserve a snapshot of what documentation was considered authoritative at each release.

## **6. Make documentation ownership automatic**

A document often becomes stale because nobody knows who should maintain it.

Rather than asking people to assign owners manually, infer ownership from:

- Git authorship.
- Code ownership (`CODEOWNERS`).
- Recent commits to related source files.
- Pull requests that last changed the document.
- Directory ownership.

Then show:

- Likely maintainer.
- Last person to verify it.
- Related code maintainers.
- Whether the original author still contributes.
- Whether the document has been abandoned.

Importantly, inferred ownership should be labelled as a suggestion, not treated as an authoritative assignment.

## **7. Build a knowledge debugger**

This is a feature I particularly like.

Developers spend a lot of time debugging code. They also spend a lot of time debugging their understanding of code.

Imagine selecting a concept and asking:

**"Why do we have this component?"**

The app reconstructs the answer from:

1. The original implementation commit.
2. Related architecture documents.
3. Relevant pull requests.
4. Subsequent refactors.
5. Rejected alternatives.
6. Tests that enforce its behaviour.
7. Any later decisions that superseded the original design.

It presents a timeline of how the decision evolved.

This is different from searching for a document containing the word "component". It is reconstructing the history of a technical decision.

Other useful questions:

- Why does this service exist?
- Why is this dependency pinned?
- Why don't we use the standard library?
- What was this code originally intended to do?
- Is this workaround still necessary?
- What would break if we removed it?

## **8. Detect dangerous documentation**

AI-generated content introduces some risks that ordinary documentation tools rarely consider.

Potential checks:

- Secrets accidentally written into Markdown.
- Internal URLs, credentials, tokens and private infrastructure details.
- Instructions that encourage unsafe commands.
- Insecure configuration examples.
- Documents that expose internal implementation details in a public-facing repository.
- Copyright or licensing concerns around copied content.
- Prompt injection embedded in imported documentation.

This could be particularly useful if repositories are published publicly or agents have access to production infrastructure.

## **9. Make the app useful without opening it**

This is an architectural and product opportunity.

I wouldn't make the SwiftUI window the actual centre of the system.

I'd build a local documentation intelligence engine that can run independently of the interface.

**Documentation Intelligence Core**

Indexer · Git · Knowledge graph · AI · Health engine

**macOS app**

Visual workspace

**CLI**

Scripts and automation

**MCP server**

Agent integration

**CI integration**

PR and release checks

This means an agent can query the knowledge graph without the GUI being open. CI can run documentation checks. The macOS app becomes the best way to explore and manage the intelligence, rather than the only way to access it.

I'd also expose a CLI such as:

```
docintel status
docintel search "authentication flow"
docintel explain Sources/Auth/
docintel audit
docintel impact HEAD~5..HEAD
docintel verify README.md
docintel export-context Sources/Engine/
```

That would make the product much more extensible.

## **10. A few more unusual ideas**

| Idea                            | What it does                                                                                                        |
| ------------------------------- | ------------------------------------------------------------------------------------------------------------------- |
| Knowledge diff between branches | Shows how the project's understanding differs between branches, not just file changes.                              |
| Documentation sandbox           | Preview proposed AI documentation changes without touching the actual files.                                        |
| Concept dictionary              | Detects inconsistent terminology and competing names for the same concept.                                          |
| Documentation personas          | Shows whether docs are suitable for developers, operators, contributors, end users or agents.                       |
| Dead-end detection              | Finds documents that answer half a question but leave no path to the next relevant information.                     |
| Knowledge handover              | Generates a technically grounded handover for a person or agent taking over a subsystem.                            |
| Change risk prediction          | Learns which areas of the codebase historically cause documentation to become outdated.                             |
| Evidence browser                | Lets you inspect the exact code, commits, tests and captures supporting an individual statement.                    |
| Historical reconstruction       | Recreates what the project looked like, and what was believed about it, at a particular commit.                     |
| Documentation portability       | Identifies dependencies on local files, tools, diagrams and external URLs that won't survive moving the repository. |

## **What I would actually build**

I think there are three potential products hiding inside this idea:

Foundation

**1. Repository Explorer**

Beautiful Markdown experience, automatic discovery, Git history, search, document relationships and repository overview.

This is what gets people using it every day.

Differentiator

**2. Knowledge Intelligence**

Authority, evidence, freshness, contradictions, decision archaeology, executable documentation and instruction debugging.

This is what makes it genuinely different from existing Markdown editors.

Platform

**3. Agent Knowledge Infrastructure**

MCP, CLI, CI, local API, cross-repository knowledge and agent feedback loops.

This is what makes it useful beyond the macOS app.

**My strongest recommendation:** build around the idea of *documentation that can prove itself*.

A Markdown viewer tells you what somebody wrote.

A documentation intelligence system tells you:

- What the project currently does.
- What people believe it does.
- Which beliefs are supported by evidence.
- Which decisions explain the implementation.
- What has changed since those beliefs were verified.
- What an AI agent should know before modifying it.

That is a much more interesting product than a better way to browse `.md` files.