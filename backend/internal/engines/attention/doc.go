// Package attention is the pure attention engine (APP_DESIGN §10.12, layer L2): it turns the open, unsuppressed
// findings, the new or significantly changed documents and the re-attachment ties of one snapshot into the Today
// queue's candidates (attention_items).
//
// It never reads the store, git or the clock: the adapter in indexer/derive (eng_attention.go) passes the findings
// with their suppression flag, the documents with their authority and change measures, the ties, the ledger snapshot
// and the injected as_of. Triage state is the one place companion rows count, so findings are judged through
// ledgerview.Snapshot.EffectiveState (the newer of the human and the companion row; agent rows never). The attention
// budget, quiet start and the remaining sources (session receipts, proposals, déjà vu, Refutation re-derived,
// Confirm-from-iPhone) are M5's. Decisions: decisions/m4-30-engine-attention.md.
package attention
