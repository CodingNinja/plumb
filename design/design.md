I think there's a genuinely good developer tool here. I'd approach it as something bigger than a Markdown viewer.

**The problem you're describing is documentation entropy.** AI coding agents have made it incredibly cheap to create documentation, but they haven't made it any easier to maintain, understand, validate or remove it.

A repository that has been heavily vibe-coded can end up with:

- 40 different architecture documents.
- Multiple documents explaining the same subsystem.
- READMEs describing features that no longer exist.
- Implementation plans that were completed six months ago.
- Old AI-generated investigations that are now completely wrong.
- Documents referencing files, functions and APIs that have been deleted.
- Important decisions buried in random Markdown files.
- No idea which document is authoritative.

The interesting opportunity is to build a **documentation observability and intelligence platform for local code repositories.**

I'd give it a working name like *DocuScope*, *RepoAtlas* or *Markdown Observatory*.

# **1. The fundamental idea**

# **Documentation Observatory**

A living knowledge index of everything documented in your repository.

[Foam — Your knowledge graph. For you and your AI.](https://images.openai.com/static-rsc-4/9j2OIeXaHBVGrTuXdmYjUNnZc1Xhfqv5dY-RA3dxrTju-t1nC8sW0yXI4-_N2AgrnG73xVfbmTnUOeiCsNZOo6TKyq-xz5uDaXncCWi_yEAx6okrEq1JED-m_3Dstjvbd_RHI_eGTq6srfAgf22fZ0pWN_EEQ_Fekk6qC48sreg?purpose=inline)

[foamnotes.com](https://foamnotes.com/?utm_source=chatgpt.com)

**Inventory**

Every Markdown file, its purpose, location and relationships.

**History**

A complete timeline of documentation changes.

**Health**

Stale, orphaned, duplicated and potentially incorrect documentation.

**Intelligence**

Understand what the repository knows and where knowledge lives.

Your folder-watcher idea is a very good starting point, but I'd make one important architectural distinction:

**Don't build a folder watcher that happens to collect Markdown files. Build a repository intelligence engine that happens to monitor Markdown files.**

That opens up a lot more possibilities.

# **2. Features I'd seriously consider**

These are the features I think would make this genuinely useful rather than just another Markdown editor.

## **A. Documentation inventory**

This is the foundation.

Every Markdown file gets an indexed record.

For example:

| Property      | Example                     |
| ------------- | --------------------------- |
| Path          | `/docs/architecture/can.md` |
| Title         | CAN Architecture            |
| Category      | Architecture                |
| Created       | 12 Oct 2026                 |
| Last modified | 13 Nov 2026                 |
| Last reviewed | Never                       |
| Git author    | David                       |
| Word count    | 2,450                       |
| References    | 12 files                    |
| Status        | Potentially stale           |

But I'd go further.

Automatically classify every document into categories:

- Architecture
- Design decisions
- Implementation plans
- TODOs
- Investigations
- API documentation
- Protocol documentation
- Setup instructions
- Developer guides
- Meeting notes
- AI-generated research
- Changelogs
- Testing documentation
- Specifications

This classification could use a combination of heuristics, frontmatter, and an optional local or remote LLM.

The user shouldn't have to organise anything manually.

## **B. Documentation change history**

High priority

This is one of the strongest features.

Git already knows when files change, but it doesn't give you a particularly good documentation-centric view.

Imagine a dedicated timeline.

[Q2 2025 Updates: Drag through visual commit history, user-favorite charts, and 60+ more improvements - GitClear](https://images.openai.com/static-rsc-4/fWA39gFeerMxbVoZivIG3w565CPHrbuywAaf6OuBUQLinM87kiiY8b6D4ZF4pJlaT2EvNfqMUi_xoyyYSEQwt3S4zt8ujjIX9_OJAs95Db-jipzQstpDJNk2lkZTL1ltZvnhGvKXV9nozt2c45zpZMQz7ulqgyu5z7EepaP6Z2M?purpose=inline)

[gitclear.com](https://www.gitclear.com/blog/q2_2025_updates_drag_through_visual_commit_history_user_favorite_charts_and_60_more_improvements?utm_source=chatgpt.com)

Instead of looking at commits, you're looking at documentation events.

For example:

**13 November**

- `CAN_PROTOCOL.md` — 3 sections changed.
- `ENGINE_ARCHITECTURE.md` — New architecture diagram.
- `IMPLEMENTATION_PLAN.md` — 4 tasks completed.
- `README.md` — Updated installation instructions.

**12 November**

- `SMARTCRAFT.md` — Created.
- `CAN_CAPTURE_ANALYSIS.md` — Created.
- `PROTOCOL_NOTES.md` — 2 sections removed.

Interesting additional capabilities:

1. View a document's complete historical versions.
2. Compare any two versions.
3. See which sections changed rather than just lines.
4. See which commits changed documentation.
5. Identify bursts of AI-generated documentation.
6. See documents that were created but never subsequently updated.

I'd also include an activity heatmap showing Markdown changes across the repository over time.

**Important implementation detail:** Git should be your historical source of truth. Use filesystem events to detect uncommitted changes, newly created files and deletions. Don't try to recreate Git's historical capabilities in your own database.

## **C. Staleness detection**

Potential killer feature

This is where I think the application becomes substantially more interesting.

A document being old doesn't necessarily mean it's stale.

A five-year-old protocol specification might still be perfectly accurate.

A two-day-old implementation guide might already be completely wrong.

I'd implement a documentation freshness engine.

Consider these signals:

| Signal                             | What it indicates             |
| ---------------------------------- | ----------------------------- |
| Referenced source file changed     | Potentially outdated          |
| Referenced function deleted        | Probably stale                |
| Referenced API changed             | Needs review                  |
| Internal link broken               | Documentation integrity issue |
| Document not modified in 12 months | Review candidate              |
| Related documentation changed      | Possible inconsistency        |
| Describes an unimplemented feature | Potentially misleading        |
| Implementation plan completed      | Possibly ready for archival   |

You could then calculate a confidence-based freshness score.

**Example: CAN Architecture**

# **42/100**

Needs review

Referenced files changed

**8**

Missing references

**2**

Last verified

**Never**

Last modified

**3 weeks ago**

Illustrative score, not a factual assessment. The app should show exactly why a document received its score.

I would distinguish three concepts:

- **Age:** How long since the document changed?
- **Freshness:** How much has its surrounding implementation changed?
- **Validity:** Does the document still accurately describe the repository?

These should never be conflated.

A really useful addition: let users mark documents as verified.

For example:

`Verified against commit a83f21d on 13 November 2026`

This gives you an explicit baseline for future staleness detection.

## **D. Knowledge graph**

High priority

This is probably the feature I'd get most excited about.

A repository contains a surprising amount of implicit knowledge.

A Markdown document references a source file. That source file implements a function. Another document describes the protocol that function implements.

You can build a graph of those relationships.

[Graphify: Bringing Knowledge Graphs to AI-Assisted Engineering](https://images.openai.com/static-rsc-4/YHVKUXHqRkm4eWS9Cs_LDE9nehvpkdBYCEGdbCV3TwLlzABH4qOgeIe2w7IruMxn6ZQZp-xCdXrTcbnRmp7-M8ERAimiemPf6cmzybDUbHvIxhBkhDn8lYMKCgi_1JVBi6zFUETLQF5NC275ZtgAjwpQR3qyOoH1MLDY7yJvcT8?purpose=inline)

[corti.com](https://corti.com/graphify-bringing-knowledge-graphs-to-ai-assisted-engineering/?utm_source=chatgpt.com)

Imagine a graph containing:

- Markdown documents
- Source files
- Functions and classes
- APIs
- Protocols
- Git commits
- Design decisions
- Features
- Implementation tasks

And edges describing relationships:

- `DOCUMENTS`
- `REFERENCES`
- `IMPLEMENTS`
- `SUPERSEDES`
- `DEPENDS_ON`
- `CONTRADICTS`
- `DERIVED_FROM`
- `VERIFIED_AGAINST`

For example:

**SMARTCRAFT_PROTOCOL.md**

Documentation

DOCUMENTS

**smartcraft_parser.c**

Implementation

IMPLEMENTS

**Packet decoding**

Feature / concept

Now imagine deleting `smartcraft_parser.c`.

The application can immediately identify every document that references it and flag those documents for review.

That's significantly more useful than simply saying a Markdown file hasn't been modified in 90 days.

**Implementation:** I'd start with SQLite tables and explicit relationship records. You don't need Neo4j or a dedicated graph database. You can introduce graph traversal capabilities over SQLite.

## **E. Orphaned and duplicated documentation**

Another major problem with AI-generated repositories is duplication.

An AI agent might independently generate:

- `ARCHITECTURE.md`
- `SYSTEM_ARCHITECTURE.md`
- `TECHNICAL_ARCHITECTURE.md`
- `docs/architecture/OVERVIEW.md`

All describing roughly the same thing.

I'd build a duplicate detection system.

It could identify:

1. Exact duplicates.
2. Documents with substantial content overlap.
3. Documents covering the same topic with different conclusions.
4. Documents superseded by newer documents.
5. Documents with no inbound references.
6. Documents that appear to be abandoned investigations.

The last two are particularly interesting.

An orphaned document isn't necessarily bad. But it should be visible.

I would introduce a dedicated **Documentation Debt** view.

[vFunction Reviews 2026: Details, Pricing, & Features | G2](https://images.openai.com/static-rsc-4/gtF16zf8M0cwEzDSdldFJhzTEaDXSnkSSrkwuPHZgpOPbBmskHbWv9oAusGBRfKZfzOrCfvVbi5l6n0HGSu4q1M8T3wmmJp3P-crcjZosejxk43KxuQeq8MnlKtndY_neOzsfGFJ-tbUPK0HD-tUkihFtExn4DnC-JITY0AXDbQ?purpose=inline)

[g2.com](https://www.g2.com/products/vfunction/reviews?utm_source=chatgpt.com)

Example findings:

| Finding                                       | Severity |
| --------------------------------------------- | -------- |
| 3 conflicting installation guides             | High     |
| 7 broken internal links                       | Medium   |
| 12 orphaned documents                         | Low      |
| 4 implementation plans potentially completed  | Medium   |
| 2 architecture docs reference deleted modules | High     |

The app should recommend what to consolidate, archive or investigate, but never automatically delete documentation.

# **3. Features that could make this exceptional**

The previous features are relatively straightforward. These are the ones that could differentiate the product.

## **F. Documentation lifecycle management**

AI agents create documents, but rarely manage their lifecycle.

I'd introduce an optional lifecycle state for each document:

## **Document lifecycle**

1. **Draft**

   Created by an agent or developer. Not yet validated.
2. **Active**

   Current, relevant documentation.
3. **Needs review**

   Implementation has changed or inconsistencies have been detected.
4. **Superseded**

   Replaced by another document.
5. **Archived**

   Retained for historical context, not current guidance.

A document could have frontmatter:

```
---
title: SmartCraft Protocol
status: active
created_by: ai-agent
last_verified: 2026-11-13
verified_commit: a83f21d
supersedes: []
tags:
  - smartcraft
  - canbus
  - protocol
---
```

Crucially, frontmatter should be optional. The app should work with ordinary Markdown files without requiring developers to change their habits.

## **G. AI documentation auditor**

This could be an incredibly useful integration.

Imagine opening a document and clicking:

**Audit against repository**

The application sends the document and relevant source files to an AI model and asks it to investigate:

- Does the implementation match the documentation?
- Are function names correct?
- Are referenced files still present?
- Are described features actually implemented?
- Are there contradictions with other documentation?
- Are there missing sections?
- Has the architecture materially changed?

The output isn't simply a rewritten document.

It's a list of findings.

**Audit findings**

3 findings

High

**Incorrect function reference**

Document references `parse_packet_v1()`, but the implementation now uses `parse_packet_v2()`.

Medium

**Missing protocol coverage**

The source contains three additional message handlers not documented here.

Info

**Potential duplicate**

Another document describes the same packet structure.

Review proposed correctionsIllustrative UI concept.

I would make every AI finding traceable to actual source evidence.

Never let the AI silently mark something as incorrect based on inference alone.

## **H. AI agent activity tracking**

This is an idea I particularly like given how people are using coding agents now.

Imagine your repository is being modified by Claude Code, Codex, Cursor, or other agents.

The application could identify:

- Documents created during a coding session.
- Documents modified during a session.
- Documents generated by an agent.
- Documentation changes that accompany source-code changes.
- Documents created but never linked into the project's main documentation.

You could even integrate with agent lifecycle hooks.

For example, when an agent finishes a task, the app could show:

**Coding session completed**

Completed

13 November · Agent session

**Files changed**

- +3 Markdown documents created
- \~2 Markdown documents updated
- −1 Markdown document deleted

**Potential issue**

`IMPLEMENTATION_PLAN.md` was not updated despite 8 related source files changing.

This gives you a way to measure whether agents are maintaining documentation or simply accumulating it.

## **I. Repository-wide knowledge search**

I'd build a search experience that goes beyond filenames and full-text search.

Imagine searching:

> Where is the implementation of engine trim control documented?

The app searches:

- Document titles.
- Headings.
- Markdown content.
- Code symbols.
- Relationships.
- Historical versions.
- Semantic similarity.

It returns the relevant documentation, implementation references and historical context.

I'd support two modes:

**Exact search:** SQLite FTS5, incredibly fast, offline.

**Semantic search:** Optional embeddings and natural-language search.

You could also support questions such as:

- What documentation covers this function?
- Which documents describe this subsystem?
- What decisions were made about this architecture?
- What changed in our documentation last week?
- Which documents are potentially obsolete?
- Where do two documents disagree?

This essentially becomes a local knowledge browser for the entire repository.

# **4. The macOS application itself**

I'd build this as a native-feeling macOS application rather than a web application wrapped in Electron.

SwiftUI would be a good choice.

Here's how I'd organise the interface.

[wrangle: free macOS markdown editor for AI developers](https://images.openai.com/static-rsc-4/vt719ux6fG6vL-Fm7MOrSV6bk67qz08u5vTy0ck38espkj3QhuFAXd5JogATC360R62_5REVL3mgpbLZ1uZ5Z8EjB5AL03V2sj3ATwRQUG2mHTGyUvIce-H3feKde2L28jcZj9z6hxpH3MbD3Z34TapbtLpxixsKSuRR1ITYPfs?purpose=inline)

[wrangleapp.dev](https://www.wrangleapp.dev/?utm_source=chatgpt.com)

## **Main navigation**

**Repository: Telltale**

Watching

**WORKSPACE**

&#x20;Overview

&#x20;All documents

148

&#x20;Timeline

&#x20;Knowledge graph

&#x20;Knowledge search

**DOCUMENT HEALTH**

&#x20;Potentially stale

12

&#x20;Orphaned

**8**

&#x20;Duplicates

**3**

&#x20;Superseded

**6**

**REPOSITORY**

&#x20;Settings

Conceptual sidebar, not a live application.

I'd have five primary screens.

| Screen    | Purpose                                            |
| --------- | -------------------------------------------------- |
| Overview  | Health, activity and documentation metrics         |
| Documents | Browse, filter, read and edit Markdown             |
| Timeline  | Documentation-specific Git history                 |
| Graph     | Explore relationships between knowledge            |
| Insights  | Staleness, duplicates, orphaned docs and AI audits |

### **Document viewer**

This is important: don't just make a Markdown previewer.

The viewer should have:

- Rendered Markdown.
- Raw Markdown.
- Split preview/editor.
- Document metadata.
- Git history.
- Incoming and outgoing references.
- Related source files.
- Freshness indicators.
- AI audit findings.
- Quick navigation to related documents.

I'd make the right-hand inspector context-aware.

Selecting a document should reveal everything the application knows about it.

# **5. The architecture I'd build**

I would keep the first version relatively simple, but design the data model to support the more ambitious features.

[We Extracted OpenClaw’s Memory System and Open-Sourced It (memsearch) | Never Open Always Closed](https://images.openai.com/static-rsc-4/w27MGBhYayPTMSyEJKaBlE54ANz3Ifik-qn819kE7CFARhi8sYh7OAQTfNR4eySY2XQe42Smxnu7neH44KMKVmiMnN28jkbaERr9TbUGFSm2UfbKOFZjRsZwIJQcEg_m0f74hzVtGGN5ibvNwvnBDWMQsyzgZVg19c0TxcuHf-E?purpose=inline)

[neveropen.tech](https://neveropen.tech/we-extracted-openclaws-memory-system-and-open-sourced-it-memsearch/?utm_source=chatgpt.com)

My suggested architecture:

```
          macOS SwiftUI Application
                     |
             Application Core
                     |
       +-------------+-------------+
       |             |             |
   Repository     Document      Intelligence
   Manager        Renderer      Engine
       |             |             |
   File Watcher   Markdown       Classifier
   Git Monitor    Editor         Staleness
   Scanner        Preview        Duplicates
       |             |             |
       +-------------+-------------+
                     |
              Indexing Engine
                     |
                  SQLite
                     |
          +----------+----------+
          |          |          |
       Metadata    FTS5      Relationships
       History     Search    Knowledge Graph
```

## **Technology choices**

| Component             | Recommendation            |
| --------------------- | ------------------------- |
| UI                    | SwiftUI                   |
| Language              | Swift                     |
| Filesystem monitoring | FSEvents                  |
| Git history           | Git CLI initially         |
| Database              | SQLite                    |
| Full-text search      | SQLite FTS5               |
| Markdown rendering    | Swift Markdown            |
| Markdown editing      | TextKit / native editor   |
| Syntax highlighting   | Tree-sitter               |
| Semantic search       | Optional embeddings       |
| AI analysis           | Pluggable model providers |

### **One important architectural decision**

I'd keep the index completely local.

The database is disposable and rebuildable from the repository and Git history.

The repository itself remains the source of truth.

This means:

- No server required.
- No account required.
- No database migrations affecting the repository.
- No proprietary metadata required in Markdown files.
- No risk of the application corrupting project documentation.

The app should also handle multiple repositories.

# **6. The data model**

I would make the database a little more ambitious than a simple list of Markdown files.

Something like this:

```
CREATE TABLE documents (
    id TEXT PRIMARY KEY,
    repository_id TEXT NOT NULL,
    path TEXT NOT NULL,
    title TEXT,
    category TEXT,
    status TEXT,
    content_hash TEXT,
    created_at DATETIME,
    modified_at DATETIME,
    indexed_at DATETIME,
    last_verified_commit TEXT,
    last_verified_at DATETIME
);

CREATE TABLE document_revisions (
    id TEXT PRIMARY KEY,
    document_id TEXT NOT NULL,
    commit_hash TEXT,
    content_hash TEXT,
    author TEXT,
    timestamp DATETIME,
    change_summary TEXT
);

CREATE TABLE relationships (
    source_id TEXT NOT NULL,
    target_id TEXT NOT NULL,
    relationship_type TEXT NOT NULL,
    confidence REAL,
    evidence TEXT
);

CREATE TABLE findings (
    id TEXT PRIMARY KEY,
    document_id TEXT NOT NULL,
    finding_type TEXT NOT NULL,
    severity TEXT,
    description TEXT,
    evidence TEXT,
    detected_at DATETIME,
    resolved_at DATETIME
);
```

I'd also add:

- `repositories`
- `document_sections`
- `document_tags`
- `code_symbols`
- `audit_runs`
- `verification_events`

The relationship table is especially important because it lets you expand into knowledge graphs without redesigning everything.

# **7. Features I'd add specifically for AI-heavy repositories**

These are a few less obvious ideas worth considering.

| Feature                      | Why it matters                                                                     |
| ---------------------------- | ---------------------------------------------------------------------------------- |
| Decision registry            | Find architectural decisions buried in conversations and documents                 |
| Document supersession        | Explicitly identify which document replaces another                                |
| Knowledge coverage           | Identify subsystems with little or no documentation                                |
| Contradiction detection      | Find documents that describe incompatible behaviour                                |
| Change impact analysis       | Show which documents need review after a code change                               |
| Documentation ownership      | Identify who or what maintains each document                                       |
| Temporary document detection | Find investigations and scratchpads that were never finalised                      |
| Documentation quality        | Detect missing prerequisites, examples, diagrams and structure                     |
| Broken anchor detection      | Find links to headings that no longer exist                                        |
| Documentation snapshots      | Reconstruct what the repository's documentation looked like at a particular commit |

One more particularly interesting feature:

### **Documentation coverage map**

Imagine showing every major subsystem in a repository and how well it is documented.

[Sigrid documentation](https://images.openai.com/static-rsc-4/tCCtwe_RxA9EnPW2ZAMJqPGAdFRcq-J9sobUmBr3hnRp3_BMpXlWPA7tDADXHUao5-XVYwcrHatxVUgDPV1ZHyRYNbFXkDFDhVzTStRnnfBT0INIC_izb6_nMnH0vM0td43xlxX30L7jwYPlhNe2N20_Z4zkwGYrCziP13CJ1bQ?purpose=inline)

[docs.sigrid-says.com](https://docs.sigrid-says.com/?utm_source=chatgpt.com)

For example:

| Subsystem       | Documentation | Freshness    |
| --------------- | ------------- | ------------ |
| CAN decoder     | 8 documents   | Good         |
| Engine controls | 3 documents   | Needs review |
| Trim controller | 0 documents   | Missing      |
| BLE interface   | 5 documents   | Good         |
| Configuration   | 2 documents   | Stale        |

This would help identify areas where an AI agent has built substantial functionality but failed to document it.

# **8. What I'd actually build first**

I would resist the temptation to build the AI features immediately.

The indexing, history and relationship engine are the foundation. If those are good, the intelligent features become relatively easy to layer on.

My proposed development sequence:

Phase 1

**Repository observability**

Build the core application.

- Add repository selection.
- Watch filesystem changes.
- Discover all Markdown files.
- Index metadata and content.
- Build searchable document inventory.
- Show Git history and diffs.
- Render Markdown.

Phase 2

**Documentation intelligence**

Make the index useful.

- Internal link analysis.
- Broken references.
- Orphan detection.
- Duplicate detection.
- Document classification.
- Freshness scoring.
- Documentation timeline.

Phase 3

**Knowledge graph**

Understand the repository beyond Markdown.

- Parse source code.
- Extract symbols and references.
- Link documents to code.
- Build dependency relationships.
- Identify affected documents after code changes.

Phase 4

**AI intelligence**

Add intelligent auditing and maintenance.

- AI document audits.
- Semantic search.
- Contradiction detection.
- Suggested document consolidation.
- Documentation coverage analysis.
- Agent integration.

# **9. Three ideas I wouldn't overlook**

These are potentially more valuable than they initially sound.

**1. A documentation inbox**

Every newly created or significantly modified Markdown file appears in an inbox.

The application can automatically classify it and suggest:

- This looks like an architecture document.
- This appears to duplicate an existing document.
- This probably belongs in `/docs/protocols`.
- This looks like a temporary investigation.
- This document appears to supersede another one.

You get a manageable stream of documentation changes rather than discovering the mess months later.

**2. A document's provenance**

For every document, answer:

- Who created it?
- Was it generated by an AI agent?
- Which commit introduced it?
- Which source files informed it?
- Which decisions does it record?
- Has anyone verified it?
- Has it ever been superseded?

I think provenance is going to become increasingly important as AI generates more and more repository knowledge.

**3. A documentation MCP server**

This is a particularly interesting extension.

Expose the local index through MCP so coding agents can query it.

For example, an agent could ask:

```
Find documentation relating to:
  engine trim control

Return:
  - Relevant documents
  - Related source files
  - Known architectural decisions
  - Potentially stale documentation
  - Known contradictions
```

You could also expose tools like:

```
search_documentation()
get_document()
get_document_history()
find_related_documents()
check_document_freshness()
find_documentation_for_symbol()
register_documentation_change()
```

This creates a feedback loop:

- The app understands the repository's documentation.
- Agents use that knowledge before making changes.
- Agents update documentation after making changes.
- The app verifies and monitors those updates.

Instead of documentation being something agents leave behind, it becomes part of their working environment.

# **10. My recommendation: the product direction**

I'd make three things central to the product:

[Haxiom Pages | Introducing Haxiom: The Next Generation Knowledgebase for Teams  haxiom](https://images.openai.com/static-rsc-4/PVe3rnfn_Le99vcHCGrxLdChiJYjuhOsAM9JZKaCdmk3SR13YVHhVI0bdLHMuWttwpIazmsYSpEjSGFoB7hABeButgewdcVAKGU6KcqgcfxeYP_oYTky1fluMSUKeYv19fM3bsHK6Vy1sZOEHlKy9g1quRagURzskOcQlCmX1uo?purpose=inline)

**1. Documentation inventory**

Know everything that exists, where it lives, what it describes and how it relates to other things.

[I Built a Local-First Git Analytics Tool (Without AI) — Here’s Why - DEV Community](https://images.openai.com/static-rsc-4/Hm1MQqJA5PkQg4_fGBjzjPtX8W0Gl4B6MER8CJs0oMvPEYZg96miIKRs0JOnR6pTBr16VoRDl8MWy9Vc5GwwP-Tm2MGBg6qotX6cZJTHJCcJJSA2UO9kzFDiAT3sXIUVGha_R2YDDgYMcBOdKoXQAwTl7n2uoeuNsvuKP0_IpTI?purpose=inline)

**2. Documentation observability**

Know what changed, what's becoming stale, what has broken and what needs attention.

[I built a code intelligence engine because nothing else worked for my cross-repo setup - DEV Community](https://images.openai.com/static-rsc-4/O9OcrPdYTyTrGVBocnRCju6JoYnGXLI0Z9fh_ky8SkKroaOAcJeW_GBgo1j_fLqOhMgQEyW0MVA0EWrps6vIiscEdmhUHU42Z5CCRrRLYcvxB5yjRuYsVrzhsd9ZbcCvcPd5sidTq5bQ0-uCDnLn21dqYLxJkiCtWfhIyPFLq24?purpose=inline)

**3. Documentation intelligence**

Understand the meaning, relationships and validity of the knowledge contained in the repository.

My biggest recommendation is that **you shouldn't think of this as a Markdown management application. Think of it as a local knowledge observability layer for software repositories.**

Markdown is simply the first data source.

Eventually, you could index:

- Markdown and AsciiDoc.
- Source code.
- OpenAPI specifications.
- Mermaid diagrams.
- ADRs.
- Configuration files.
- Test reports.
- Agent-generated plans.
- Git commit messages.

The real value is knowing what your repository knows, where that knowledge lives, whether it's still true, and what has changed since it was last verified.

**One product decision I'd make early:** make the app useful without AI, but dramatically more powerful with AI. The deterministic indexing and Git analysis should be excellent on their own. AI should provide higher-level interpretation, not be responsible for basic facts like whether a file exists or a link is broken.

That's the foundation I'd build.