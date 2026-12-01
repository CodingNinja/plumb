package watch

// fseventsEvent translates one FSEvents callback entry. Flag bits pass through (ours share FSEvents' values); unknown
// bits are dropped. On a rename the inode is the pairing key, as §10.1 asks.
func fseventsEvent(path string, flags uint32, id, inode uint64) Event {
	f := Flags(flags) & knownFlags &^ ReplayUnavailable
	e := Event{Path: path, Flags: f, ID: id, FileID: inode}
	if f.Any(ItemRenamed) && inode != 0 {
		e.RenameKey = inode
	}
	return e
}

// replayable reports whether a stored Resume can replay on volumes now: every root's volume UUID must be known and
// unchanged, and the stored id must be real.
func replayable(since *Resume, volumes []string) bool {
	if since == nil || since.EventID == 0 || len(since.Volumes) != len(volumes) {
		return false
	}
	for i, v := range volumes {
		if v == "" || since.Volumes[i] != v {
			return false
		}
	}
	return true
}
