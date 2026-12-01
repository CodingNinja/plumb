package reposource

import (
	"context"
	"iter"

	"plumb.app/backend/internal/git/history"
)

// Outline streams the commits that touched a knowledge file, newest first, with one path-limited git process over
// all history (indexing-limits.md 7). It reads only; it never writes a commit-graph.
func (s *local) Outline(ctx context.Context) iter.Seq2[history.Entry, error] {
	return func(yield func(history.Entry, error) bool) {
		if err := s.check(); err != nil {
			yield(history.Entry{}, err)
			return
		}
		for e, err := range s.walker.Outline(ctx, history.KnowledgePathspecs) {
			if !yield(e, err) || err != nil {
				return
			}
		}
	}
}
