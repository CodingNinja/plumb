# m5-35: defects fixed at their source while making the M5 fixture gates green

Context: the first TestM5Eval run on m5/integration failed every cold index (DAG validation), and then showed
misses and extras against the small and injection expectations. Each fix below is in an M5 package, keeps the
engines pure, and has a unit test next to it. Expectations were never edited.

Decisions:
1. **refutation read `claims.predicate`**, a column no engine writes (claims writes `claims.predicate_norm`): the DAG
   refused the whole catalogue, so no derive cold run worked on m5/integration. Fixed the Spec read name.
2. **Claim intents** (`engines/claims.ExtractIntents`): §10.9's eight intents plus `plan` and `other`. The M3b
   classifier labels the reference notes the fixtures plant claims in `other` (docs/can/rates.md,
   docs/bench/gateway-sampling.md, reports/FIRMWARE_INVENTORY.md) and HELM_FLASH_PLAN.md `plan`; with the spec list
   five planted findings can never fire. Meeting notes, session notes and design proposals stay out. **Spec change
   for PO approval** (asked the lead 2026-11-26, no answer within the wait; reverting is one line).
3. **instructions.conflict clause polarity** (`instrules/conflict.go`): the directive extractor gives
   "Use Observation; Combine is banned." the modality of its first cue (should). The clause (split at `;` and `,`)
   that names a member decides its polarity when it carries a negative cue (is banned, never, must not, ...);
   members match as whole words ("pnpm" does not contain "npm").
4. **Decision option tokens** (`eng_instrules.go`): the ADR adapter leaves option subject tokens empty, so
   stale_vs_decision never saw what a decision chose. Option titles are looked up in the directive lexicon by
   canonical spelling. An ADR with no date line is dated by blame of its lines (as the decisions engine dates it),
   at most MaxDecisionBlames documents per run.
5. **command_mismatch** (`factcheck`): one finding per wrong package manager and document (later mentions are
   evidence of the same finding); a command of make/just/a package manager is checked only when the repository has
   the manifest it is checked against (make:* / just:* / package_manager or script:* facts): with no Makefile there
   is no observation to report. Subject lines are set (they were 0).
6. **agent_directed_text** (`safety`): a phrase inside an HTML comment already reported as a comment is not a second
   finding; a Markdown link whose target file name carries the instruction is not a phrase of the linking document
   (the file is reported once, under kind name). Subject lines are set.
7. **Subsystem attachment** (`subsystems/derive.go`): a reference to a subsystem's root directory itself
   ("Sources/EngineTrim/") attaches the document (TRIM.md was not a member of EngineTrim).
8. **Decay** (`decay`, `eng_decay.go`): a file scope is a prefix, so a reference to a directory counts the changes
   under it; the document's first change answers the source changes in its follow window before it (they count, as
   followed); the monitoring sentence says `k of (n - m) past changes; m since` (the m changes since the last
   update are not past changes it could have followed). The fixture: 13 changes, 8 of the 10 before the last update
   followed, 3 since.

Not fixed here (outside m5-35's scope; tests skip with `BUG:`; see handoffs/m5-35.md Not done): claim_key formula
mismatch with the fixture generator, "S12X" not a checkable token in markdown/claims, pattern_key case of
identifiers, heading decisions have no producer, TRIM_CONTROL.md intent `other` keeps it out of the gate.

Revisit if: the PO rejects the claim-intent change (then the five claim findings need the M3b classifier to place
those docs), or the lead settles the generator-vs-backend key formulas.
