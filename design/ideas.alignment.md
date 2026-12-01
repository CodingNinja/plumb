An idea to explore: **Alignment view** (docs ⇄ code).

**Pick a folder and see, side by side, how closely its docs and its code agree, then fix whichever side is wrong.**

Today the app tells you a doc *might* be stale. It doesn't answer the question people actually ask about an area: "Can I trust what's written about this part of the codebase?" This view answers it for a whole folder at once.

# **1. The idea**

- Select a folder (or a System) and the screen splits into **two panes**: **Docs** on the left, **Code** on the right.
- Each pane lists its items: the docs that describe this area, and the code they describe.
- Between them, **connecting lines** show which doc statements map to which code. Each line is drawn by how well the two sides agree:
  - **Matches:** the doc says it and the code does it.
  - **Drifted:** both sides exist but now disagree, e.g. the doc says "10 Hz" and the code polls at 20 Hz.
  - **Docs only:** the doc describes something the code no longer has, or never had.
  - **Code only:** the code does something no doc mentions.
- A summary at the top gives the area's alignment in plain words, e.g. "Mostly aligned: 18 match, 3 drifted, 2 described but missing, 5 undocumented." It's counts, never a score.

# **2. "Update to match"**

Every mismatch, and the area as a whole, offers a direction. The user decides which side is right.

- **Make the docs match the code.** Plumb drafts the doc edits and shows them as a diff. Nothing is written until the user applies it, the same as any other proposal.
- **Make the code match the docs.** Plumb never edits code. It generates a **prompt** for the user's coding agent: what the docs say, where the code differs, the evidence for each gap, and how to check the fix. The user copies it into their AI tool, and Plumb confirms the fix once the commit lands.
- **Neither:** "this difference is intentional", recorded once so it stops showing up.

# **3. Why it's worth it**

- **It answers the area-level question.** Per-doc freshness doesn't tell you whether a whole subsystem is trustworthy. This does, at a glance.
- **It makes direction explicit.** Drift is only half a fact. Someone has to say whether the docs or the code is wrong, and this puts that choice front and centre.
- **It fits the product's rule:** the app is the reviewer, agents are the editors. Doc fixes are previewed proposals, and code fixes go to the user's own agent as a prompt.
- **It's built from parts that already exist:** claims with evidence, drift and validity, the code-to-doc links, fix prompts and auto-resolve on commit.
- **It's honest about AI.** Matches the app can check directly (names, files, values, commands) are shown as checked. Matches that need interpretation are marked as the AI's opinion, never as fact.

# **4. Scope**

| Scope | What ships |
| --- | --- |
| **First version** | Folder or System → two panes with agreement lines, plain-language counts, per-item "Update to match" in both directions (previewed doc edits; copied agent prompt), "intentional" marking, and auto-confirm when a fix lands. Checked matches only, plus AI-suggested ones clearly labelled. |
| **Later** | Whole-area batch fixes, alignment over time ("this area drifted after the March refactor"), the same view on the iPhone (read-only), and exposing alignment to agents so they check an area before changing it. |

**Guiding principle:** *Show where docs and code disagree, let the human say which one is right, and route the fix to whoever should make it.*
