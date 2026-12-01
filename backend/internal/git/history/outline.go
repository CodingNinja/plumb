package history

import (
	"context"
	"iter"
)

// KnowledgePathspecs are the git pathspecs of the files Plumb reads as knowledge (the markdown, MDX and Mermaid
// adapters' extensions, any case, at any depth), for the outline pass.
var KnowledgePathspecs = []string{
	":(glob,icase)**/*.md", ":(glob,icase)**/*.markdown", ":(glob,icase)**/*.mdx",
	":(glob,icase)**/*.mmd", ":(glob,icase)**/*.mermaid",
}

// Outline yields every commit, newest first, that added, changed, renamed or deleted a file matching pathspecs,
// over all branches, remote branches and tags: one path-limited `git log` (indexing-limits.md 7). The raw diff is
// limited to those paths, so each entry's Files holds only knowledge files. Git uses the repository's changed-path
// Bloom filters when its commit-graph has them; Plumb never writes a commit-graph. Stopping the iteration stops git.
func (w *Walker) Outline(ctx context.Context, pathspecs []string) iter.Seq2[Entry, error] {
	args := append(w.logArgs(), "--branches", "--remotes", "--tags", "--")
	return w.commits(ctx, append(args, pathspecs...))
}
