# lead-152: decision checks: suggested watches are on by themselves (PO 2026-11-27)

PO answer: suggested watches switch on automatically. Every decision gets checked from day one, so cards read
"Still holds" or "Something it depends on changed" instead of "Not checked yet". Each watch says "Suggested by
Plumb", and a person can switch it off.

Shape (lead):
- Suggestions are derived at index time with tripwires.Suggest, from each decision's rejected and deferred options.
  They are an L2 output, not written into the human ledger.
- Effective watches = (suggested, minus the ones a person switched off) plus the ones a person added or switched on.
  The ledger records only human overrides, so it stays human-owned.
- The tripwires engine checks the effective set. Hits become decision.tripwire_hit@1, as today.
- Documents only, for now: code imports aren't indexed yet (same gap as systems.graph).
Tasks: dw-01 (backend), then dw-02 (decision page and cards).
