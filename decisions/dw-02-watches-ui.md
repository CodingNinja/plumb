# dw-02: decision watches, page and cards (and two backend rules)

Builds on dw-01 (decisions/dw-01-watches.md) and lead-152. Status: built, compiles (go build, go vet, swift build
PlumbShell, xcodebuild Plumb). Not tested, not rendered (token limit mode).

## Backend rules
- **A. Fewer false alarms.** Tripwires engine version 2 to 3. A *suggested* watch does not count a hit in a document that
  talks about decisions: intent decision, design_proposal, plan, investigation or research; the source document of any
  decision (any status); or a path with an adr, decision, design, idea, proposal, rfc or rationale folder or file name
  (`derive.discussion`). It never did count the decision's own document. A person's own watches count everywhere.
  **Not done:** "only text added or changed after the decision was recorded". That needs per-document history at derive
  time (revisions plus a decision date, which many decisions lack); it is not cheap, so the document rule is the whole
  filter. `tripwires.Text.Discussion` / `Tripwire.Suggested` carry it into `Check`.
- **B. Today stays calm.** Each hit's evidence detail now has `"watch": "suggested"|"person"`. The attention input
  (`eng_attention.go findings`) skips `decision.tripwire_hit` findings whose detail says suggested, so they never become
  Today items. They still show on the decision (health line, page) and in Findings as info. Findings written before this
  have no `watch` and read as a person's until the engine reruns (version bump reruns it).

## Page ("Is it still true?", DecisionWatches.swift)
- One sentence on top (the lead's words), then a row per watch: its text, "Suggested by Plumb" / "Added by you" (tooltip
  says why), a switch (`decisions.setWatch`), and, when on, "Nothing found" or a "Found in N places" disclosure with the
  file, line and words around it (opens the file where the app can). Off says "Switched off".
- "Add your own…" is a field ("Tell me if … appears"), Return or Add; 2 to 200 characters; at 8 of the person's own it is
  disabled and says so. A decision with no watches says why (not agreed yet, or nothing to watch).
- After a switch or an add the row says "Checking…" (HealthPhrase.checking, with its tooltip) until the page reads the
  decision again after the next list reload (the index-idle event that follows the check), or a minute passes (one timer,
  no polling). Until then the row shows the new on/off state and no old hits. A failed change says what happened with Try
  Again, which repeats the same write (same idempotency key). VoiceOver gets an announcement on success.
- The old per-tripwire list (TripwireView) is gone: `watches` includes the person's ledger watches.
- Choices: switch (not a checkbox) by HIG for a setting that is live; no undo button on the row (judgments.undo is
  reachable through Edit > Undo only where that is wired; not added here); no menu-bar item for adding a watch.

## Cards
The health line on a "Still holds" card adds "· Watching N things" (plural, VoiceOver reads it too). With hits it still
says "Something it depends on changed". Help texts no longer say "tripwire" and say it does not read code yet.

## Revisit if
- The false-alarm rate is still high on a real index: add the "text added after the decision" rule, or restrict keyword
  watches to the decision's system.
- "Checking…" ends too early or late: the backend could return the pass generation so the page waits for exactly it.
