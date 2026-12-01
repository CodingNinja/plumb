package kit

import (
	"cmp"
	"errors"
	"fmt"
	"maps"
	"slices"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// Catalogue is the set of contributions one service runs with (S51): built once from a list, refusing duplicate
// keys (the same method, topic or provider id twice) and contributions that do not name a pack and version (S52).
// It binds every Op behind the wrappers and every Topic to its source.
type Catalogue struct {
	rt     Runtime
	items  []Contribution // sorted by key
	ops    map[string]gen.Handler[*gen.Principal]
	limits map[string]Limits
	topics map[gen.Topic]session.TopicSource
	idem   *idempotency
}

// NewCatalogue builds a catalogue for rt from contribs. It reports every problem at once.
func NewCatalogue(rt Runtime, contribs ...Contribution) (*Catalogue, error) {
	if rt == nil {
		return nil, errors.New("service catalogue: no runtime")
	}
	c := &Catalogue{
		rt:     rt,
		ops:    map[string]gen.Handler[*gen.Principal]{},
		limits: map[string]Limits{},
		topics: map[gen.Topic]session.TopicSource{},
		idem:   newIdempotency(rt.Clock()),
	}
	var errs []error
	seen := map[Key]Origin{}
	for _, item := range contribs {
		if item == nil {
			errs = append(errs, errors.New("service catalogue: nil contribution"))
			continue
		}
		key, origin := item.Key(), item.Origin()
		if origin.Pack == "" || origin.Version == "" {
			errs = append(errs, fmt.Errorf("service catalogue: %s does not name its pack and version", key))
			continue
		}
		if v, ok := item.(Validator); ok {
			if err := v.Validate(); err != nil {
				errs = append(errs, fmt.Errorf("service catalogue (pack %s): %w", origin.Pack, err))
				continue
			}
		}
		if prev, dup := seen[key]; dup {
			errs = append(errs, fmt.Errorf("service catalogue: %s contributed twice (packs %s and %s)", key, prev.Pack, origin.Pack))
			continue
		}
		seen[key] = origin
		c.items = append(c.items, item)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	slices.SortFunc(c.items, func(a, b Contribution) int {
		ka, kb := a.Key(), b.Key()
		return cmp.Or(cmp.Compare(ka.Kind, kb.Kind), cmp.Compare(ka.ID, kb.ID))
	})
	for _, op := range All[Op](c) {
		spec, _ := gen.LookupOp(op.Method) // Validate checked it
		lim := op.Limits.normalize()
		c.limits[op.Method] = lim
		c.ops[op.Method] = c.wrap(&spec, op.Handler, lim)
	}
	for _, t := range All[Topic](c) {
		src := t.Source(rt)
		if src == nil {
			errs = append(errs, fmt.Errorf("service catalogue: topic %s: Source returned nil", t.Topic))
			continue
		}
		c.topics[t.Topic] = src
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	for _, item := range c.items {
		if b, ok := item.(Binder); ok {
			b.Bind(c)
		}
	}
	return c, nil
}

// All returns the contributions of c that are a T, in key order: how an area finds its providers (for example
// All[DetailEnricher](cat)). It is empty when none is registered.
func All[T any](c *Catalogue) []T {
	var out []T
	for _, item := range c.items {
		if t, ok := item.(T); ok {
			out = append(out, t)
		}
	}
	return out
}

// Contributions lists every contribution in key order.
func (c *Catalogue) Contributions() []Contribution { return slices.Clone(c.items) }

// Runtime is the runtime the catalogue was built for.
func (c *Catalogue) Runtime() Runtime { return c.rt }

// Ops returns the wrapped handler of every bound op (method -> handler), for session.Config.Ops.
func (c *Catalogue) Ops() map[string]gen.Handler[*gen.Principal] { return maps.Clone(c.ops) }

// Topics returns the source of every served topic, for session.Config.Topics.
func (c *Catalogue) Topics() map[gen.Topic]session.TopicSource { return maps.Clone(c.topics) }

// Limits returns the normalized limits of a bound op.
func (c *Catalogue) Limits(method string) (Limits, bool) {
	l, ok := c.limits[method]
	return l, ok
}
