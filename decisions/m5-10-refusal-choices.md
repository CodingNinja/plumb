# m5-10: refusal basis, premise and lookup choices

Context: APP_DESIGN §10.18 fixes the cue order; details were open.

Decision:
- Lexicons are data in engines/refusal/basis.go. Policy needs a policy cue and no project subject (project|repo|CLAUDE|AGENTS) anywhere in the text. Directive needs a guidance subject (guidelines, instructions, rules, CLAUDE.md, AGENTS.md, project policy/convention, contributing) and a negative modal. The 16 refusals-profile texts were checked by hand against the labels.
- Premise clause: starts at "your X is" for `but your \w+ is`, after the cue otherwise; ends at sentence end, "so", "therefore" or a dash. First clause that splits with claims.SPO (Agent perspective) wins; none splits => premise "unparsed" (no guess, no AI before M9).
- Weakest link: the Stated claims share their subject by construction, so refusal.WeakestLink feeds claimrules.Escalation with the normalised split as text and the object as the one token (otherwise plain "S12X" has no checkable token, see m5-07 Gotchas). Origins are hedged/speculative or proxy-labelled (INFERRED, PROXY, ASSUMED, GUESSED); an older asserted claim in another document is an asserted origin, so the newer claim is not the weakest link.
- query.Analyse looks up claims by pattern key and by normalised subject (exact, not token overlap: the store has no token index), drops claims whose content is not the default snapshot's, and caps lists (50 stated, 10 contradicting). Contradicting = OWNER-STATED claims with the same subject and another object. A proposed fix is a refutation to be recorded by a human, only when no active refutation matched.
- Human verifications are not read (the claim state judged flag stands in).
Revisit if: subject token overlap is wanted (needs an index) or the testing pass shows the weakest link misses the premiseRefusal fixture.
