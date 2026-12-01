// Package islands is the pure islands engine (APP_DESIGN §10.5): union-find over the documents (and, when M5
// provides them, the subsystems) on direct and structural edges only. An island is a component with at least two
// documents, no root document and no documented subsystem; islands are ranked by document count times recency and
// labelled by the most frequent heading terms of their members. The package reads nothing: the adapter in
// indexer/derive (eng_islands.go) hands it plain values and stores what it returns.
package islands
