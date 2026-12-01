// Package claims serves what the M5 engines derive about a document's statements and its code: claims.get (a claim's
// evidence card), the claim pins of documents.overlays (a kit.OverlayProvider) and the documents.overlays op that
// merges every provider's pins, documents.implementation (the Thread: the source files and the subsystem a document
// describes), the claim tab counts of documents.get (a kit.DetailEnricher) and the systems, decisions and ideas
// counts of repos.summary (a kit.SummaryCounter), APP_DESIGN 4.5.9.
//
// Everything is read through the stores the engines write: the ClaimReader, SubsystemReader and DecisionReader that
// kit.As finds on the repository's index handle, the link resolutions of the snapshot, and the ledger snapshot
// (refutations, verifications) that kit.As finds on the runtime's ledger. Assertion strength, epistemic labels and
// evidence kinds travel as the strings the engines wrote (S53, S54). A claim with no stored state is shown as
// "ai_unchecked" (the wire name of "not checked yet": extracted deterministically, no state computed; no AI is
// involved), never as supported; a count no engine has produced stays in the
// not-computed form (decisions/mp-15-claims-adapter.md).
package claims
