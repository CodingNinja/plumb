// Package docid is the pure document identity engine (APP_DESIGN §9.1.1, §9.2, §10.2).
//
// Build walks the default branch's first-parent chain oldest to newest and decides, for every knowledge-file
// change, which document it belongs to: d_ ids are born where a document's lineage root is first added on that
// chain (a parentless commit, or the shallow boundary, adds every path it holds), renames and lineage links keep
// the id, and a re-add at a deleted path is a restore when its blob is one the doc had. Then it lays every
// non-default snapshot over the default tip: paths that keep a default identity keep its id, committed paths that
// have none get b_ ids from the branch's first own commit, and uncommitted new paths get p_ ids from first_seen.
// The rules, with the reasons, are in decisions/m3b-04-doc-identity.md.
package docid
