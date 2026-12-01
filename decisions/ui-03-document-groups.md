# ui-03: document groups (headings, descriptions, classification)

## Context
The PO's Documents page (telltale repo) showed an "Investigation" group holding one card that describes a command
line tool (site/docs/workbench/analysis.md: "telltale analyze runs the Workbench's analyses..."), and a "Session notes"
group of 81 cards that were mostly plans, design notes and briefs.

## Findings (traced with the real classifier, path evidence, on the telltale file list)
1. analysis.md: the only evidence is the filename token ANALYSIS (+2 investigation). The page is user documentation
   for a feature called "analysis", not an investigation.
2. notes/*: the directory `notes/` gives session_notes +3, which beat the filename tokens PLAN, DESIGN (+2 each).
   So 26 `*-plan.md` and 3 design notes were Session notes.
3. notes/device-api-plan.md: tokens API and PLAN tie at +2 and the taxonomy order picked api_reference.

## Decision (backend/internal/engines/intent)
- `notes/` is a weak directory (+1.5, `WeightWeakDirectory`): below a filename token, still classifies a bare name
  (handover-*.md stays Session notes). `sessions/`, `scratch/` and the other directories keep +3.
- A page named ANALYSIS under docs/, doc/ or documentation/ scores guide_setup (+2) instead of investigation.
  Outside a docs folder ANALYSIS is still an investigation.
- When a file name's tokens point at different intents, the intent of the last word gains +0.5 (`WeightHeadWord`):
  "device-api-plan" is a plan. Never outweighs a second token.
- The existing confidence test used PLAN_ARCHITECTURE: its runner-up is now 2.5, test updated.

## Why
Spec 10.7 gives directory +3 > token +2, which is right for plans/, adr/ and specs/ (names that say what the file
is) but wrong for notes/, a generic container. Changes are narrow; no other intent's evidence moved.

## Effect on the telltale file list (path evidence only)
Session notes 88 -> 57, Plan 0 -> 26, Design proposal 0 -> 3, Investigation 1 (head-helm-config-research, via
RESEARCH token), analysis.md -> Guide.

## Not changed (findings, see handoff)
Briefs, status reports, reviews, handovers, README_A/README_B and the like still land in Session notes or Other.

## Revisit if
Spec 10.7 is rewritten (the weak-directory rule and the head-word rule are spec deltas for PO approval).
Weights are L1 only; existing indexes pick the change up at the next intent run.
