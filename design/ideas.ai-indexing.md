Ideas to explore: **more value from AI in Plumb's indexing.**

**AI suggests, evidence decides, a human confirms.**

The rule in §11 still holds: AI may interpret; it never asserts. Every idea here produces hypotheses that cite
evidence, pass the evidence validator, and become anything more only when a human accepts them. None of them is
needed for the product to work with AI off.

Three ideas are worth a closer look. Five smaller ones are listed at the end.

# **1. Knowledge gap radar**

**Show which missing knowledge is actually costing you, measured by what agents ask for and don't find.**

- Plumb already answers agents' questions (MCP, hooks). Log every question that gets no good answer: no results,
  low confidence, or an answer that only says "not established".
- AI groups those misses into topics: *"Agents asked about token refresh 14 times this week and found nothing."*
- Each topic becomes one card: the questions behind it, where agents looked, and a **Copy prompt** that has an
  agent write the missing doc.

Why it's worth it: today you only find out which knowledge is missing when an agent gets something wrong. This
makes the gaps visible first, ranked by how often they hurt.

# **2. Decisions mined from agent sessions**

**Many real decisions are made in agent chats and never reach a document. Capture them.**

- Read the agent session transcripts the user has opted in to.
- AI picks out decisions and rejections ("use X, not Y, because Z"), each quoting the exact lines of the session.
- They appear as **proposed decisions**, labelled "Agent says". A human confirms, edits or dismisses each one in
  one key. Once confirmed, they reach future agents through the prior-decision warnings.

Why it's worth it: "why is it like this?" is often answered only inside a chat nobody will reread. This turns
those chats into the Decision registry without anyone writing an ADR.

Related: `ideas.transcripts.md` (session reconstruction) and `decisions.extract` in §11.4, which today covers
documents and commits only.

# **3. Task-shaped context for agents**

**Give each agent the knowledge for the task it's about to do, not a general briefing.**

- When an agent states its task ("add retry to the sync client"), the engine pulls the candidates: the source of
  truth for the touched systems, related decisions and rejections, refuted claims, and stale docs to avoid.
- AI ranks and trims those candidates to fit a small token budget, and every line stays cited.
- The agent gets one compact capsule: *read these, trust these, avoid these, and these ideas were already
  rejected.*

Why it's worth it: fewer tokens and better answers, which serves the core promise that agents start from the
current truth.

# **Also worth noting (simple versions)**

- **Consolidation prompt:** for a group of duplicate docs, AI drafts the merged version as a fix prompt for an
  agent, with each statement traced to its source. Plumb still never writes it itself.
- **Explain undocumented code:** for important code that no doc mentions, AI drafts a short, cited description,
  as a doc-stub prompt or as context for agents.
- **Pre-merge doc check:** before a branch merges, AI reads the changed code against the doc claims it touches:
  *"This change makes ARCHITECTURE.md:88 wrong."*
- **Learn from your judgments, visibly:** when you keep dismissing the same kind of finding, AI proposes a rule
  change ("ignore drift in /experiments"). Accepted once, it becomes a normal, visible setting rather than hidden
  model behaviour.
- **Checked diagrams:** draw system maps from the index, each box and arrow backed by real code links, and flag
  where hand-drawn diagrams in the docs disagree.

# **Scope**

| Scope | What ships |
| --- | --- |
| **v1.x** | Knowledge gap radar · decisions from agent sessions (opt-in per repo) · task-shaped context |
| **Later** | The five smaller ideas, each judged on eval results |

**Guiding principle:** *AI earns its place by pointing at real evidence: it finds, groups and phrases, and a human
decides what becomes truth.*
