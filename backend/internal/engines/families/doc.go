// Package families is the pure version-family and same-topic engine (APP_DESIGN §10.5, layer L1). A version family
// is a set of documents of one directory whose file names have the same stem once the version markers (new, old,
// final, latest, updated, revised, draft, wip, copy, backup, v2, (2), 20260101, 2026-01-01) are dropped; the
// winner of a family is the document with the most inbound document links, then the most recent content change
// (§10.7). Two documents are the same topic when their outbound reference sets have a Jaccard of at least 0.6, their
// heading terms a cosine of at least 0.5 and their intents one intent family.
//
// It never reads the store, git or the clock; the adapter in indexer/derive (eng_families.go) builds the inputs and
// writes the DUPLICATES edges. Output is sorted, so the same input always gives the same result. Decisions:
// decisions/m4-20-families.md.
package families
