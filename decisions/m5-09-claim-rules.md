# m5-09: claim rules, subject match and conflict grouping

Context: §10.9 says "same claim_key" for value conflicts, but §9 builds claim_key from the doc uid; the claimValues seed
uses a doc-independent key (sha256 of the masked claim).

Decision: conflicts group by the stored claim_key AND by an own subject key (claim text with number_unit/version tokens
masked, other checkable tokens kept; needs one subject token), different docs, different value_signature, docs not
historical/superseded. Each claim of a conflict gets its own finding (both ways), up to 5 peers as evidence.
Escalation subject match: >= 1 shared checkable token (equal ignoring case, or one a prefix of the other from 6
characters) and masked-word Jaccard >= 0.6 (constants in rules.go); origin hedged/speculative in another doc created
no later than the later claim's doc; later asserted, doc authority label current or better, claim state neither
supported nor verified, no human verification. Lost evidence: state drifted or contradicted; high when a human judged
verification covers the claim (claim key or whole doc), else medium. Candidate pairs are found through a token-prefix
bucket index capped at 200 claims per bucket (nothing quadratic).

Why: follows the card; the buckets keep it linear in claims.

Revisit if: the certaintyEscalation fixture pair (Our helm is S12X (uxdbwabr). against the two inventory hedges) does not
match: the 0.6 Jaccard on masked text is strict for short sentences with different nouns; tune MinJaccard or the mask in
the testing pass.
