# m3a-18: ADR adapter choices

## Context
APP_DESIGN 10.4 (adr row), 10.10 (the ADR adapter is observed) and 9.1 (decisions, decision_options) give the target; ADR layouts vary (Nygard, MADR 2/3/4, the telltale fixture's "Options" list).

## Decision
- Match: Markdown in `docs/adr`, `docs/decisions`, `architecture/decisions` or `adr` at any depth scores 30; a file named `ADR-?\d+...` or `\d{4}-...` with an ADR heading in the sniff (`# ADR-n`, `# n.`, `## Status` or a `Status:` line) scores 25; the markdown adapter scores 10.
- Key `adr:<number>`: the number is taken from the file name as written (zero padding kept), else from the title (`ADR-n`, `n.`). A file with no number (README, template) yields the markdown Output only, no decision. References such as `ADR-4` are padded to the width of the file's own number so `adr:0004` matches.
- Fields: title is the H1 minus its `ADR-n:` / `n.` prefix. Status from front matter `status`, a `## Status` section, or a `Status:` / `* Status:` line. Date likewise (`date`, `Date:`, `## Date`), UTC, zero when not parsed. Context, Decision, Consequences are the section's own text (to the next heading, Markdown kept); the MADR aliases are Context and Problem Statement (its first paragraph is also `question`), Decision Outcome.
- Status words: superseded/replaced/obsoleted, reverted, rejected/declined, deferred/postponed, proposed/draft/pending, accepted/approved/adopted/decided/implemented; anything else (for example "deprecated") is `unknown`, not guessed.
- Supersession: "superseded by ADR-x" (in the status or the text under the title) sets `superseded_by_key`, status `superseded` and the edge `adr:x SUPERSEDES adr:self`. A "Supersedes ADR-a, ADR-b" line under the title gives `self SUPERSEDES a` edges. Both ends of a pair emit the same edge; the caller dedupes. Edges are structural, confidence 1, rule `adr.supersedes@1`.
- Options: list items under "Considered Options" / "Options" / "Options considered". "Title. Rejected: reason" style items carry their outcome (chosen, rejected, deferred, considered). MADR `Chosen option: "X", because Y` marks X chosen (adding it when not listed) and Y is the reason and the rationale quote. Items with no outcome become `rejected` when an option is chosen and the decision is not `proposed`, else `considered`. "Pros and Cons of the Options" subsections fill `pros` (Good) and `cons` (Bad) by option title. Ordinals are 1-based; `subject_tokens` is empty (tripwire seeding is a later task).
- Source anchor and range are those of the H1 section. Basis observed; no intent hint is emitted (the intent names belong to M4).

## Why
Observed facts only, no guessing across layouts; keeps ids stable (zero padding as in the file name) and mirrors the column CHECK values.

## Revisit if
A real repository's ADR layout is missed (for example Status in a table), or M4 wants an intent hint for ADRs.
