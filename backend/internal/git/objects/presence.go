package objects

import (
	"context"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
)

// PresenceSet is the set of object ids stored locally (loose, packed or through alternates).
type PresenceSet struct {
	ids map[core.ContentOID]struct{}
}

// Has reports whether oid is stored locally.
func (p *PresenceSet) Has(oid core.ContentOID) bool {
	_, ok := p.ids[oid]
	return ok
}

// Len is the number of local objects.
func (p *PresenceSet) Len() int { return len(p.ids) }

// BuildPresenceSet lists the local objects with
// `cat-file --batch-check=%(objectname) --batch-all-objects --unordered`. That lists the object database only, so
// it never contacts a promisor remote. Ids are interned by core.ContentOID (unique handles): one string per id.
func BuildPresenceSet(ctx context.Context, target Target) (*PresenceSet, error) {
	inv := target.invocation("cat-file", "--batch-check=%(objectname)", "--batch-all-objects", "--unordered")
	set := &PresenceSet{ids: make(map[core.ContentOID]struct{})}
	for record, err := range target.Runner.Records(ctx, inv, '\n') {
		if err != nil {
			return nil, err
		}
		oid, err := core.ParseContentOID(string(record))
		if err != nil {
			return nil, malformed("presence line", record)
		}
		set.ids[oid] = struct{}{}
	}
	return set, nil
}

// GateRequired reports whether blob reads must be presence-gated: in a partial clone, and whenever the lazy-fetch
// guard is presence-only and the repository has a promisor remote (§10.2, decisions/m2-go-08-presence-gate.md).
func GateRequired(facts *repo.Facts, guardPresenceOnly bool) bool {
	return facts.PartialClone || (guardPresenceOnly && len(facts.PromisorRemotes) > 0)
}
