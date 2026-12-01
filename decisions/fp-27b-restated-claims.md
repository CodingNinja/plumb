# fp-27b: a restated refuted claim stays refuted (invariant 17)

## Matching rule (unchanged, now pinned by a test)

A claim matches a human refutation when its normalised split (claims.SPO, then claims.Norm) gives the same
pattern_key (`pattern_key` match), or the same subject_key with an object token Jaccard of at least 0.6
(`subject_object` match). A code span is not a different value: Norm trims backticks from a word's edges and keeps
the word verbatim as an identifier, so "Our binnacle is `S12X`." splits to `our binnacle` / `is` / `S12X`, exactly
as the refutation "our binnacle is S12X" does. The agent side reads "your" as "our", so "Your binnacle is `S12X`."
matches as well. `internal/engines/refutation/codespan_test.go` pins all of this.

Not matched, on purpose: "The binnacle is `S12X`." Norm keeps determiners ("our binnacle" != "the binnacle",
decisions/m5-07-norm-spo.md, step 7 of claims.Norm). That is a contract of engines/claims (outside this ticket's
scope) and changing it changes every stored pattern_key. The ticket's example used "The binnacle"; the invariant
fixture and test use "Our binnacle", which matches. A looser subject rule is a follow-up for the architect.

## The actual defect: a second snapshot wiped the first snapshot's matches

The matcher already found the code-span claim (refutation.match@1 produced 1 match on the default branch). The row
then disappeared: claim rows are content-addressed per (content, doc) and shared by every snapshot holding that pair.
The cold pass of the worktree snapshot re-ran the L1 claims engine on the same pair; ReplaceDocClaims deletes and
re-inserts the rows under new ids, and `claim_refutations.claim_id ... ON DELETE CASCADE` dropped the default
branch's row (the same applies to claim_states and claim_evidence).

Rule: the claims engine does not rewrite a (content, doc) pair whose stored rows are exactly the rows it would write
(`storedClaimsEqual` in `internal/indexer/derive/eng_claims.go`; compared after dropping the read-filled doc,
content and ordinal and the nil/empty slice difference, sorted by start byte and claim key). A pair with a full
page of rows (store.MaxLimit or more) is always rewritten, as before. When the rows do change (new adopted epistemic
labels, say), other snapshots' L2 rows on that pair are still lost until their next L2 pass: unchanged behaviour,
noted as a follow-up.

## Second defect found (not fixed here: blocked)

The stored capsule is built from the findings of the previous L2 pass: the capsules engine opens its own finding
reader on the index DB (query.OpenCapsuleReaders), while this pass's findings sit in the runner's stage until the
pass ends (stage.go, decisions/b2-46-settled.md). So the stored capsule lacks the refuted_restated "Known issues"
line that get_context shows, and invariant 17's "get_context capsule == stored capsule" check fails. Fix (3 lines in
eng_capsule.go): `if env.Findings != nil { readers.Findings = env.Findings }` after OpenCapsuleReaders.
