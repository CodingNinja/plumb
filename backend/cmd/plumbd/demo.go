package main

import (
	"encoding/json/v2"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"plumb.app/backend/internal/demo"
	"plumb.app/backend/internal/demo/host"
	"plumb.app/backend/internal/demo/world"
)

// demoOptions are the -demo-* flags; each defaults to its PLUMB_DEMO_* environment variable (S32: environment <
// flags). They are read only in demo mode.
type demoOptions struct {
	data    string
	clock   string
	events  string
	latency string
	fail    string
}

// demoFlags maps each flag to its environment variable.
var demoFlags = []struct{ flag, env, usage string }{
	{"demo-data", "PLUMB_DEMO_DATA", "demo mode: the demo world directory (fixtures-demo), required; opened read-only"},
	{"demo-clock", "PLUMB_DEMO_CLOCK", "demo mode: the demo clock's start, RFC 3339, or live (default the world's as_of)"},
	{"demo-events", "PLUMB_DEMO_EVENTS", "demo mode: the demo timer's period, or off for fully static data (default 2s)"},
	{"demo-latency", "PLUMB_DEMO_LATENCY", "demo mode: delay every demo answer by this duration (default none)"},
	{"demo-fail", "PLUMB_DEMO_FAIL", "demo mode: answer methods with an error, method=plumb_code[,…]"},
}

func (o *demoOptions) define(flags *flag.FlagSet) {
	targets := []*string{&o.data, &o.clock, &o.events, &o.latency, &o.fail}
	for i, f := range demoFlags {
		flags.StringVar(targets[i], f.flag, os.Getenv(f.env), f.usage+" ($"+f.env+")")
	}
}

// demoFlagsSet lists the -demo-* flags given on the command line, in flag order.
func demoFlagsSet(flags *flag.FlagSet) []string {
	var set []string
	flags.Visit(func(f *flag.Flag) {
		if strings.HasPrefix(f.Name, "demo-") {
			set = append(set, f.Name)
		}
	})
	return set
}

// config reads the demo flags into a host config (World is filled in by openDemo).
func (o *demoOptions) config() (host.Config, error) {
	var cfg host.Config
	if o.data == "" {
		return cfg, errors.New("-mode demo needs -demo-data <dir> (or $PLUMB_DEMO_DATA)")
	}
	switch c := strings.TrimSpace(o.clock); c {
	case "":
	case "live":
		cfg.Live = true
	default:
		t, err := time.Parse(time.RFC3339, c)
		if err != nil {
			return cfg, fmt.Errorf("-demo-clock %q: want RFC 3339 or live", o.clock)
		}
		cfg.Start = t.UTC()
	}
	switch e := strings.TrimSpace(o.events); e {
	case "":
		cfg.Events = host.DefaultEventInterval
	case "off":
	default:
		d, err := time.ParseDuration(e)
		if err != nil || d <= 0 {
			return cfg, fmt.Errorf("-demo-events %q: want a positive duration or off", o.events)
		}
		cfg.Events = d
	}
	if l := strings.TrimSpace(o.latency); l != "" {
		d, err := time.ParseDuration(l)
		if err != nil || d < 0 {
			return cfg, fmt.Errorf("-demo-latency %q: want a duration", o.latency)
		}
		cfg.Latency = d
	}
	fail, err := host.ParseFail(o.fail)
	if err != nil {
		return cfg, err
	}
	cfg.Fail = fail
	return cfg, nil
}

// openDemo opens dir read-only through os.Root, refuses it unless manifest.json says kind plumb-demo, loads the
// world and builds the host with every registered area. The root stays open for the daemon's lifetime (the world
// reads document sources from it).
func openDemo(cfg *host.Config, dir string) (*host.Host, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	data, err := root.ReadFile(world.ManifestFile)
	if err != nil {
		return nil, errors.Join(fmt.Errorf("%s is not a demo world: %w", dir, err), root.Close())
	}
	var m struct {
		Kind string `json:"kind"`
	}
	if err := json.Unmarshal(data, &m); err != nil || m.Kind != world.ManifestKind {
		return nil, errors.Join(fmt.Errorf("%s is not a demo world: manifest.json kind %q, want %q", dir, m.Kind, world.ManifestKind), root.Close())
	}
	w, err := world.Load(root)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	cfg.World = w
	h, err := demo.New(cfg)
	if err != nil {
		return nil, errors.Join(err, root.Close())
	}
	return h, nil
}

// startAttrs are the start log's attributes: the mode and data directory, and in demo mode the world, clock and
// timer.
func startAttrs(mode, dataDir string, o *demoOptions, h *host.Host) []any {
	attrs := []any{slog.String("mode", mode), slog.String("data", dataDir)}
	if h == nil {
		return attrs
	}
	events := "off"
	if d := h.EventInterval(); d > 0 {
		events = d.String()
	}
	return append(attrs,
		slog.String("demo_data", o.data),
		slog.Time("demo_clock", h.Clock().Now()),
		slog.String("demo_events", events),
		slog.Any("demo_areas", h.Areas()),
	)
}
