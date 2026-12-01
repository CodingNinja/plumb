# b2-03: plain-language copy for the 17 M5 finding rules

## Context
17 M5 rules had a title and a fix prompt but no summary, so their card body was the title plus a code word
("... (claim state drifted)"). `copy_test.go` skipped them through `needsCopy`.

## Decision
- Every one of the 17 now has a `SummaryTemplate` (where + why, a line break, the done line) in its engine's `rules.go`,
  rendered into `Explanation.Summary` by the engine (it used to be built from the title). Rows are in
  `design/copy/finding-cards.md` ("Per rule"); the "Rules that need copy" section is gone and `needsCopy` is empty.
- Titles now lead with the document's own file name (`{doc_name}`), as the standard says, instead of the repository path
  or a rule noun ("Instruction refers to missing X" became "CLAUDE.md points agents to a file that no longer exists: X").
  New shared helpers `engine.DocName` / `engine.DocNames` (two names, or both full paths when the file names are equal).
- Plain-word values are computed next to the engine's data: claim state text, "uncertain / a guess", the kind of
  agent-directed text, how a tripwire matched, "no longer exists / has changed" for an assumption.
- Fix prompts are untouched (they are for the agent and keep exact positions), apart from still receiving the same values.
- Two tests followed the new text: instrules drift ("3 of its lines no longer match") and divergence (title has the file
  name, summary has the path).
- Tripwire hit copy says "rejected or deferred", as its old title did: that is what a tripwire is (the decision record's
  turned-down option). The card keeps severity info.

## Headline "Mostly in plumb."
Already gone from the shipped code by lead-83: `today.go` `headline()` sends "N things need your judgment." and
`Today.xcstrings` (`today.headline.mostly_in_plumb`) reads "%lld thing needs your judgment." / "%lld things need your
judgment." Only the wire template id `mostly_in_plumb` (never shown), old design notes and plans still say it. So the
PO's screenshot is from an older build, and no change was made here.
Proposal, not done (not a strings-only decision): with thousands of items "4213 things need your judgment" is true but
reads as a nag and has no digit grouping. Plain options: (a) group digits (a formatter change, Swift); (b) say "Many things
need your judgment. Start with the most urgent." above a threshold (say 100), which also matches the attention budget (the
list the person sees first is the urgent few). I recommend (b); it is a product choice for the lead.

## Revisit if
A new M5 rule is added: it must have a summary from its first commit (the test enforces it; `needsCopy` is empty).
