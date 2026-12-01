# fp-27c: one claim_key and pattern_key formula, premise sentences are claims

Context: the small-profile M5 eval skipped provenance.refuted_restated@1, provenance.certainty_escalation@1 and
provenance.claim_lost_evidence@1, and TestM5PremiseRefusal skipped (audit B2/B6, backend 2.12/3.6/3.8). The backend and
the fixture generator (tools/entropy) disagreed on two keys, and "Our binnacle is S12X" was not a claim.

## Keys: the backend is right, the generator follows it

- claim_key (§9.1.1, §10.9): `sha256(doc_uid + masked_normalised_text)`, the masked text written by
  markdown/claims.maskSentence (`<num>`, `<hex>`, `<id>`, lower case, no closing full stop). The generator hashed the
  masked text alone with `<number>`. GoldenClaims now computes `sha256(docID + "the gateway samples can id <hex> at <num> hz")`
  (`ClaimValues.claimKey(docID:)`); m5-09's doc-independent conflict key is unaffected.
- pattern_key (§9.1.1, §10.19): Norm keeps identifiers verbatim, so the object is `S12X`, not `s12x`. GoldenPremise
  and GoldenTests now use `S12X`.
- Fixtures are generated, not committed: after this lands, run `make fixtures` in the main checkout.

## Premise sentences are claims

- markdown/claims: a part, model or chip code in prose (upper-case letters and digits, starts with a letter, at least
  one digit, at least 3 characters: S12X, MC9S12XEP100, ARM64) is an identifier token (§10.9 "code identifier"),
  masked as `<id>`. Q3, NOTE and lower-case s12x are not.
- claims.spo@1: a sentence with several copula clauses is split at the first clause whose object holds an identifier
  ("…nearest relative of the owner's binnacle, so our binnacle is S12X by proxy" -> our binnacle / is / S12X), else at
  the first clause, as before. Hedge qualifiers that open or close the object ("probably", "by proxy") are dropped,
  like the hedging adverbs before the verb: the hedge is the assertion strength, not the statement.
- Claim intents gain `session_notes` (OWNER_NOTES.md is classified session notes; an OWNER-STATED note is the
  strongest evidence a refusal can cite, and investigations, also Working notes, were already in). Meeting notes stay
  out.

## Certainty escalation (spec deviations, for PO approval)

1. **Subject test.** §10.9 pairs claims that share a checkable token and have a masked-text Jaccard of at least 0.6.
   fp-27c adds: or they make the same statement (one pattern_key). "Our binnacle is S12X, so the uxdbwabr loader
   applies" and "[INFERRED] Our binnacle is S12X, resting on that nearest relative alone" are the same statement at a
   Jaccard of 0.27.
2. **Later document authority.** §10.9 says the later document has authority Current or better. CAPTURE_SUMMARY.md is
   labelled Working notes (SUMMARY file name, Findings heading), and an asserted fact in a summary or notes file is
   exactly what readers and agents copy (the premiseRefusal story). The later document may now be Source of truth,
   Current or Working notes; Proposal, Historical, Superseded and unknown stay out. The refusal weakest link reuses
   the same test, so it now finds CAPTURE_SUMMARY.md:8.

3. **Authority labels were never read.** The derive runner wraps env.Scores (countingScores), which hid
   AuthorityLabelOf, so eng_claimrules saw "" for every document and certainty_escalation could not fire in a real
   index at all. It now falls back to the index store's Scores (records/index.NewScores) for the labels.

The planted finding is scored by path: the escalation fires on CAPTURE_SUMMARY.md line 8 (the same statement as the
inventory and FOCUS hedges), not line 7. Line 7, "Our helm is S12X (uxdbwabr).", relates to the inventory hedges at
lines 47/49 only through the plain words uxdbwabr/UXDBWAB and "helm ~ binnacle": that is a semantic link, an AI
hypothesis (§11), not something a deterministic token rule can find without flagging ordinary words.

Asked the architect (#105, #109); no one was on call, so these are the defaults, recorded here.

## Refusal: owner-stated contradiction by subject word

§10.18 refusal.premise@1 matches "overlapping subject tokens". The query matched an exact subject_norm, so the owner's
"the binnacle's MCU is unknown and not S12X" (subject "the binnacle MCU") never contradicted "our binnacle is S12X".
query.ownerStatedAbout looks up OWNER-STATED claims whose subject holds a non-determiner word of the premise subject
(records/index.Claims.ClaimsLabelledBySubjectWord, a scan like ClaimsBySubject, concrete on the index store, not on
store.ClaimReader; at most 4 words x 10 rows), and splitClaims counts an owner-stated claim as contradicting when the
subjects share such a word.

Revisit if: part codes make noisy claims in real repositories (tune rePartCode: length, a stop list), or the PO
prefers the 10.9 authority gate (then the premiseRefusal fixture needs CAPTURE_SUMMARY.md classified Current).
