package history

import (
	"encoding/json/v2"
	"errors"
	"fmt"

	"plumb.app/backend/internal/core/repo"
)

// Entry is one commit as `commits` and `commit_files` need it (§9.2). Merge commits carry the diff against their
// first parent (`--diff-merges=first-parent`) in every pass, so a commit has the same Files whichever pass reports it.
type Entry struct {
	Commit repo.Commit
	Files  []repo.FileChange
}

// ErrMalformedRecord means git printed a record that does not fit the documented -z layout.
var ErrMalformedRecord = errors.New("history: malformed git output")

func malformed(command, format string, args ...any) error {
	return fmt.Errorf("%w: %s: %s", ErrMalformedRecord, command, fmt.Sprintf(format, args...))
}

// TrailersJSON renders commits.trailers: sorted-key JSON, "" when there are no kept trailers.
func TrailersJSON(trailers map[string][]string) string {
	if len(trailers) == 0 {
		return ""
	}
	data, err := json.Marshal(trailers, json.Deterministic(true))
	if err != nil {
		return "" // a map of string slices always encodes
	}
	return string(data)
}
