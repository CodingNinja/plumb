# m5-08: refutation matching choices

Context: APP_DESIGN section 10.19 leaves details open.

Decision:
- subject_object ignores the predicate (equal subject_key, object token Jaccard >= 0.6); pattern_key includes it. Refutation object tokens come from claims.Norm(object, Agent).
- Severity: medium; high only for source_of_truth documents. Agent instruction files stay medium here because the findings engine adds +1 (so they end high); an instruction file that is also source of truth stays medium here for the same reason (no double step).
- Only asserted claims are flagged; hedged and speculative claims still get claim_refutations rows (their marker shows refuted) but no finding.
- The fix prompt quotes the hedged origin (same subject_key, equal pattern_key or object Jaccard >= 0.6; smallest path wins) when one exists.
- The text matcher splits sentences also at ", but/and/so/yet/however" and dashes, because claims.SPO takes the first copula ("This image targets Y, but your binnacle is X" would otherwise read as image/targets/Y).
- query.RefutedMatches reads the human ledger view through recledger.NewSnapshots and uses the clock only to judge revocation.

Why: keeps engines pure, bounded (MaxMatchesPerClaim 5, 20 matches per text, 64 KB text), linear in claims.
Revisit if: paraphrase matches arrive (M9) or SPO learns multi-clause sentences.
