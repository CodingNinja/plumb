# fp-20: decision keys for root decisions/ folders, unnumbered and dated files

## Context
The ADR adapter keyed a decision by the leading number of its file name (`adr:<number>`) and wrote no record for a
file without one. This repository keeps 560+ decisions as `decisions/<task-id>-<slug>.md` at the root, unnumbered, so
none of them became a decision and `find_decisions` / `check_prior_decisions` answered "no prior decision" wrongly
(audit-dogfood 1.2, greenfield readiness T1). Dated names collided: `2026-11-27-x.md` and `2026-11-28-y.md` were both
`adr:2026`. A key is permanent: judgments, watches and supersession edges hang on it, so the format is recorded here.

## Decision
- **Key format (never change it without a migration):**
  - A file whose name starts with a number keeps `adr:<number>` exactly as before (zero padding as written:
    `0001-x.md` is `adr:0001`, `ADR-12-x.md` is `adr:12`). Else a number in the title (`# ADR-5: X`, `# 5. X`) gives
    `adr:<number>`, as before.
  - Otherwise the key is `decision:<stem>`: the file name without its extension, lower-cased, with every run of
    characters other than letters, digits, `.`, `_` and `-` replaced by one `-`, and leading/trailing `-` and `.`
    trimmed. `decisions/ui-02-mark-legend.md` is `decision:ui-02-mark-legend`; `My Decision (v2).md` is
    `decision:my-decision-v2`. The key depends on the file name only, never on its title or content.
  - A name that starts with a date (`YYYY-MM-DD` or `YYYY_MM_DD` followed by `-`, `_`, `.`, space or the end) is a
    date, not a number: `2026-11-27-x.md` is `decision:2026-11-27-x`, and the date is the decision date when the file
    states none. An eight-digit run without separators (`20261127-x.md`) is still read as a number, as before.
  - The folder is not part of the key, the same as for numbered ADRs: two folders holding the same stem share a key.
- **Which files:** Markdown directly in a root-level `decisions/` folder is claimed with score 20 (below the ADR
  name score 25 and folder score 30, above markdown's 10). Subfolders (`decisions/verify/`) and `decisions/` folders
  below the root are not claimed by this rule (the ADR folders keep their own rules).
- **Never a decision:** a file named README, index, `_index`, toc or contents, or with the word `template` in its
  name (`adr-template.md`, `0000-template.md`; `m4-03-templates.md` is a decision), gets the markdown Output only,
  numbered or not. A file without a number that is not directly in a folder named `decisions` or `adr`, and has no
  Decision, Context or Status, is not a decision either (verification ledger entries such as `verify/V1.md`).
- **Fields of an unnumbered file:** title is the first level-1 heading, else the first heading of any level that is
  not a section name. The swairm kit's `### <id> · <date> · <milestone> · <title> (PROPOSED)` gives the last segment
  as the title and the date segment as the date; a title led by the file's own id (`ui-02: ...`) drops the id; a
  trailing capitalised status in brackets (`(PROPOSED)`) is the status when the file states no other. Context,
  Decision and Consequences come from the heading sections as before, else from a paragraph led by the label
  (`Context:`, `**Decision:**`, `**Why.**`) up to the next label line or heading. A heading that begins with
  "Decision"/"Decisions" and says more (`## Decisions (by convention)`) counts for an unnumbered file. Why /
  Rationale fills the rationale quote when no MADR "because" gave one. A status that is not written stays unknown
  ("built" is unknown); nothing is guessed.
- Adapter version 1 to 2 (outputs change for unnumbered and dated files; numbered goldens are byte-identical).

## Why
Option A of audit-dogfood 1.2: no file is renamed, the swairm kit keeps writing what it writes, and every customer
repository laid out the same way benefits. The stem is the only identity a file has that edits to its content cannot
change; lower-casing avoids two keys for one file on a case-insensitive disk.

## Revisit if
A frontmatter `id:` field is wanted to override the file name (it must exist before a repository's first decision,
or early decisions are re-keyed); file names arrive in decomposed Unicode (NFD) and need normalising; or a repository
keeps unrelated documents directly in a root `decisions/` folder.
