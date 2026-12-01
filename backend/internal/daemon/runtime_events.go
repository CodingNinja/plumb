package daemon

import (
	"context"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
)

// listenerBuffer is how many events a listener may fall behind before it is dropped (and reports Lost).
const listenerBuffer = 64

type topicKey struct {
	topic gen.Topic
	key   string
}

// events is the in-process kit.Events: publishing never blocks; a listener that falls behind loses its channel.
type events struct {
	mu        sync.Mutex
	closed    bool
	listeners map[topicKey]map[*listener]struct{}
}

func newEvents() *events {
	return &events{listeners: map[topicKey]map[*listener]struct{}{}}
}

// Publish delivers ev to every listener of its topic and key without blocking.
func (e *events) Publish(_ context.Context, ev kit.Event) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return
	}
	k := topicKey{ev.Topic, ev.Key}
	for l := range e.listeners[k] { //plumblint:ignore maprange each listener gets the events in publish order; the order across listeners is not observable
		select {
		case l.ch <- ev:
		default:
			l.lost = true
			e.dropLocked(k, l)
		}
	}
}

// Listen starts listening to topic events with key.
func (e *events) Listen(topic gen.Topic, key string) kit.Listener {
	l := &listener{e: e, k: topicKey{topic, key}, ch: make(chan kit.Event, listenerBuffer)}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		close(l.ch)
		l.done = true
		return l
	}
	set := e.listeners[l.k]
	if set == nil {
		set = map[*listener]struct{}{}
		e.listeners[l.k] = set
	}
	set[l] = struct{}{}
	return l
}

// dropLocked removes l and closes its channel; the caller holds e.mu.
func (e *events) dropLocked(k topicKey, l *listener) {
	if l.done {
		return
	}
	l.done = true
	close(l.ch)
	delete(e.listeners[k], l)
	if len(e.listeners[k]) == 0 {
		delete(e.listeners, k)
	}
}

// close ends every listener.
func (e *events) close() {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.closed = true
	for k, set := range e.listeners {
		for l := range set {
			e.dropLocked(k, l)
		}
	}
}

type listener struct {
	e    *events
	k    topicKey
	ch   chan kit.Event
	lost bool // guarded by e.mu
	done bool // guarded by e.mu
}

func (l *listener) C() <-chan kit.Event { return l.ch }

func (l *listener) Lost() bool {
	l.e.mu.Lock()
	defer l.e.mu.Unlock()
	return l.lost
}

func (l *listener) Close() {
	l.e.mu.Lock()
	defer l.e.mu.Unlock()
	l.e.dropLocked(l.k, l)
}
