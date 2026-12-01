// Package refs is the pure references engine (APP_DESIGN §10.5, rule links@1, layer L1): given the resolved links
// and mentions of the documents of one snapshot it returns the doc -> doc, doc -> file and doc -> symbol edges the
// graph holds, each with a tier and one evidence row, and it computes the shared root set R that orphans, islands
// and authority start from.
//
// It never reads the store, git or the clock; the adapter in indexer/derive (eng_refs.go) builds the inputs. The
// tier rules are in decisions/m4-16-tiers.md. Output is sorted, so the same input always gives the same edges.
package refs
