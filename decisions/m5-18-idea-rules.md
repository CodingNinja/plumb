# m5-18: idea rules

Context: the markdown adapter returns no ideas, so engines/ideas reads the document text itself (bytes from Env.Extractor, only when a heading or a completed plan's tasks can give ideas).

Decision:
- Headings (data in rules.go): Rejected / Not chosen / Out of scope give rejected; Open questions give open_question; Deferred / Later / Future work / Parking lot give deferred; Alternatives, Options considered, Ideas give proposed. An explicit word after the title ("Subscriptions: deferred.") overrides the heading; "chosen" items are decisions, not ideas.
- Key is `idea:<title slug>` (suffix -2, -3 on a clash in one document); MADR-only options are `idea:<decision slug>:<title slug>`; unchecked tasks `idea:task:<slug>`. The scenario's short keys (idea:hybrid) are labels in the expectations; the fixture check (m5-35) matches by title and line.
- Basis: inferred for section and task ideas, observed for MADR options; comment ideas keep the adapter's.
- Abandoned: status proposed, exploring, deferred or open_question, source's last change more than 90 days before the snapshot tip's commit time, and no other document links to the source. Unknown times switch the rule off (folder snapshots have no tip).
- Revisit conditions are regexes in rules.go (revisit/reconsider, wait for, blocked on, not until).

Why: deterministic, evidence from the text; no wall clock (tip time is an input).
Revisit if: the abandoned rule needs history beyond the last change (for example link age), or the markdown adapter starts returning ideas itself.
