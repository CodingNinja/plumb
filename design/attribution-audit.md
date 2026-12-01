# The attribution audit

Plumb links things to other things from names, folders, text overlap and scores. This audit lists every one of those
links in a repository, with the evidence Plumb used, so an AI or a person can mark each one **right**, **wrong** or
**unsure**. It does not fix anything. Design: `design/ideas.ai-curator.md`, section 1.

## How to run it

1. Have the repository indexed by Plumb. To leave your real Plumb data alone, index into a scratch folder:
   `plumbd -data <scratch folder> -repo <repository> -socket <short path in a private folder>` and leave it running
   until the log says `pipeline: snapshot published` (about 10 minutes for this repository).
2. From `tools/attribution-audit`:
   `go run . -data <data folder> -out audit.json -sample 15`
   - `-data` is Plumb's data folder (the one holding `Repos/`). With more than one repository, add `-repo <id>`.
     Or give `-db <index.sqlite>` directly.
   - `-snapshot <id>` audits another branch or copy; the default is the main branch.
   - `-sample 15` also writes `audit.sample.json`: 15 evenly spaced rows of each kind, ready to read.
3. The tool never writes to the data folder. It opens a private copy of the index and deletes the copy when done.

It prints a short table of how many rows each kind has, and writes `audit.json`.

## How to read the result

`audit.json` has `counts` (rows per kind) and `rows`. Every row says:

| Field | Meaning |
|---|---|
| `kind` | which sort of attribution (table below) |
| `subject` | the thing Plumb is talking about (a document path, a system, a claim, a decision title) |
| `subject_path` | the document or file the subject lives in |
| `attributed_to` | what Plumb says it belongs to or is |
| `score`, `margin` | how sure Plumb was: the score, and how far ahead of the runner-up. Empty when Plumb kept no number |
| `inputs` | everything Plumb used: the rule, the reason, the quoted text, the folder, flags such as `document_under_system_folder` |

To judge a row, read `subject`, `attributed_to` and `inputs`, and ask: would a person who knows the project agree?
Mark it right, wrong, or unsure ("I can't tell from this evidence" is a fine answer, and is what Plumb should say too).

| Kind | What Plumb says | Row reads as |
|---|---|---|
| `doc_to_system` | this document belongs to this system | subject path belongs to `attributed_to` |
| `system_source_of_truth` | this is the document to trust for the system | system `subject`, document `attributed_to` |
| `system_summary` | the sentence shown as the system's summary | `attributed_to` is the quoted sentence |
| `doc_kind` | what sort of document this is (decision, plan, readme...) | `attributed_to` is the kind, `score` the confidence |
| `claim_to_code` | a sentence in a document is about this code | empty in the current index (see below) |
| `code_without_doc` | code no document describes | empty in the current index |
| `doc_to_code` | the document refers to this file or symbol | |
| `mention_to_target` | a path, symbol or command in the text points here | `status` says whether Plumb found it, was unsure (`ambiguous`) or found nothing |
| `decision_to_system`, `idea_to_system` | the decision or idea belongs to this system | |
| `decision_to_doc`, `idea_to_doc` | the decision or idea was found in this document | |
| `code_file_to_system` | this code file belongs to this system | empty in the current index |
| `doc_authority` | current / superseded / working notes, and the lifecycle | `attributed_to` is `label/lifecycle` |
| `doc_supersedes` | the subject replaces (`SUPERSEDES`) or is the same as (`DUPLICATES`) another document | `inputs.relation` says which |
| `doc_same_as` | the document is a near copy or same topic as the group's main document | |
| `last_changed` | the last change to this document was this commit | |

The source of truth and the summary are worked out when Plumb is asked, not stored, so the tool repeats Plumb's
choice (`service/lists/systemfacts.go`, `sourceOf`). If that code changes, change `source.go` with it.

## First findings: this repository, 2026-11-29

Indexed fresh into a scratch folder (1,356 documents, 41 systems). 25,931 rows. I read 15 rows of each kind (evenly
spaced through the list, `tools/attribution-audit/first-sample.json`) and judged each from the evidence in the row,
not by asking the author. "Unsure" means the evidence in the row could not settle it. Samples are small: read the
rates as a ranking, not a measurement.

| Kind | Rows | Right | Wrong | Unsure | Wrong rate |
|---|---:|---:|---:|---:|---:|
| `idea_to_system` | 109 | 0 | 15 | 0 | 100% |
| `system_summary` | 36 | 1 | 12 | 2 | 80% |
| `decision_to_system` | 578 | 2 | 10 | 3 | 67% |
| `system_source_of_truth` | 37 | 2 | 6 | 7 | 40% |
| `doc_kind` | 1,356 | 5 | 5 | 5 | 33% |
| `doc_to_system` | 1,054 | 4 | 4 | 7 | 27% |
| `doc_supersedes` | 45 | 2 | 4 | 9 | 27% |
| `doc_to_code` | 3,930 | 12 | 2 | 1 | 13% |
| `mention_to_target` | 15,385 | 11 | 2 | 2 | 13% |
| `doc_authority` | 1,356 | 6 | 1 | 8 | 7% |
| `last_changed` | 1,356 | 14 | 0 | 1 | 0% |
| `decision_to_doc` | 578 | 14 | 0 | 1 | 0% |
| `idea_to_doc` | 109 | 15 | 0 | 0 | 0% |
| `doc_same_as` | 2 | 0 | 0 | 2 | only 2 rows, both unsure |
| `claim_to_code`, `code_without_doc`, `code_file_to_system` | 0 | | | | Plumb stores nothing of this kind yet |

### What goes wrong, by kind

- **Idea to system (all wrong).** The "system" is just the folder holding the document (`design`, `decisions`). It
  says nothing about which part of the product the idea concerns. Many ideas are also not ideas ("Loading", "Agents",
  "Timeline edge": headings).
- **System summary (12 of 15 wrong).** The quoted sentence comes from whichever document was picked, so every
  wrong source of truth gives a wrong summary. Even with a sensible document the first sentence is often a status
  line ("Status: done by convention", "Written 2026-11-24 for the PO", "Context: ...") not a description. Only the
  one system whose own README was picked (`queries`) read right. The planned rule (quote only a document inside the
  system's folders or named for it, skip text that describes the document) would have kept 1 of the 15 and said "No
  summary yet" for the rest.
- **Decision to system (10 of 15 wrong).** Most decision records are attributed to a system called `decisions`: the
  folder they are filed in. Where a real system was named (`backend`) it was right.
- **Source of truth (6 of 15 wrong).** The pick is the most authoritative member, and members come from paths
  mentioned in a document, not from where the document lives. So a decision note that mentions `demo` code becomes
  the source of truth for the `demo` system (a Mermaid PDF bug), and `design/ideas.more.md` for `api`. The row's
  `document_under_system_folder` is false for 13 of 15 picks. A system called `golang-org` (an import path) and
  `run`, `b`, `notes` are not systems at all.
- **Document kind (5 of 15 wrong).** Handoffs and decision records with a tidy structure are called
  `generated_reference` (full confidence). Documents Plumb could not place are honestly `other` at confidence 0.
- **Document to system (4 of 15 wrong, 7 unsure).** `CLAUDE.md` belongs to `backend`; a UI decision to `engines`;
  `design/repo-layout.md` to `apps`. Documents get a system from the code paths they mention. The `margin` column
  shows many close calls (margin under 0.2) that Plumb nonetheless shows as fact.
- **Supersedes / same as (4 of 15 wrong, 9 unsure).** `CLAUDE.md` is marked "superseded" by `design/APP_DESIGN.md`
  because a design doc contains a sentence about "superseded" ADRs, and a handoff is "superseded" by a sentence about
  a button label ("Replaced by"). Handoffs are "the same topic" as one another because they share a template.
- **Document authority.** Mostly fine; one wrong (`CLAUDE.md` labelled superseded, the same cause). Many handoffs are
  labelled `current` although they are working notes.
- **Links to code and files (13% wrong).** Where the target is unique it is right; ambiguous names are honestly left
  open. Wrong: a gitignored build file or a log named in prose reported as "missing"; `NSWorkspace.open` matched to
  an unrelated JSON field named `open`; `IntelligenceWords.waiting` to a JSON `waiting`.
- **Last changed, decision/idea to document.** Right in the sample (one last change is a merge commit).

### What this suggests for the order of work (ac-03, ac-06)

1. Systems and everything that hangs on them: summary, source of truth, and the system of a decision or idea. The
   shared cause is that a document's system comes from mentions, not location, and that a folder name counts as a
   system. Fix the summary rule first (it is the visible symptom), then do not offer a folder as a system for a
   decision or idea.
2. Document kind, then supersedes / same as (needs a rule that a replaced-by sentence must name the document).
3. Symbol matches (a name found anywhere in a JSON schema).
4. Authority labels, last changed: leave alone.

### Not covered

- Claims to code and code files to systems: the index has no rows for them yet (no L2 alignment pass, and files are
  not stored as system members), so there is nothing to audit. If they are added, the audit lists them without change.
- Decision status (all 578 read "unknown") is not an attribution, but is worth a look.
- `last_changed` was judged from the commit subject only, not by re-running git.
