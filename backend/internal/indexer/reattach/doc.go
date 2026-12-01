// Package reattach is the indexer's L2 re-attachment pass (APP_DESIGN §9.1.2, §8.6): it snapshots the ledger's
// anchors and aliases, finds the anchored document ids that are neither in the index nor aliased, builds the
// reattach@1 engine's input from the index (live documents of the default snapshot, their contents and
// revisions), and writes the aliases the engine found in one ledger unit. The index is never written (no
// transaction writes two files, §9.1 line 3044). It also offers CaptureAnchors, the helper judgment writers call
// whenever they write a ledger row for a document. Decisions: decisions/m3b-13-reattach-pass.md.
package reattach
