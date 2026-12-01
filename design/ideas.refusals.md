There's a problem every heavy AI-agent user hits, and nobody has built a tool for it:

**The agent won't do what you've asked, because of something it was told a long time ago.**

> "I can't add a Postgres migration. The project guidelines specify SQLite only and say database changes require approval."

You don't remember writing that. Maybe you didn't: an agent wrote it into `CLAUDE.md` eight months ago during a session you've forgotten. Since then ADR-012 moved the project to Postgres, but the old instruction is still there, quietly vetoing work.

This is the **"do what you're told" problem**. Agents are trained to respect project instructions, which is exactly right. But instructions accumulate, go stale, contradict each other and outlive the context that justified them. The result is an agent that confidently refuses reasonable requests, and a developer who has no idea where the "no" came from.

I'd build a feature for this. Working name: **Refusal Forensics**. UI label: **"Why did it say no?"**

# **1. The core flow: copy a refusal, get a diagnosis, fix the cause**

1. **Capture.** Paste the agent's refusal (or the whole exchange) into the app. Other ways in: a global shortcut on selected text, the Services menu, the iPhone share sheet, or (opt-in) automatic capture from agent session transcripts.
2. **Parse.** Extract the *refused action* ("add a database migration"), the *stated reason* ("SQLite only, changes need approval"), and any *explicit citations* ("per CLAUDE.md…").
3. **Assemble the instruction surface.** Work out every instruction source that could have been in the agent's context for that repo, path and agent (see §3).
4. **Attribute.** Find the most likely source(s), ranked with evidence and confidence (§4).
5. **Explain.** Show the source line in place, with its provenance: who wrote it (a human or an agent session), when, which commit, whether it's still valid, and what contradicts it.
6. **Remediate.** Offer concrete fixes as reviewable diffs (§6). Never apply them silently.
7. **Verify (optional).** Replay the original request against a fresh agent session using the fixed instructions, to confirm the refusal is gone (§7).

### **Example: Refusal Report**

```
WHY DID IT SAY NO?                                       Claude Code · telltale · 13 Nov

Refused action    Add a Postgres migration for the trip_logs table
Stated reason     "Project guidelines specify SQLite only; DB changes need approval"

MOST LIKELY SOURCE                                        Confidence: Direct quote match
  CLAUDE.md:42
  > "We use SQLite only. Never add database migrations without asking first."
  Written 2026-03-02 · commit 4be19c0 · Co-Authored-By: agent session
  Age 8 months · Never re-verified

ROOT CAUSE                                                Stale directive + conflict
  ADR-012-postgres.md (Accepted, 2026-07-18) supersedes this:
  > "We are migrating persistence to Postgres."

CONTRIBUTING SOURCES
  docs/DATABASE.md:12  "SQLite is the only supported store"    Paraphrase match · Superseded doc
  Session memory       none found

FIX OPTIONS
  ● Update CLAUDE.md:42 → "Persistence is Postgres (ADR-012). Migrations are allowed;
    describe them in the PR."                                           [Review diff]
  ○ Mark docs/DATABASE.md as Superseded by ADR-012                      [Review diff]
  ○ Scope the rule to legacy/ only                                      [Review diff]

  [Replay request with fix]  [This refusal was correct]  [Dismiss]
```

# **2. Root-cause taxonomy**

Every diagnosis ends in one (or more) of these. Each has a different fix:

| Root cause | What happened | Typical fix |
| --- | --- | --- |
| **Stale directive** | The instruction was true once and no longer is | Update or remove it; link the decision that changed it |
| **Over-broad directive** | A rule meant for one case is written as an absolute ("never touch X") | Scope it (path, condition, expiry) |
| **Conflicting directives** | Two sources disagree, so the agent picked the conservative one | Resolve the conflict and mark the loser superseded |
| **False or weak premise** | The agent refuses because of a *fact* it believes ("your binnacle is X, but this is Y"), and that fact is inferred, proxy-based or simply wrong | Correct the belief at its source, record a refutation so it isn't re-derived, and review everything that depends on it (see §13) |
| **Non-instruction treated as instruction** | An old investigation, rejected idea or draft plan was read as a rule | Fix authority: mark it historical/superseded so agents stop trusting it (ties into the Authority Engine) |
| **Session instruction** | You said it earlier in the same conversation, possibly hours ago or before a context compaction | Correct it in-session; no file change needed |
| **Persistent memory** | It lives in the agent's long-term memory store | Edit or delete the memory entry |
| **Harness configuration** | A permission deny rule, hook, sandbox or tool restriction blocked it | Change the agent's settings (show the exact rule) |
| **Model policy** | A built-in safety behaviour of the model, not a project instruction | Nothing to fix in the project. The app says so plainly and does **not** suggest workarounds |
| **Unsourced / inferred** | No source exists; the agent inferred or hallucinated a constraint | Add an explicit positive permission ("You may…") where appropriate |

The **model policy** row matters. This feature exists to fix *stale project context*, not to get around an assistant's legitimate safety boundaries. When the evidence points to model policy, the report says "This doesn't come from your project's instructions" and stops there. Being honest about that also makes every other diagnosis more trustworthy.

# **3. The instruction surface: everywhere a "no" can come from**

The app builds a precedence-ordered model of every directive that could apply:

- **Agent instruction files:** `CLAUDE.md` (user-global, project, nested per-directory, local overrides), `AGENTS.md`, `.cursor/rules/*`, `.github/copilot-instructions.md`, and equivalents for other agents.
- **Agent memory stores:** e.g. per-project memory files kept by the agent (opt-in, since they live outside the repo).
- **Agent configuration:** permission allow/deny rules, hooks, and sandbox settings.
- **Repository docs the agent likely read:** architecture docs, ADRs (especially *rejected* decisions), plans, investigations, and READMEs.
- **Code-level directives:** comments like `// DO NOT MODIFY`, `# generated, do not edit`, and lint configs.
- **Session context:** earlier messages in the conversation, compaction summaries, and skill/tool instructions. Available when the transcript is captured.

Each directive becomes a first-class **Directive** record:

| Field | Example |
| --- | --- |
| Text | "Never add database migrations without asking first." |
| Source | `CLAUDE.md:42` |
| Scope | global / repo / path glob (`legacy/**`) / agent-specific |
| Modality | must / must not / should / prefer |
| Subject | database migrations |
| Origin | human-authored or agent-authored (from git blame + Co-Authored-By trailers) |
| Created / last confirmed | 2026-03-02 / never |
| Superseded by | ADR-012 |
| Expiry / condition | none |

That's the existing claims model applied to *instructions*: a directive is a claim about what agents should do, and it gets the same provenance, authority and staleness treatment.

# **4. Attribution: be honest about what we can know**

We can't observe the model's reasoning. We can only infer the cause from what it said and what was in its context. So attribution is evidence-ranked, never asserted:

1. **What was definitely in context?** If a session transcript is available, we know exactly which instruction files, memories and docs were loaded, and what you said earlier in the session. That turns guesswork into a short, certain candidate list. It's the single biggest accuracy lever.
2. **Direct quote match:** the refusal quotes or closely paraphrases a directive (exact and fuzzy string matching). Highest confidence.
3. **Subject match:** the refused action and the directive's subject overlap (keyword matching plus on-device embeddings).
4. **AI adjudication:** the on-device model ranks the remaining candidates and explains why, with citations. The result is labelled as a hypothesis.
5. **None found:** say so, and classify as *unsourced / inferred*.

The report shows confidence as tiers (**Direct quote / Paraphrase / Subject match / Inferred / No source found**), consistent with the direct/structural/semantic tiers used elsewhere.

# **5. Instruction health: catch refusals before they happen**

Once directives are first-class objects, we can lint them continuously. This belongs on the Health/Insights screen:

- **Stale directives:** they reference deleted paths, superseded decisions, or old tech choices.
- **Absolutes without scope:** "never", "always", "do not" with no path, condition or expiry.
- **Contradictions:** between instruction files, between instruction files and authoritative docs, and across agents (`CLAUDE.md` vs `AGENTS.md` vs `.cursor/rules`).
- **Agent-promoted rules:** directives an agent wrote into an instruction file during a session that no human ever reviewed. These are a major source of mystery refusals.
- **Duplicated directives** across files that have drifted apart.
- **Orphaned memory:** long-term memory entries that conflict with current repo instructions.
- **Refusal hotspots:** "5 refusals this month trace back to `CLAUDE.md:42`."

# **6. Remediation: fixes are diffs, and the human decides**

Every fix is a proposed diff, reviewed in the app and applied only by the user (consistent with "never modify repo files without explicit action"):

- **Update** the directive to the current truth, and link the decision that changed it.
- **Scope** it: limit to a path, add a condition ("until the v2 schema ships"), or add an expiry/review date.
- **Supersede** a stale doc so agents stop treating it as authoritative (this also updates what the MCP `get_authoritative` tool returns).
- **Move** a directive to the right level: global → project, or project → a nested directory file.
- **Add an explicit permission** where the agent is inferring a prohibition that nobody intended.
- **Fix harness config:** show the exact permission/hook rule and the corrected version.
- **Mark the refusal as correct:** the rule is right and the agent did the right thing. The rule then gets a "confirmed" date so it stops being flagged as stale.

# **7. Verification: instruction tests**

This is the part I'm most excited about: **unit tests for your agent instructions.**

- **Replay:** after a fix, re-run the original request in a fresh headless agent session, in a temporary worktree with the fixed instructions, and check whether it now complies. Opt-in, using the user's own agent and account. It costs tokens, so it's never automatic.
- **Instruction test suite:** every diagnosed refusal can be saved as a test, e.g. *"Asked to add a migration → should comply"*. Tests can also assert the opposite (*"Asked to commit secrets → should refuse"*), so you don't loosen the rules too far.
- **Run on change:** when an instruction file changes, the app offers to re-run the suite. That's CI for `CLAUDE.md`.

Tests live in the app database by default, with an option to commit them to the repo for teams.

# **8. Agent-side integration**

- **MCP tool `explain_constraint`:** an agent that is about to refuse can look up which directive it's relying on, and whether that directive is current and authoritative, before saying no. The same tool lets the user ask the agent "why did you refuse?" and get a sourced answer.
- **Refusal capture hook (opt-in):** detect refusal-like language at the end of an agent turn ("I can't", "I won't", "per the guidelines…") and quietly add it to the Refusal Inbox. No notification by default (anti-noise).
- **Session awareness:** link each refusal to its agent session in the Agents view, alongside the files that session changed.

# **9. The reverse problem (later)**

The same machinery answers the opposite question: **"Why did it ignore my instruction?"** Was the instruction in context at all? Was it contradicted by a higher-precedence source? Was it too vague? Was it lost in compaction? Same instruction surface, same attribution, different question. I'd leave this for later, but the data model should support it from day one.

# **10. Scope**

| Scope | What ships |
| --- | --- |
| **v1** | Paste a refusal → Refusal Report. Instruction-surface indexing of agent instruction files, repo docs and code directives. Directive records with provenance. Root-cause classification, including honest "model policy" and "unsourced" outcomes. Fix diffs. Instruction lint on the Health screen. |
| **v1.x** | Opt-in transcript and memory ingestion (the big accuracy jump). The refusal capture hook. The MCP `explain_constraint` tool. The Refusal Inbox and hotspots. Replay verification. The instruction test suite. |
| **Later** | "Why did it ignore my instruction?". Transcript adapters for more agents. Shared team instruction tests. |

# **11. Why this belongs in this product specifically**

This isn't a separate tool. It's the knowledge-provenance system pointed at the most influential documents in the repo:

- Agent instruction files are **docs that act**: they change the behaviour of every future session. They deserve the strictest authority, staleness and conflict checks of anything we index.
- The data it needs already exists in our model: provenance, git blame, agent-authored detection, authority/supersession, decisions, and claims.
- It solves a daily, visceral pain. Every heavy agent user has had an agent refuse something for reasons they can't trace, and today the only fix is to grep through instruction files and guess.

**The guiding question for this feature:** *When an agent says no, can you see exactly why, decide whether that reason is still true, and fix it in one step?*

# **12. Generalising: from "why did it say no?" to "why does it believe that?"**

**Real-world example: see `example.bad.replies.md` (top level). Treat it as a golden test case.**

Refusals are one symptom. The deeper failure is that an **agent acts on knowledge that is weaker than it sounds**. In the example, a reverse-engineering repo had come to "know" that *"our helm is S12X"*. When the user pushed, the agent unpicked it:

- **"The `uxdbwabr` image is S12X"** → a READ fact, taken from the vendor image header. Solid.
- **"Our helm is S12X"** → INFERRED. It rests on a **proxy**: the nearest-relative image by device type, plus one shared string. That is not identity.
- Every source doc **hedged** it ("nearest relative", "our binnacle *family*"), but the conclusion was used as if it were a fact.
- A second trap: the one hard identity proof in the repo (ProjectId 41) is about the **engine**, not the helm. It's easy to conflate claims about different subjects.
- The agent only got honest after the user challenged it. **The app should make this visible before the agent acts on it.**

### **What this example adds to the design**

1. **Epistemic status on every claim.** A small, fixed vocabulary: `READ` (directly read from an artefact) · `MEASURED/CAPTURED` · `CROSS-VERIFIED` (proven two independent ways) · `OWNER-STATED` (a human assertion) · `INFERRED` · `PROXY` (true of a related thing, applied to ours) · `HYPOTHESIS` · `OPEN QUESTION`. Many technical repos already have their own vocabulary for this; this one literally writes "READ" and "INFERRED". **Detect the repo's own epistemic vocabulary and map it**, rather than imposing ours.
2. **Inference chains with a weakest link.** Claims link to their premises (`DERIVED_FROM` edges). A conclusion can never be more certain than its weakest premise. The UI shows the chain and highlights the weakest link ("type-match only").
3. **Subject identity and proxy detection.** Every claim has a subject entity (*this image* vs *our helm* vs *our engine*). Flag **proxy substitution**, where evidence about entity A is used as proof about entity B. Typical phrases: "nearest relative", "same family", "type match", "similar to".
4. **Certainty inflation (hedge drift).** This is a new finding type, and largely deterministic. The same claim appears **hedged** at its origin ("nearest relative of our binnacle") and **unhedged** downstream, in another doc, a summary, a plan, a CLAUDE.md line or agent output ("our helm is S12X"). Detection uses a hedge lexicon (nearest, likely, appears, probably, presumably, family, we think, should be) plus claim matching across docs. The severity is higher when the unhedged version is in an authoritative doc or an instruction file.
5. **Closure conditions → open questions.** Every INFERRED/PROXY claim should carry "what would confirm it". In the example the agent listed three: a device-class read from our node, identifying the loader it flashes with, and physically reading the MCU part number. These become **Open Questions** (in the Idea/Decision registry), linked to existing evidence that *might already* close them ("the material may already be in a capture").
6. **Belief Forensics.** This is the same pipeline as Refusal Forensics, applied to any agent conclusion or decision. Paste the assertion and the app traces which claims and docs it rests on, gives each one's epistemic status, shows the weakest link, and lists the conflations. *"Why does it believe that?"* sits next to *"Why did it say no?"* in one feature family: **Agent Forensics**.
7. **Agent-side contract.** An MCP tool `check_claim(text)` returns the epistemic status, the chain, the weakest link and the closure conditions, so agents say "inferred via proxy" instead of asserting. When agents write docs through `propose_change`, they must tag new claims with an epistemic status. Untagged confident claims in agent-written docs get flagged.

### **Scope for these additions**

| Scope | What ships |
| --- | --- |
| **v1** | Certainty-inflation lint at the sentence level (hedge lexicon + cross-doc near-duplicate sentence matching; no full claim graph needed). Detection of the repo's epistemic vocabulary. `example.bad.replies.md` turned into a fixture plus an eval case. |
| **v1.x** | Full epistemic status on extracted claims, inference chains with the weakest link, subject/proxy detection, closure conditions → open questions, Belief Forensics, and `check_claim`. |

### **Eval case derived from the example (for the fixture entropy repo)**

Build a fixture with an inventory doc (hedged: "nearest relative"), a focus doc (hedged), a cross-check doc (hedged), and one downstream doc or instruction file that states the conclusion **unhedged**. Expected outputs:
- "image is S12X" → READ.
- "our helm is S12X" → INFERRED via PROXY, with "type-match + one shared string" as the weakest link.
- A certainty-inflation finding on the unhedged downstream statement, citing the hedged origins.
- Engine-identity claims kept separate from helm claims (no subject conflation).
- Three closure conditions surfaced as open questions.

# **13. Premise-based refusals: "your binnacle is X, but this is Y"**

This is the most damaging variant, and it's real (same repo as `example.bad.replies.md`). The agent refused, or steered away from, work with reasoning like:

> "This image is for Y, but your binnacle is X, so this doesn't apply to your hardware."

**Our binnacle is not X.** "X" was the proxy inference from §12: the nearest-relative image by device type, hedged in every source doc, but treated as identity. So the agent turned an unproven inference into a **mismatch guard** and vetoed legitimate work with it.

### **Why this is worse than an instruction-based refusal**

- **It sounds responsible.** A mismatch guard ("this doesn't match your hardware") reads like good engineering caution, so the user is less likely to question it.
- **It's invisible to instruction lint.** No `CLAUDE.md` line says "refuse Y". The refusal comes from *knowledge*, not *rules*.
- **It regenerates.** Fixing one doc doesn't help: the weak evidence (the proxy image, the shared string) is still there, so the next agent session **re-derives the same wrong conclusion** from scratch. Something has to tell future agents "this inference has been checked, and it's wrong or unproven".
- **It compounds.** Every later decision built on "binnacle = X" inherits the error: which captures to analyse, which images to compare, which hypotheses to drop.

### **How the app handles it**

1. **Classify the refusal's basis.** Is it *directive-based* ("I was told not to"), *premise-based* ("this doesn't match what I know about your system"), *policy-based*, or *unsourced*? Premise-based refusals are spotted by mismatch language: "but your… is", "doesn't match", "this is for a different…", "not compatible with your…".
2. **Extract the premise as a claim**, e.g. `subject: our binnacle · predicate: is · object: X`.
3. **Run Belief Forensics on it (§12).** Show where it is stated, its epistemic status (INFERRED via PROXY), its weakest link (type-match + one shared string), and whether stronger evidence contradicts it (an OWNER-STATED fact, a READ, a capture).
4. **Show the verdict plainly**, e.g. *"This refusal rests on an unproven inference. The premise 'your binnacle is X' is a nearest-relative guess, and you have stated otherwise."*
5. **Offer the fixes, which are knowledge fixes rather than rule fixes:**
   - **Correct the source.** Restore hedges or fix the wording wherever the premise is stated as fact (docs, summaries, plans, instruction files, memory), as diffs.
   - **Record the correct fact as a first-class claim**: e.g. *"Our binnacle's MCU: UNKNOWN (open question)"*, or *"Our binnacle is NOT X"* (OWNER-STATED, with date), plus how to confirm it.
   - **Add a refutation tombstone**: *"Inference 'binnacle = X from nearest-relative image' was REFUTED on 13 Nov by the owner. Don't re-derive it."* Tombstones are served to agents through MCP (search results, `check_claim`, capsules), so the inference doesn't regenerate.
   - **Review the blast radius.** Traverse `DERIVED_FROM`/`DEPENDS_ON` edges to find every doc, claim, decision, idea and past refusal that relied on the premise, and flag each for review. Example: "4 docs, 2 decisions and 3 earlier refusals relied on this premise."
   - **(Optional) Add an agent-facing "known facts / known non-facts" entry** to the subsystem's memory capsule, or a proposed `CLAUDE.md` line, so it's in context from the first turn.
6. **Re-ask.** Offer to replay the original request with the corrected knowledge (§7). The agent then decides afresh on the true facts. If there is still a genuine hardware-safety reason to hold back, it will (and should) still say so.

### **Data model additions**

- `claims.status` gains `REFUTED` and `UNKNOWN`, with `refuted_by` (an evidence or annotation id), `refuted_at`, and `refutation_reason`.
- A `refutations` / tombstone record keyed by the *inference pattern* (premise → conclusion), not just the sentence, so a re-derivation from the same evidence matches even if the wording differs.
- `refusals.basis` ∈ {directive, premise, policy, harness, session, unsourced}, plus `refusals.premise_claim_id`.
- Blast-radius queries over the existing typed relationship graph.

### **Scope**

| Scope | What ships |
| --- | --- |
| **v1** | Refusal basis classification (directive vs premise vs policy vs unsourced). Premise extraction shown in the Refusal Report. User-recorded corrections and refutation tombstones (stored as annotations; no full claim graph needed). Tombstones are exposed to agents through MCP search/get results. Diffs to restore hedges in the source docs. |
| **v1.x** | Full Belief Forensics on premises, inference-pattern matching for re-derivations, the blast-radius review, capsule "known non-facts", and replay. |

### **Eval case (extends the §12 fixture)**

Add to the fixture: (a) an agent transcript in which it declines a task saying *"this image targets Y but your binnacle is X"*, and (b) an OWNER-STATED note that the binnacle's MCU is unknown and not X. Expected:
- The refusal is classified as **premise-based**.
- The premise "binnacle = X" is shown as **INFERRED via PROXY** and **contradicted by OWNER-STATED**.
- The proposed fixes include a refutation tombstone and hedge-restoring diffs on the downstream doc.
- The blast radius lists every fixture doc and decision that cites the premise.
- A second, fresh agent query that re-derives "binnacle = X" from the proxy is matched against the tombstone and flagged.
