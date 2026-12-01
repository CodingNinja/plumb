# Finding quality: rules nominate, a model judges, evidence decides

PO 2026-11-29: what Plumb produces is "fundamentally not working well". Audit of fish-mfd (468 findings, 9 on the Briefing), run with `plumb check`, compared by reading the evidence:

| What Plumb said | What is true | Rule (engine) |
|---|---|---|
| "links to / mentions a file that was deleted: docs/plans/marathon-log.md" (9 findings) | The file is on disk. It is kept out of git on purpose, and the indexer trusts tracked files only. Only mvp-scope.md is really missing. | integrity (broken link, deleted file) |
| "A and B give different values for the same fact" (16) | hotspot-rules.md and README.md describe the same shapes in different notation. They agree. | claimrules |
| "matches ios / access / mvp / png, which decision N rejected" (273 info) | Keyword hits. standalone.ts "matches ios" against "web app now, native iOS later". | tripwires |
| "always or never rule with no limits" (CLAUDE.md lines 17, 75, 108) | The rules are scoped ("When fetching real data: ... never print a credential"). | instrules |
| "isn't linked from anywhere" and "hard to find from the README" (309) | Handoff logs are not meant to be linked. | orphans |
| "out of date: a lot has changed" (architecture.md) | Edited yesterday; the finding names no wrong sentence. | freshness |

The decision list (titles, dates, statuses) was right: it reads each document's own words.

## The design

1. **Facts are checked, not guessed.** A file claim is checked against the disk, then git history. Untracked or ignored gets its own wording.
2. **Rules only nominate.** Each candidate carries the quoted passages, the surrounding text and the relevant diff.
3. **A model judges.** It answers real or not, why in plain words, both quotes, the fix, a severity. Only confirmed candidates reach the Briefing. Verdicts are cached by content hash. On-device model first; a stronger model only for "values disagree" and "out of date". "I'm not sure" is a valid verdict and is shown as such.
4. **Each document is typed once** (spec, decision, log, handoff, README) by the model; rules use the type (logs are not "orphans").
5. **"Out of date" names the sentences** that the changed code now contradicts.
6. **The Briefing ranks by judged consequence** and rolls duplicates into one finding ("marathon-log.md is mentioned in 9 places").
7. **Measured:** an answer key (model labels, person spot-checks) gives precision per rule; a plain "model reviews the repo" run gives recall. A rule under 90% precision does not reach users directly.

## Open product choices (PO)

- Repository text going to a hosted model: needs consent. Default until answered: on-device only, hosted off.
- Rules to change: users may mark a finding wrong (feeds the answer key); extends "users can turn off any check". Any "findings must be deterministic" rule must give way to "rules nominate, evidence decides".
