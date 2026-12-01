// Package linkres is the pure link-resolution engine (APP_DESIGN §10.5): given
// one parsed link and an [Oracle] over the snapshot tree it returns the
// link_resolutions row (status, target, candidates, renamed-to).
//
// It resolves against the snapshot TREE, never the disk, so a sparse checkout
// or a dataless file is ok_not_checked_out and not a false missing_file. It
// never fetches (external links are external_unchecked), reads no clock, store
// or git, and its output is deterministic: candidate lists are sorted and
// de-duplicated. TargetPath is the target as written, already cleaned
// (percent-decoded, query and fragment cut off, "./" and "../" collapsed): a
// root-relative one starts with "/", any other is relative to the directory
// of FromDocPath, and Resolve joins it with that directory. A stored content
// is path-independent; its path in the snapshot is the resolver's input
// (decisions/m3b-27-path-independent-content.md).
package linkres
