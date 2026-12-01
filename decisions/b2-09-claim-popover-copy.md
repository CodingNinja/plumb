# b2-09: claim popover copy, "not checked yet" and table pins

**Context.** PO screenshot of the claim popover on a real repo: "AI-extracted, not checked" next to "verified 981148e",
"No evidence found" before any claim state existed, the jargon "(Agents are told not to re-derive this)", and the pin
stack over a table row. Claims are extracted deterministically (m5-07); no AI exists until M9. mp-15 maps "no stored
claim state" to the wire status `ai_unchecked`.

**Decisions.**
1. The wire value `ai_unchecked` stays (protocol catalogue and generated types are outside this task; renaming it is a
   protocol change). It now means "not checked yet" everywhere a user sees it: Signals, Inspector, Accessibility and
   evidence strings all say "Not checked yet". The backend comments say so too. **Spec delta for the PO:** APP_DESIGN
   5.7.6 calls this state "AI-extracted unchecked" with a sparkle; the word changed, the sparkle glyph and the iris colour
   did not (a visual call, not made here). Rename the enum to `not_checked` when the protocol next changes.
2. "Not checked yet" and "checked, nothing supports it" are different facts. A claim with no stored state shows
   "Not checked yet. Plumb has not looked for evidence for this claim." where the evidence goes; `unsupported` keeps
   "No supporting evidence found".
3. A claim that is not checked yet shows no "verified <commit>" seal. The daemon (claims.get) no longer borrows a
   document-wide verification for it (only a verification of that very claim counts); the client also drops the seal for
   that state, so an older daemon cannot contradict the label. The "Never verified" line is hidden for it too.
4. The refute note is no longer printed beside the button (finding-cards rule 7/11: say it in the tooltip). Tooltip and
   VoiceOver hint: "Marks this claim as wrong. AI agents are told not to repeat it." The refute sheet text no longer says
   "ledger" (banned word) or "re-derive".
5. Pins of a block attachment (a table, a diagram) sit on the baseline of their line, which is the BOTTOM of the block,
   so the stack landed on the last row and "+n" under the table. They now align to the block's top, level with the first
   row (`GutterLayout.markerMidY`). Not measured in the running app (UI tests are on hold).

**Why.** Never label non-AI output as AI (b2-common). Separate states must read as separate states.

**Revisit if** the protocol gets a `not_checked` status; the pin offset (8pt padding + cap height) should be measured on
a real table once the app runs.
