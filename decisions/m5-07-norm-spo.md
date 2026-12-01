# m5-07: the shared normaliser, the SPO split and the keys

## Context
§10.9 says the masked claim text is split into subject / predicate / object; §10.19 says normalisation keeps identifiers verbatim, strips articles, keeps our/the, and maps your -> our in agent-authored text. The card says SPO(maskedText). Refutation (m5-08) and refusal (m5-10) import the result, so it is a contract.

## Decision
- `claims.SPO(text, perspective)` splits the claim's text as written (claims.text), not the masked claim_key text. The masked text has the values replaced by placeholders and is lower-cased, so "our binnacle is S12X" and "our binnacle is S08" would share a pattern_key and a refutation of one would match the other; §10.19 also keeps identifiers verbatim.
- Copulas: is based on, is, are (stored as "is"), was, =, runs, uses, targets; first one outside backticks wins, longest at a tie. Leading epistemic labels ([INFERRED], (READ), **READ**, OWNER-STATED:) and parenthetical asides are dropped; the subject starts after the last clause break (, ; : dash) before the verb, leading discourse words (but, and, so, ...) and trailing adverbs (probably, likely, also, ...) are dropped; the object ends at the first , ; dash or " so / therefore / because / which / but ".
- `claims.Norm(text, perspective)`: steps documented on the function (compatibility folding, straight quotes, edge punctuation trimmed, possessive 's dropped, Agent perspective your->our / yours->ours / you're->we're, identifiers verbatim, a/an dropped, our/the/this kept, plural rules, single spaces).
- NFKC is a hand-written subset (full-width ASCII, compatibility spaces, ligatures, super/subscript digits, ellipsis, non-breaking hyphens): golang.org/x/text is only an indirect dependency and M5 adds none (go mod tidy -diff is in lint-backend).
- `PatternKey(s, p, o)` = sha256 hex of s 0x1F p 0x1F o over already-normalised parts ("" when one is empty); `SubjectKey(s)` = sha256 hex of the normalised subject.
- Vectors (tests): our binnacle|is|S12X = b4e7fd1c...; the uxdbwabr image|is|the nearest relative of our binnacle = 647d71e7....

## Why
Refutations are about values; matching must not conflate subjects (our helm != our binnacle != the uxdbwabr image) and a refusal's "your binnacle" must meet the docs' "our binnacle".

## Revisit if
golang.org/x/text becomes a direct dependency (use norm.NFKC), or the eval shows missed premise matches (extend the clause rules; bump claims engine and consumers' versions).
