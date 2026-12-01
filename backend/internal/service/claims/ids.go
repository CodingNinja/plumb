package claims

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/ids"
	"plumb.app/backend/internal/protocol/gen"
)

// idSep joins the parts of a claim id: repository id (a UUID), document uid, content oid, the claim key and the claim's
// ordinal among the claims of that key (a sentence written twice has one key and two ordinals). None of them holds a
// ".", so claims.get needs no scope with such an id.
const idSep = "."

func makeID(repoID string, d core.DocUID, content core.ContentOID, key string, ordinal int) string {
	return strings.Join([]string{repoID, d.String(), content.String(), key, strconv.Itoa(ordinal)}, idSep)
}

// claimID is a parsed claim id.
type claimID struct {
	repo    string
	doc     core.DocUID
	content core.ContentOID
	key     string
	ordinal int
}

// parseID parses an opaque claim id; a malformed one is invalid_params under claim_id.
func parseID(id string) (claimID, error) {
	bad := func(err error) (claimID, error) {
		return claimID{}, fmt.Errorf("%w: claim_id: %q is not an id of this service: %w", gen.ErrInvalidParams, id, err)
	}
	parts := strings.Split(id, idSep)
	if len(parts) != 5 {
		return bad(fmt.Errorf("want 5 parts, have %d", len(parts)))
	}
	var c claimID
	var err error
	if _, err = ids.Parse(parts[0]); err != nil {
		return bad(err)
	}
	c.repo = parts[0]
	if c.doc, err = core.ParseDocUID(parts[1]); err != nil {
		return bad(err)
	}
	if c.content, err = core.ParseContentOID(parts[2]); err != nil {
		return bad(err)
	}
	if c.key = parts[3]; c.key == "" {
		return bad(errors.New("empty claim key"))
	}
	if c.ordinal, err = strconv.Atoi(parts[4]); err != nil || c.ordinal < 0 {
		return bad(fmt.Errorf("ordinal %q", parts[4]))
	}
	return c, nil
}
