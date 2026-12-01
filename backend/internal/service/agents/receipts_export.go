package agents

import (
	"context"
	"time"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// receiptsPerRepo bounds one read: Today shows recent sessions only, and the op's own cap is 100.
const receiptsPerRepo = 100

// Receipts is the session receipts of one repository, newest first, as agents.sessions would answer them. A
// runtime that keeps no sessions (a test fake) has none. Other services (Today) read receipts through this, so
// the receipt is built in one place.
func Receipts(ctx context.Context, rt kit.Runtime, repoID string) ([]gen.AgentSessionReceipt, error) {
	src, ok := kit.As[sessionSource](rt)
	if !ok {
		return nil, nil
	}
	res, err := src.AgentSessions(ctx, &gen.AgentsSessionsParams{RepoID: repoID, Limit: receiptsPerRepo})
	if err != nil {
		return nil, err
	}
	return res.Sessions, nil
}

// Finished reports whether a receipt is of a session that has ended, and when.
func Finished(rc *gen.AgentSessionReceipt) (time.Time, bool) {
	if rc.Live || rc.EndedAt.IsZero() {
		return time.Time{}, false
	}
	return rc.EndedAt, true
}
