package findings

import (
	"fmt"
	"strings"

	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/gen"
)

// idSep joins the repository id and the engine's key in the opaque ids of findings and Today items: a repository id
// is a UUID, so the first separator ends it. The ops of findings and Today need no scope with such an id.
const idSep = "."

func makeID(repoID, key string) string { return repoID + idSep + key }

// splitID parses an opaque finding or item id; a malformed one is invalid_params under field.
func splitID(field, id string) (repoID, key string, err error) {
	repoID, key, ok := strings.Cut(id, idSep)
	if !ok || key == "" {
		return "", "", fmt.Errorf("%w: %s: %q is not an id of this service", gen.ErrInvalidParams, field, id)
	}
	if _, err := ids.Parse(repoID); err != nil {
		return "", "", fmt.Errorf("%w: %s: %w", gen.ErrInvalidParams, field, err)
	}
	return repoID, key, nil
}
