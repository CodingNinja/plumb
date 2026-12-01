// Package core holds Plumb's value types: document, content and path identities shared by every other package
// (AM1 §4.3). It has no dependencies outside the standard library and no I/O.
//
// Subpackages hold the other shared contracts: clock (the injected clock, S14), ids (UUIDv7 ids, S8), actor (org,
// subject and actor values, §6.2), repo (repository values and the RepoSource seam, S27) and change (jobs, triggers
// and the ChangeSource seam, S28).
package core
