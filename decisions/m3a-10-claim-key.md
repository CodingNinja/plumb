# m3a-10: claim key masking, normalisation and sentence rules

## Context
APP_DESIGN §9.1.1 says claim_key = sha256(doc_uid + masked normalised text), with numbers, hex and identifiers masked, so "10 Hz" to "20 Hz" keeps the key and changes value_signature. The spec does not list the steps.

## Decision
Key: lower-case hex sha256 of `docUID.String()` followed directly by the masked text (the uid has a fixed shape, so no separator is needed).

Masking and normalisation of one sentence, in order:
1. Replace the masked kinds of checkable token: number_unit (the number only, the unit stays), hex (`0x..` or 7-40 hex characters with a digit and a letter), version, identifier. Placeholders `<num>`, `<hex>`, `<id>`; a version becomes `<num>`.
2. Replace every other number outside the tokens by `<num>`. Paths, endpoints, config keys, flags and commands stay as written.
3. Typographic quotes become straight quotes.
4. Lower-case; runs of white space become one space.
5. Trim trailing `. ! ? ; :` and spaces.

value_signature: the masked pieces in order, joined by U+001F.

Examples:
- "The sensor samples at 10 Hz." and "... 20 Hz." both give `the sensor samples at <num> hz`, one key, signatures `10` and `20`.
- "Call `parseDoc` with 3 retries (max 0x1F)." gives `call <id> with <num> retries (max <hex>)`, signature `parseDoc\x1f3\x1f0x1F`.
- "Pinned to 1.2.3 in `go.mod`." gives `pinned to <num> in go.mod`, signature `1.2.3`.

Sentences: a break is `. ! ?` (plus closing quote or bracket) followed by white space and a character that is not a lower-case letter; `e.g. i.e. vs cf approx mr mrs dr fig` do not end a sentence. A sentence of 300 characters (runes) or more is split after each `;` followed by white space. Headings are not sentences: they yield no claims and do not count in hedge density. Hedge density = sentences with any hedge cue (including a "?") over all sentences of non-heading blocks.

Assertion: closing "?" gives speculative, any other cue hedged, else asserted; assertion_source is always lexicon. The speculation section is a flag on the candidate (Options.SpeculationSections, `IsSpeculationHeading`), not a rating; M5 decides.

Labels: lexicon words in upper case, with forms bracket, parenthesis, table_cell (cell holds only the label, optionally in brackets), bold_lead_in (a span of text exactly the label, or label plus colon, whose source is 4 bytes longer than its text, at a sentence start), sentence_start (followed by `:`, em or en dash, or `)`), else stray. `READ-only` and `UNKNOWNS` are not matches.

## Why
Masking identifiers is what the spec asks for; it means two sentences that differ only in an identifier share a key inside one document, and only value_signature tells them apart. Consumers must not assume claim_key is unique per document. Keeping paths, endpoints, config keys, flags and commands in the key limits that collision to the identifier, number and hex cases the spec names.

## Revisit if
Key collisions inside a document turn out to hurt the M5 matching; then add the section ordinal or the first masked identifier to the key input (a change in this one function, plus a re-key migration).
