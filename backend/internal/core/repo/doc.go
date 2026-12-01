// Package repo holds the values a repository is described by (§9.2 repositories, §10.1, §10.2) and Source, the
// repository access seam (AM1 §12 S27). The indexer and every later engine read a repository only through a Source;
// no engine or adapter opens a path. v1's implementation runs the git CLI over a local worktree; a hosted one could
// read a forge's API without any caller changing.
package repo
