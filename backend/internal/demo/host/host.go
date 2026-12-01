// Package host is the demo host: what plumbd -mode demo serves instead of the store, the watcher and the indexer
// (AM1 §12 S25). It holds the loaded demo world and the services every demo area uses: an offset clock, an event
// bus, a judgment log with undo, index metadata, and the wrappers that every area handler runs through (trace
// logging, latency and fault injection, idempotent writes). Areas (the reader, the shell) register their handlers
// and topic sources with a Registry; the session binds them through session.Config (Ops, Topics), so the handlers
// stay transport-free (S16).
//
// The demo data comes only from the committed fixtures (fixtures-demo, BUILD_PROMPT rule 8).
package host

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"time"

	"plumb.app/backend/internal/core/clock"
	"plumb.app/backend/internal/demo/world"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// Feature is the session.welcome feature a demo session announces, and BuildSuffix ends its server.build.
const (
	Feature     = "demo"
	BuildSuffix = "+demo"
)

// DefaultEventInterval is the demo timer's default period (plumbd -demo-events).
const DefaultEventInterval = 2 * time.Second

// Area is one part of the demo (for example the reader or the shell). Register binds its handlers and topic
// sources; it is called once, by New, on an instance made for that host: an Area value is never shared between
// hosts (demo.Register takes a constructor), so its fields are per-host state.
type Area interface {
	Name() string
	Register(r *Registry) error
}

// Animator is an Area that moves on the demo timer: Host.Run calls Step every event interval, in area name order,
// with n counting from 1. Step publishes on the bus; it must not block for long.
type Animator interface {
	Step(ctx context.Context, n int64)
}

// Config is what a host is built from.
type Config struct {
	World *world.World
	// Clock is the real clock the demo clock advances with; nil means clock.System.
	Clock clock.Clock
	// Start is the demo clock's start; zero means the world's as_of. Live ignores it: the demo clock is Clock.
	Start time.Time
	Live  bool
	// Events is the demo timer's period; 0 turns it off (fully static data, for snapshot tests).
	Events time.Duration
	// Latency delays every area handler (plumbd -demo-latency).
	Latency time.Duration
	// Fail answers the listed methods with an application error of that plumb_code (plumbd -demo-fail).
	Fail   map[string]gen.PlumbCode
	Logger *slog.Logger
}

// Host is one running demo: shared by every session of the daemon.
type Host struct {
	cfg       Config
	clock     clock.Clock
	bus       *Bus
	judgments *Judgments
	meta      *metaState
	idem      *idempotency
	areas     []Area
	ops       map[string]gen.Handler[*gen.Principal]
	topics    map[gen.Topic]session.TopicSource
	owner     map[string]string // method or topic -> area name
	findings  FindingsSource    // set by the area that serves findings; nil when no such area is registered
}

// OpenFinding is one open finding as the Findings list counts it: where it is and how serious it is.
type OpenFinding struct {
	Path     string // the subject's path
	Severity string
}

// FindingsSource is the demo's findings as the findings list serves them: the findings a person still has to judge
// (confirmed or suspected, of every severity), with the checks they turned off in Settings left out. The Systems
// counts read it, so Systems and Findings agree, as they do in the real service.
type FindingsSource interface {
	OpenFindings(repoID string) []OpenFinding
}

// SetFindingsSource is called by the area that serves findings, from Register.
func (h *Host) SetFindingsSource(s FindingsSource) { h.findings = s }

// FindingsSource is the demo's findings, nil when no area serves them.
func (h *Host) FindingsSource() FindingsSource { return h.findings }

// New builds a host and registers areas (sorted by name, so the order of init() calls does not matter).
func New(cfg *Config, areas ...Area) (*Host, error) {
	if cfg.World == nil {
		return nil, errors.New("demo host: no world")
	}
	c := *cfg
	if c.Clock == nil {
		c.Clock = clock.System{}
	}
	if c.Logger == nil {
		c.Logger = slog.New(slog.DiscardHandler)
	}
	for _, method := range slices.Sorted(maps.Keys(c.Fail)) {
		if _, ok := gen.LookupOp(method); !ok {
			return nil, fmt.Errorf("demo host: -demo-fail names %q, which is not a catalogue method", method)
		}
		if !c.Fail[method].Known() {
			return nil, fmt.Errorf("demo host: -demo-fail %s=%s: unknown plumb_code", method, c.Fail[method])
		}
	}
	h := &Host{
		cfg:    c,
		ops:    map[string]gen.Handler[*gen.Principal]{},
		topics: map[gen.Topic]session.TopicSource{},
		owner:  map[string]string{},
	}
	if c.Live {
		h.clock = c.Clock
	} else {
		start := c.Start
		if start.IsZero() {
			start = c.World.Manifest.AsOf
		}
		h.clock = NewOffsetClock(c.Clock, start)
	}
	h.bus = newBus()
	h.judgments = newJudgments(h.clock)
	h.meta = newMetaState(c.World)
	h.idem = newIdempotency(h.clock)
	sorted := slices.Clone(areas)
	slices.SortFunc(sorted, func(a, b Area) int { return strings.Compare(a.Name(), b.Name()) })
	var errs []error
	for i, a := range sorted {
		if i > 0 && sorted[i-1].Name() == a.Name() {
			errs = append(errs, fmt.Errorf("demo host: two areas named %q", a.Name()))
			continue
		}
		r := &Registry{host: h, area: a.Name()}
		if err := a.Register(r); err != nil {
			errs = append(errs, fmt.Errorf("demo area %s: %w", a.Name(), err))
		}
		errs = append(errs, r.errs...)
	}
	for _, method := range slices.Sorted(maps.Keys(c.Fail)) {
		if h.owner[method] == "" {
			errs = append(errs, fmt.Errorf("demo host: -demo-fail names %s, which no demo area serves", method))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, err
	}
	h.areas = sorted
	return h, nil
}

// World is the loaded demo world. It is read-only: areas keep their changes in their own state.
func (h *Host) World() *world.World { return h.cfg.World }

// Clock is the demo clock: it starts at -demo-clock (default the world's as_of) and advances in real time.
func (h *Host) Clock() clock.Clock { return h.clock }

// Bus fans demo events out to subscriptions.
func (h *Host) Bus() *Bus { return h.bus }

// Judgments is the demo judgment log with undo.
func (h *Host) Judgments() *Judgments { return h.judgments }

// EventInterval is the demo timer's period; 0 means off (Run does nothing and areas publish only on writes).
func (h *Host) EventInterval() time.Duration { return h.cfg.Events }

// Logger is the host's logger.
func (h *Host) Logger() *slog.Logger { return h.cfg.Logger }

// Areas lists the registered area names in order.
func (h *Host) Areas() []string {
	names := make([]string, len(h.areas))
	for i, a := range h.areas {
		names[i] = a.Name()
	}
	return names
}

// Ops returns the wrapped handlers of every area (method -> handler), for session.Config.Ops.
func (h *Host) Ops() map[string]gen.Handler[*gen.Principal] { return maps.Clone(h.ops) }

// Topics returns every area's topic sources, for session.Config.Topics.
func (h *Host) Topics() map[gen.Topic]session.TopicSource { return maps.Clone(h.topics) }

// SessionConfig returns base with the demo clock, the demo's op set, topic sources and feature applied, and server.build ending
// with +demo.
func (h *Host) SessionConfig(base *session.Config) session.Config {
	c := *base
	c.Clock = h.clock
	c.Ops = h.Ops()
	c.Topics = h.Topics()
	c.Features = append(slices.Clone(base.Features), Feature)
	c.Server.Build += BuildSuffix
	return c
}

// Run drives the demo timer until ctx is done: every EventInterval it calls Step on each Animator area. With the
// timer off it returns at once.
func (h *Host) Run(ctx context.Context) {
	if h.cfg.Events <= 0 {
		return
	}
	t := time.NewTicker(h.cfg.Events)
	defer t.Stop()
	for n := int64(1); ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, a := range h.areas {
			if an, ok := a.(Animator); ok {
				an.Step(ctx, n)
			}
		}
	}
}

// Registry is how an area binds its handlers and topics.
type Registry struct {
	host *Host
	area string
	errs []error
}

// Host is the host the area runs in.
func (r *Registry) Host() *Host { return r.host }

// Handle binds method (a catalogue op) to handler, behind the host's wrappers.
func (r *Registry) Handle(method string, handler gen.Handler[*gen.Principal]) {
	spec, ok := gen.LookupOp(method)
	switch {
	case !ok:
		r.errs = append(r.errs, fmt.Errorf("demo area %s: %q is not a catalogue method", r.area, method))
	case spec.Direction != gen.DirectionClient || spec.Notification || method == gen.MethodSessionHello:
		r.errs = append(r.errs, fmt.Errorf("demo area %s: %q is not a client request", r.area, method))
	case handler == nil:
		r.errs = append(r.errs, fmt.Errorf("demo area %s: nil handler for %s", r.area, method))
	case r.host.owner[method] != "":
		r.errs = append(r.errs, fmt.Errorf("demo area %s: %s is already bound by area %s", r.area, method, r.host.owner[method]))
	default:
		r.host.owner[method] = r.area
		r.host.ops[method] = r.host.wrap(&spec, handler)
	}
}

// HandleAll binds every method of ops (for example what gen.BindReader returns), in method order.
func (r *Registry) HandleAll(ops map[string]gen.Handler[*gen.Principal]) {
	for _, method := range slices.Sorted(maps.Keys(ops)) {
		r.Handle(method, ops[method])
	}
}

// Topic serves topic with src.
func (r *Registry) Topic(topic gen.Topic, src session.TopicSource) {
	key := "topic:" + string(topic)
	switch {
	case !topic.Known():
		r.errs = append(r.errs, fmt.Errorf("demo area %s: %q is not a catalogue topic", r.area, topic))
	case src == nil:
		r.errs = append(r.errs, fmt.Errorf("demo area %s: nil source for topic %s", r.area, topic))
	case r.host.owner[key] != "":
		r.errs = append(r.errs, fmt.Errorf("demo area %s: topic %s is already served by area %s", r.area, topic, r.host.owner[key]))
	default:
		r.host.owner[key] = r.area
		r.host.topics[topic] = src
	}
}
