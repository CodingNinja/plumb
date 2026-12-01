// Package claims turns the prose blocks of a parsed document into claim
// candidates and finds the epistemic labels the document uses (APP_DESIGN
// §10.9, extractor rule:checkable-sentence@1).
//
// Input is []doc.TextBlock. For each non-heading block the package
//
//   - splits the text into sentences (a sentence of 300 characters or more is
//     split again at semicolons);
//   - finds the checkable tokens of each sentence (identifier, path,
//     number_unit, hex, endpoint, config_key, version, flag, command); a
//     sentence with none is not a claim, and neither is a definition in a table
//     cell: a description with no verb and no code span ("Schemes for carrying
//     messages longer than 8 bytes across several frames", see definition.go);
//   - masks numbers, hex values, versions and identifiers to get the masked
//     normalised text (the claim_key input) and the value signature (what was
//     masked), see decisions/m3a-10-claim-key.md;
//   - reads the assertion strength from the hedge lexicon and a closing "?";
//   - keeps the quote prefix and suffix (up to 32 characters of the block text
//     on each side) and the source range;
//
// and it scans every block for epistemic labels (READ, INFERRED, ...) with the
// form each one takes. Which labels a repository adopts, and what an adopted
// label does to the assertion, is decided later (M5); here the assertion
// source is always lexicon and a speculation section is only a flag.
//
// English only: the lexicons are English (APP_DESIGN §10.17). The package is
// pure: no I/O, no clock, no randomness.
package claims
