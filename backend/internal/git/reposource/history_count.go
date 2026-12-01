package reposource

import "context"

// CountCommits counts the commits reachable from any branch, remote branch or tag with one git process
// (indexing-limits.md 4.1: the history window is decided once, from the commit count).
func (s *local) CountCommits(ctx context.Context) (int, error) {
	if err := s.check(); err != nil {
		return 0, err
	}
	return s.walker.CountCommits(ctx)
}
