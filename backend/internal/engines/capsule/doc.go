// Package capsule is the pure memory-capsule engine (APP_DESIGN §10.16): Build turns plain Inputs and a token budget
// into a Capsule (Markdown, JSON, token estimate, input hash) with a greedy priority packer. It reads no clock, git,
// ledger or store: dates arrive as preformatted strings, so the same Inputs always give the same bytes.
//
// Rules the package keeps: the output never exceeds the budget (a size limit, hard); Known non-facts keep at least
// three lines (or all of them when fewer exist); hedges are kept verbatim and doc prose appears only inside
// quotation marks; paths and identifiers in structural positions (header, source of truth, do not trust, entry
// points, instruction files) go through the sanitiser and dropped items are counted; truncated sections end with
// "... N more (get_context section=<name>)".
package capsule
