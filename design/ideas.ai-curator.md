Idea: **the AI curator. Plumb says "not sure" instead of guessing wrong, and AI fixes what it got wrong.**

PO, 2026-11-29: Plumb says some things that are wrong because it guesses. Example: the Weather system's "In one
paragraph" quotes a sentence about data sources, which doesn't say what Weather is. "I'm not sure" is better than a
wrong guess. Build a screen in the app where AI looks over everything and the person just accepts or rejects each
change. Local AI can do the sorting.

**AI suggests, evidence decides, a human confirms** (same rule as ideas.ai-indexing.md). Nothing here is needed for
Plumb to work with AI off.

# **1. The fundamental issue: Plumb attributes things it can't be sure of**

The Weather summary is one symptom. Everywhere Plumb links one thing to another it is guessing from names, folders,
text overlap and scores, and a wrong link shows as fact. The attributions to audit and fix:

- a document belongs to a system, and which document is a system's source of truth;
- a system's one-paragraph summary, its documents' kinds, and which are "competing";
- a document's claims point at code, symbols and files (and a finding is about the wrong document or file);
- a decision, idea or open question belongs to a system or a document;
- a code file belongs to a system; a document is "authoritative", "superseded" or "the same as" another;
- "last changed", "who changed it" and freshness, when they hang on the wrong document.

**The rule: every attribution carries a confidence and the evidence behind it, and below the bar Plumb says "not
sure".** One shared place decides this, not each screen, so no screen can show a guess as fact.

- Low confidence shows in plain words ("Not sure which document describes Weather") with the next step ("Ask AI to
  check"). The wrong link is not shown, and counts that depend on it say they are partial.
- The bar is one number per kind of attribution, kept in one place, tuned from real corrections (section 4).
- Weather's summary is the first case: quote only when the document is about the system (under its folders or named
  for it) and the paragraph describes the thing, not the document ("This document lists..." is skipped); else "No
  summary yet".
- **First job: an audit.** Run the AI over every attribution in a real repository (this one, fish-mfd), compare with
  what Plumb says, and count how often each kind is wrong. That list sets the order of the fixes.

# **2. The review screen**

One screen, "Check Plumb's guesses" (Mail-style list and detail, keyboard first).

- Local AI sorts first: it groups the shaky guesses by system and kind, cheap and private. A stronger AI (the
  person's own agent or a hosted model) takes only what local AI can't settle.
- Each card says: what Plumb shows now, what the AI thinks it should be, the evidence it cites (quoted lines, files),
  and why. Buttons: **Accept**, **Not This**, **Edit**. **Fix Everything** (and per group) accepts every suggestion that has evidence in one step: a sheet first says how many will be corrected, how many stay "not sure" and how many rewrites become proposals; bulk accepts are recorded as bulk; one undo reverses it.
- "Not sure" is a valid AI answer and stays "Not sure".
- Nothing changes until Accept; one undo reverses it.

# **3. Corrections stick: the mapping file**

An accepted fix is written to a small readable file in the repo (`.plumb/curation.json`, shared through git like
`.plumb/annotations.json`). It overrides the guess for that item:

- which documents and code belong to a system, and which document is its source of truth;
- what a document's claims point at, and which things (decisions, ideas, findings) belong to which document;
- a system's summary, or "no summary"; a document's kind.

The file is plain, one entry per correction with the evidence and who accepted it (a person, or an AI the person
approved). Plumb's own matching reads it first. The next index run gives the corrected answer and the guess does not
come back. Deleting an entry returns to Plumb's guess.

# **4. Learn how good the guesses are**

Every Accept or Not This is a label. Kept together they say how often each kind of guess was right, so the bar in
section 1 can move with evidence, and the review screen can say "Plumb's summaries were right 6 times in 10 here".
This is also the way to measure how good the AI is: its suggestions that people accept versus reject.

# **5. Rewriting documents (second step)**

When the fix is the document, not Plumb's reading of it, the agent drafts the rewrite through the existing proposal
route (`propose_change`), using Plumb's tools to check its own work: the finding must be gone and no new ones may
appear. The person sees a diff and accepts it. It never edits the working tree directly (decision D12).

# **Guardrails**

- The AI can't change settings, turn checks off or write the ledger. Its only outputs are mapping entries and
  proposals.
- A suggestion that clears a problem by deleting the thing is flagged, not accepted quietly.
- Every AI-made entry is labelled as AI-made and can be reviewed or removed.
- Provider-agnostic: on-device model, the person's agent over MCP, or a hosted model, all behind the same seam.

# **Build order**

0. The audit: AI checks every kind of attribution on a real repository; the error rates rank the work.
1. One shared confidence-and-evidence rule for every attribution; "not sure" shown instead of a wrong guess (no AI).
2. The mapping file and Plumb reading it first.
3. The review screen with a local-AI first pass.
4. Stronger AI for what local can't settle.
5. Document rewrites through proposals.
6. Accept/reject history and the guess-quality numbers.
