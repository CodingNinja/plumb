// Package impact is the pure impact engine (APP_DESIGN §10.11, rule impact.simulate@1): a max-heap propagation over
// reverse edges from seed nodes, ranked, with edge paths and referencing lines, and a single-node removal/rename
// simulation over an in-memory overlay of the linkres oracle.
//
// The package reads nothing: the graph arrives as a Reverse function, document facts as a Docs function, and the
// simulation's links and oracle as values, all supplied by internal/indexer/query. It never takes min or max of a
// tier itself (engine.Weakest) and never writes.
package impact
