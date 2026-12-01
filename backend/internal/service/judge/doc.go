// Package judge serves the human judgment writes: documents.annotate, refutations.record and judgments.undo
// (APP_DESIGN §10.19, §15.3 #10). Each writes through the store.JudgmentStore reached from the runtime's ledger
// with kit.As, answers a JudgmentResult carrying the judgment id, and then pokes the repository's L2 refresh hook
// so engine output catches up.
//
// Only a human changes truth (never-break rules 5 and 10), checked three times: the dispatcher refuses a principal
// that is not a user for these x-human-only ops, each handler checks it again, and the store refuses a judged row
// from a non-human actor. Every write needs _meta.idempotency_key (the kit wrapper replays the first result).
package judge
