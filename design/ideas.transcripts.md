Refusal Forensics and Belief Forensics (`ideas.refusals.md`) work from a pasted snippet, so they have to *guess* what the agent knew. But we usually have something far better: **the agent's transcript.**

A transcript records exactly which files the agent read (and which lines), what the user told it, what it concluded along the way, and the moment it made the wrong call. With it, "why did the agent decide that?" stops being speculation and becomes **reconstruction**.

I'd build a **Transcript Reviewer**. Give it an AI coding session, point at the decision that was wrong, and it explains which knowledge led there and generates the steps to correct that knowledge in the docs, so the next session doesn't repeat the mistake.

# **1. The core flow**

1. **Load a transcript.** Drag and drop it, paste it, or pick one from the repo's recent agent sessions (auto-discovered, opt-in).
2. **The app reconstructs the session:** a timeline of user messages, agent messages, tool calls (file reads, searches, edits, commands), instruction and memory loads, and context compactions.
3. **Point at the wrong decision.** Select any sentence ("Your binnacle is X, so this image doesn't apply") and choose **Why did it decide this?** (⌘D). Alternatively, let the app propose the session's key decisions for you to pick from.
4. **The app traces the belief:** the premises behind the decision, where each one *entered* the agent's context, how it *changed* during the session, and where it was *used*.
5. **The app diagnoses the fault:** was the knowledge base wrong, did the agent misread it, was it a stale version, a conflict between docs, an instruction file, a memory entry, something the user said, or nothing at all (a hallucination)?
6. **The app generates a correction plan:** ordered, concrete steps, mostly as reviewable diffs to the docs, plus a regression test so the mistake can't silently come back.

# **2. Reconstruction: the context ledger**

Everything here is deterministic. No AI is needed to know what the agent saw.

- **Parse tool calls.** Every `Read path:lines`, search, edit and command becomes a ledger entry linked to the document and the exact line range.
- **Use the right version.** The doc may have changed since the session, so the app uses git (and timestamps) to resolve **the revision the agent actually read**. "The agent read the version from 2 Nov, which still said X. It was corrected on 9 Nov."
- **Instruction and memory loads.** Record which `CLAUDE.md`/`AGENTS.md` levels, memory entries and rules were in context from the start.
- **What the user said.** User messages are part of the knowledge too ("you told it at turn 4, two hours earlier").
- **Compactions.** Mark where context was summarised, and what was dropped or paraphrased.

The result is a **Context X-ray**. Scrub the timeline and watch the agent's knowledge build up turn by turn: which docs were in context, how many tokens they cost, and which ones it never looked at even though they held the answer.

# **3. The belief trace**

For the selected decision:

```
DECISION (turn 41)  "This image targets Y, but your binnacle is X — so it doesn't apply."
                    Kind: premise-based refusal

PREMISE             our binnacle = X

ENTERED CONTEXT     turn 6   Read reports/FIRMWARE_INVENTORY.md:45-52   (rev 3e1a9f0, 2 Nov)
                    > "uxdbwabr … the family nearest to our binnacle"          HEDGED · PROXY

MUTATED             turn 18  Agent summary: "our binnacle is the uxdbwabr S12X head"
                    Hedge dropped by the agent itself                ⚠ certainty inflation (in-session)

REINFORCED          turn 27  Agent re-cites its own turn-18 summary, not the source doc

USED                turn 41  Mismatch guard → refusal

NEVER READ          FOCUS.md "UNKNOWN: binnacle MCU"   (in repo, relevant, not opened)
CONTRADICTED BY     Owner statement, 13 Nov: binnacle is not X

FAULT               Reasoning fault amplified by a knowledge gap: the docs hedged it but
                    never stated the open question prominently; the agent dropped the hedge.
```

Three patterns the trace makes visible, which nobody can see today:

- **Self-citation drift.** The agent paraphrases a hedged source, drops the hedge, and then treats *its own summary* as the fact. This is very common and only detectable with the transcript.
- **The answer that was never read.** The correct knowledge existed in the repo, but the agent never opened it. That's a discoverability failure, and its fix is different (capsules, cross-links, authority).
- **A stale read.** The agent read an old revision, or a doc that has since been superseded.

# **4. Fault classification: who or what was wrong?**

| Fault | What happened | Primary fix |
| --- | --- | --- |
| **Wrong knowledge** | A doc stated the false thing as fact | Correct the doc and record the true fact with evidence |
| **Weak knowledge, stated too strongly** | A doc stated an inference as fact | Restore the hedge and mark the epistemic status |
| **Agent misread** | The doc was right and hedged; the agent dropped the hedge | Make it harder to misread: an explicit status callout ("NOT PROVEN: …"), a tombstone, a capsule entry |
| **Discoverability gap** | The right doc existed but wasn't read | Cross-link it, add it to the subsystem capsule, raise its authority |
| **Stale read** | The agent read an outdated revision or a superseded doc | Supersede/archive the old doc; check authority |
| **Conflicting knowledge** | Two docs disagreed and the agent chose the wrong one | Resolve the conflict; mark the loser superseded |
| **Instruction / memory** | A directive or memory entry caused it | The Refusal Forensics fixes (scope, update, remove) |
| **User-supplied** | The user said it earlier in the session | Nothing to fix in the docs; note it in the report |
| **Unsourced** | No ledger entry supports it: an inference or hallucination | A tombstone, plus an explicit fact or open question if one is missing |
| **Actually correct** | The evidence supports the agent | Say so, with the evidence. The reviewer must be willing to tell the user they're wrong |

# **5. The correction plan**

This is the output that matters. It is an ordered checklist and each step is actionable. Nothing is applied without review.

1. **Fix the source.** A diff to the doc(s) that stated or implied the false belief (correct it, or restore the hedge and add the epistemic status).
2. **Record the truth.** Add the correct fact (or the open question) as a claim, with its evidence and how to confirm it.
3. **Tombstone the wrong inference.** "Inference *binnacle = X via the nearest-relative image* is REFUTED (owner, 13 Nov)." It is keyed to the reasoning pattern, so re-derivations get caught.
4. **Fix discoverability.** If the answer was never read: add a cross-link from where the agent *did* look, and add it to the subsystem's memory capsule.
5. **Fix authority.** Supersede or archive any stale or conflicting doc involved.
6. **Fix the instructions** (only if needed). For example, a proposed `CLAUDE.md` line such as *"Nearest-relative images are not identity evidence for our hardware."* Keep these rare and well scoped.
7. **Add a regression test.** A belief test: *"Q: what MCU is our binnacle? Expected: unknown / not X."* Optionally add a behaviour test replaying the original request (see the instruction tests in `ideas.refusals.md`).
8. **Review the blast radius.** List other docs, decisions and past sessions that relied on the same belief.
9. **Replay (optional).** Re-run the decision point with the corrected docs in a fresh headless session to confirm the agent now decides correctly.

Each step shows *why* it's included ("the agent read this doc at turn 6") so the plan is explainable, never a black box.

# **6. Patterns across many transcripts**

Once several sessions have been reviewed (or the app scans sessions passively, opt-in), new insights appear:

- **Misleading-doc ranking:** "`FIRMWARE_INVENTORY.md` was the source of wrong beliefs in 5 decisions across 3 sessions." This is a new, very actionable health signal: a doc's *harm score*.
- **Recurring wrong beliefs:** the same false premise re-derived in several sessions, which means it needs a tombstone or capsule entry.
- **Agent reasoning habits** in this repo: "agents here repeatedly treat proxy evidence as identity". These are candidates for one well-scoped instruction line.
- **Context waste:** sessions reading 40 files to answer a question one capsule could have answered. This is evidence for which capsules to build first.
- **Never-read docs:** docs that are relevant to many sessions but never opened, which points to poor discoverability.

# **7. Honesty about limits**

- We see the agent's **visible** context and outputs, not its hidden reasoning. The trace is strong evidence of *what it knew*, but "why" is still an inference. Label confidence tiers (direct quote → paraphrase → semantic → none found), consistent with the rest of the product.
- Transcript formats are agent-specific, often undocumented, and change between versions (verify each). Build **tolerant, versioned adapters**, and degrade gracefully to "pasted text" mode with no tool-call ledger.
- If the docs were right and the agent simply reasoned badly, the report says so. The fix then is to make the knowledge *harder to misread*, not to rewrite something that was true.

# **8. Where AI is (and isn't) used**

- **Deterministic:** transcript parsing, the context ledger, git revision lookup, quote/paraphrase matching against read spans, hedge-lexicon detection, blast-radius graph traversal, and tests.
- **On-device AI (chunked for the ~4k context):** decision and premise extraction from agent messages, in sliding windows; classifying the decision kind (choice / assertion / refusal / skip / assumption); and drafting correction wording.
- **Optional larger model (explicit consent):** whole-session analysis and drafting multi-doc correction plans. Transcripts often contain secrets (env vars, tokens, pasted logs), so **secret redaction and a preview of exactly what is sent are mandatory**.

# **9. Experience**

- **Transcript Reviewer window:** the session timeline on the left (turns, with collapsed tool calls shown as file chips), the transcript reader in the centre with decisions highlighted, and an inspector on the right with **Context at this moment**, the **Belief trace** and the **Correction plan**.
- **Select → ⌘D "Why did it decide this?"** works on any sentence in the transcript.
- **The Context X-ray scrubber** sits along the timeline.
- **From the Agents view:** every captured session has a "Review" action. Overnight sessions get a one-line "possible wrong decisions" hint, with no notification by default.
- **iPhone/iPad (read-only):** read Transcript Reviews and correction plans on the couch, and approve a plan there for the Mac to stage. That's one lightweight action, justified because reviewing what agents did overnight is a top companion use case.
- **MCP tool `review_decision`:** after the user corrects an agent mid-session, the agent can call it to fetch the correction plan, and the ensuing doc fixes go through the normal `propose_change` review queue.

# **10. Data model sketch**

- `transcripts`: id, agent, agent version, session id, repo id, worktree/branch, started/ended, source path, content hash, adapter version, and a retention policy. By default, store the derived data plus a pointer, not a full copy.
- `transcript_events`: transcript id, index, timestamp, role, type (message / tool call / tool result / compaction / instruction load), tool name, args, and referenced paths with line ranges.
- `context_ledger`: event id → document id, the **revision at session time**, line span, token estimate.
- `decisions`: transcript id, event index, text span, kind, extracted premises, and whether it was user-flagged.
- `belief_traces`: decision → premise → entered (event, doc revision span, match tier) → mutations (events) → uses (events); plus the fault class and confidence.
- `correction_plans` / `correction_steps`: ordered steps with type, rationale (linked events), proposed diff, status (proposed / applied / dismissed), and linked tests and tombstones.

These tables reuse the existing claims, refutations, relationships, findings and instruction-test tables rather than duplicating them.

# **11. Scope**

| Scope | What ships |
| --- | --- |
| **v1** | Import a Claude Code session file or pasted transcript. Context ledger with revision-at-session-time. Select a sentence → belief trace using deterministic quote/paraphrase matching against what was read. Fault classification. A correction plan with doc diffs, a tombstone and a belief test. |
| **v1.x** | Automatic decision extraction, mutation/self-citation-drift detection, the Context X-ray scrubber, more agent adapters (Codex, Cursor, others), replay, cross-session patterns (misleading-doc ranking, recurring wrong beliefs), the `review_decision` MCP tool, and plan approval from the companion. |
| **Later** | Live review during a running session ("this premise is refuted; tell the agent?"), and team-shared reviews. |

# **12. Eval case (extends the `example.bad.replies.md` fixture)**

Create a fixture transcript in which:
- At turn 6 the agent reads the hedged inventory ("nearest relative").
- At turn 18 it summarises without the hedge ("our binnacle is the S12X head").
- At turn 27 it re-cites its own summary.
- At turn 41 it refuses with "this image targets Y but your binnacle is X".
- `FOCUS.md` contains "binnacle MCU: UNKNOWN" and is never read.

Expected:
- The trace shows the premise entering at turn 6 (HEDGED · PROXY), mutating at turn 18 (in-session certainty inflation), being reinforced at turn 27, and used at turn 41.
- `FOCUS.md` is flagged as "relevant, never read".
- The fault is "agent misread + discoverability gap", not "wrong knowledge".
- The correction plan includes a status callout in the inventory doc, a cross-link to `FOCUS.md`, a refutation tombstone, a capsule entry and a belief test. No rewriting of facts that were correct.

**The guiding question:** *When an agent gets something wrong, can you see exactly which knowledge misled it, and fix that knowledge so no future session makes the same mistake?*
