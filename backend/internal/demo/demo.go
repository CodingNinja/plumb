package demo

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"plumb.app/backend/internal/demo/host"
)

var (
	mu    sync.Mutex
	makes []func() host.Area
	names []string
)

// Register adds an area to every demo host this package builds. newArea is called once now, for the area's name,
// and once for every host built by New or Areas, so each host gets fresh state. It is called from init();
// registering two areas with the same name is a programming error and panics.
func Register(newArea func() host.Area) {
	name := newArea().Name()
	mu.Lock()
	defer mu.Unlock()
	if slices.Contains(names, name) {
		panic(fmt.Sprintf("demo: area %q registered twice", name))
	}
	names = append(names, name)
	makes = append(makes, newArea)
}

// Areas builds one fresh instance of every registered area, sorted by name.
func Areas() []host.Area {
	mu.Lock()
	fns := slices.Clone(makes)
	mu.Unlock()
	out := make([]host.Area, len(fns))
	for i, f := range fns {
		out[i] = f()
	}
	slices.SortFunc(out, func(a, b host.Area) int { return strings.Compare(a.Name(), b.Name()) })
	return out
}

// New builds a demo host with a fresh instance of every registered area.
func New(cfg *host.Config) (*host.Host, error) { return host.New(cfg, Areas()...) }
