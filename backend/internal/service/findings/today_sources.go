package findings

import (
	"context"
	"fmt"
	"slices"
	"sync"

	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/service/kit"
)

// TodaySource supplies extra Today items for one repository beside the attention queue. A source returns entries
// in the same shape as the attention queue; they are appended after the attention items in the order the sources
// were registered by name.
type TodaySource func(ctx context.Context, rt kit.Runtime, repoID repo.RepoID) ([]entry, error)

// todaySources is the registry of Today sources, keyed by name. Sources register at startup, before any queue is
// read; the lock keeps a late registration safe.
var (
	todaySourcesMu sync.RWMutex
	todaySources   = map[string]TodaySource{}
)

// RegisterTodaySource adds a Today source under name. It panics on an empty name, a nil source or a name already
// registered, since those are programming errors found at startup.
func RegisterTodaySource(name string, src TodaySource) {
	if name == "" || src == nil {
		panic("findings: RegisterTodaySource needs a name and a source")
	}
	todaySourcesMu.Lock()
	defer todaySourcesMu.Unlock()
	if _, dup := todaySources[name]; dup {
		panic(fmt.Sprintf("findings: Today source %q registered twice", name))
	}
	todaySources[name] = src
}

// todaySourceList returns the registered sources in name order, so the queue order is stable.
func todaySourceList() []TodaySource {
	todaySourcesMu.RLock()
	defer todaySourcesMu.RUnlock()
	names := make([]string, 0, len(todaySources))
	for n := range todaySources {
		names = append(names, n)
	}
	slices.Sort(names)
	out := make([]TodaySource, 0, len(names))
	for _, n := range names {
		out = append(out, todaySources[n])
	}
	return out
}

// extraEntries is what every registered source adds to a repository's Today queue.
func extraEntries(ctx context.Context, rt kit.Runtime, r repo.RepoID) ([]entry, error) {
	var out []entry
	for _, src := range todaySourceList() {
		es, err := src(ctx, rt, r)
		if err != nil {
			return nil, err
		}
		out = append(out, es...)
	}
	return out, nil
}
