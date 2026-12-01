# fp-26a: No two commands on one screen share a shortcut: fix the Shift-Cmd-L and Cmd-1..3 clashes and add a registry test
Next step: task-submit
Status: in progress

## Done
Reader Previous/Next Pin moved to Option-Command-Up/Down (Decide Later keeps Shift-Command-L); per-screen chord-clash test added; Cmd-1..3 yield decision recorded in decisions/fp-26a-shortcuts.md.

## Not done
(must be empty to submit: finish it, or get the PM to descope it)

## Follow-ups
(ideas outside this ticket: the PM turns the good ones into tickets)

## Gotchas (for whoever touches this next)
Proposal chords are hard-listed in the test (they are bound outside the registry); update it if ProposalCommands changes.

## Needs (files outside my scope, questions)

## How to verify
swift test --filter CommandRegistry in packages/PlumbShell.

## Progress log
- 2026-11-28T08:26Z started
- 2026-11-28T08:29Z Reader pin chords moved to Option-Command-arrows; per-screen clash test; decision
- 2026-11-28T08:35Z Fix canUndo in test helper broken by fp-c1
- 2026-11-28T08:36Z work done; submit blocked on master test build (ProposalReviewModelTests canUndo, fix held by t-15)
- 2026-11-28T08:58Z Copy for AI yields to Copy Patch in clash test
