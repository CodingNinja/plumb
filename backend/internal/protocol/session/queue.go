package session

import (
	"context"
	"sync"
)

// sendQueue is a connection's bounded send queue (AM1 §5.5). Subscription events count against
// maxEvents and maxBytes, and an event that does not fit is refused so its subscription can be reset instead of
// buffering without bound. Responses are counted too: the session stops taking requests while max_inflight
// responses wait unsent (see unsent), so a client that does not read cannot grow the queue. Control notifications
// are few and only follow a request or an event drop.
type sendQueue struct {
	mu        sync.Mutex
	items     []queued
	events    int
	responses int // queued responses not yet popped by the writer
	bytes     int
	maxEvents int
	maxBytes  int
	closing   bool
	ready     chan struct{} // capacity 1: a wake-up for the writer
	drained   chan struct{} // capacity 1: signalled when the writer pops a response
}

type queued struct {
	data []byte
	sub  string // the subscription of an event; empty for everything else
	resp bool   // a response to a request
}

func newSendQueue(maxEvents, maxBytes int) *sendQueue {
	return &sendQueue{maxEvents: maxEvents, maxBytes: maxBytes, ready: make(chan struct{}, 1), drained: make(chan struct{}, 1)}
}

func (q *sendQueue) wake() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

// push queues a response or control frame. It reports false once the queue is closing.
func (q *sendQueue) push(data []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closing {
		return false
	}
	q.items = append(q.items, queued{data: data})
	q.wake()
	return true
}

// pushResponse queues a response and counts it as unsent until the writer pops it.
func (q *sendQueue) pushResponse(data []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closing {
		return false
	}
	q.items = append(q.items, queued{data: data, resp: true})
	q.responses++
	q.wake()
	return true
}

// unsent is the number of queued responses the writer has not taken yet.
func (q *sendQueue) unsent() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.responses
}

// pushEvent queues an event of sub. It reports false, and queues nothing, when the event would take the queue
// past its bounds or the queue is closing.
func (q *sendQueue) pushEvent(sub string, data []byte) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closing || q.events+1 > q.maxEvents || q.bytes+len(data) > q.maxBytes {
		return false
	}
	q.items = append(q.items, queued{data: data, sub: sub})
	q.events++
	q.bytes += len(data)
	q.wake()
	return true
}

// dropSub removes the queued events of sub, then queues control if it is not nil, in one step, so no event of sub
// can follow it.
func (q *sendQueue) dropSub(sub string, control []byte) {
	q.mu.Lock()
	defer q.mu.Unlock()
	kept := q.items[:0]
	for _, it := range q.items {
		if it.sub == sub {
			q.events--
			q.bytes -= len(it.data)
			continue
		}
		kept = append(kept, it)
	}
	clear(q.items[len(kept):])
	q.items = kept
	if control != nil && !q.closing {
		q.items = append(q.items, queued{data: control})
		q.wake()
	}
}

// close stops new frames; the writer still sends what is queued.
func (q *sendQueue) close() {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.closing = true
	q.wake()
}

// pop waits for the next frame. It returns false when the queue is closing and empty, or ctx is done.
func (q *sendQueue) pop(ctx context.Context) ([]byte, bool) {
	for {
		q.mu.Lock()
		if len(q.items) > 0 {
			it := q.items[0]
			q.items[0] = queued{}
			q.items = q.items[1:]
			if it.sub != "" {
				q.events--
				q.bytes -= len(it.data)
			}
			if it.resp {
				q.responses--
				select {
				case q.drained <- struct{}{}:
				default:
				}
			}
			q.mu.Unlock()
			return it.data, true
		}
		closing := q.closing
		q.mu.Unlock()
		if closing {
			return nil, false
		}
		select {
		case <-q.ready:
		case <-ctx.Done():
			return nil, false
		}
	}
}
