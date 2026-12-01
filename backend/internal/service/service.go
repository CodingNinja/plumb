package service

import (
	"maps"
	"slices"
	"sync"

	"plumb.app/backend/internal/protocol/dispatch"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/service/kit"
)

var (
	mu    sync.Mutex
	makes []func() kit.Contribution
)

// Register adds contribution constructors to every catalogue Build makes. It is called from init() in the
// register_<area>.go files; each constructor is called once per Build, so every catalogue gets fresh values.
// A nil constructor is a programming error and panics; duplicates are refused by Build.
func Register(newContribs ...func() kit.Contribution) {
	for _, f := range newContribs {
		if f == nil {
			panic("service: nil contribution constructor")
		}
	}
	mu.Lock()
	defer mu.Unlock()
	makes = append(makes, newContribs...)
}

// Build makes the catalogue of every registered contribution for rt.
func Build(rt kit.Runtime) (*kit.Catalogue, error) {
	mu.Lock()
	fns := slices.Clone(makes)
	mu.Unlock()
	return build(rt, fns)
}

func build(rt kit.Runtime, fns []func() kit.Contribution) (*kit.Catalogue, error) {
	contribs := make([]kit.Contribution, len(fns))
	for i, f := range fns {
		contribs[i] = f()
	}
	return kit.NewCatalogue(rt, contribs...)
}

// SessionConfig returns base with the catalogue's ops and topics added: welcome ops[] then lists exactly the base
// ops and the catalogue's, and every other catalogue method stays method-not-found. A catalogue op or topic
// replaces a base one of the same name.
func SessionConfig(base *session.Config, cat *kit.Catalogue) session.Config {
	c := *base
	c.Ops = maps.Clone(base.Ops)
	if c.Ops == nil {
		c.Ops = cat.Ops()
	} else {
		maps.Copy(c.Ops, cat.Ops())
	}
	c.Topics = maps.Clone(base.Topics)
	if c.Topics == nil {
		c.Topics = cat.Topics()
	} else {
		maps.Copy(c.Topics, cat.Topics())
	}
	if c.Access == nil {
		if a, ok := kit.As[dispatch.AccessSource](cat.Runtime()); ok {
			c.Access = a
		}
	}
	return c
}
