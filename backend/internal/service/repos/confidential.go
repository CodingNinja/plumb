package repos

import (
	"context"

	"plumb.app/backend/internal/service/kit"
)

// ConfidentialSetter is the runtime that can mark a repository confidential (the daemon). A runtime without it
// answers unavailable when a client asks to change the flag.
type ConfidentialSetter interface {
	// SetConfidential stores the flag and answers the repository with it. Confidential means the repository's
	// text never goes to an outside AI service, whatever the other settings say.
	SetConfidential(ctx context.Context, repoID string, confidential bool) (kit.Repo, error)
}

// confidentialParam reads the confidential member on its own, because the generated params type cannot tell
// "absent" (leave as it is) from false (allow outside AI again).
type confidentialParam struct {
	Confidential *bool `json:"confidential"`
}
