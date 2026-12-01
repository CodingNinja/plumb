// Package lineage is the pure lineage engine (APP_DESIGN §10.2, §10.17): given
// the knowledge-file changes of a run of first-parent commits it pairs deleted
// and added documents into rename links and reports copies.
//
// It never reads git, the store or the clock. Commit times are int64 Unix
// seconds, content signals arrive through a [Signals] lookup, and the output
// is sorted so the same input always yields byte-identical output.
package lineage
