package pipeline

// UnreadHeads lists the worktrees the last snapshots sync left as they were because their HEAD commit is newer than
// the history the index has read ("path@commit", sorted; empty when none). A git-metadata job reads it
// (decisions/pf-08-unread-head-commit.md).
func (p *Pipeline) UnreadHeads() []string {
	p.cmu.Lock()
	st := p.st
	p.cmu.Unlock()
	if st == nil || st.snaps == nil {
		return nil
	}
	return st.snaps.UnreadHeads()
}
