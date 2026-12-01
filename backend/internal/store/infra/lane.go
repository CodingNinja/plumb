package infra

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"plumb.app/backend/internal/core/clock"
)

// The §8.5 StoreWriter limits and the queue size of decisions/m2-09-writer-batching.md.
const (
	DefaultMaxUnits = 500
	DefaultWindow   = 50 * time.Millisecond
	DefaultCapacity = 2000
)

// Errors returned by Lane.Update; test with errors.Is.
var (
	// ErrClosed means the DB was closed before the unit ran.
	ErrClosed = errors.New("infra: database closed")
	// ErrUnitPanicked wraps the value a unit panicked with; the unit was rolled back.
	ErrUnitPanicked = errors.New("infra: unit of work panicked")
)

// LaneOptions tunes a Lane. Zero fields take the defaults above.
type LaneOptions struct {
	// MaxUnits is the most units one transaction takes.
	MaxUnits int
	// Window is how long the oldest queued unit waits for others before its transaction starts.
	Window time.Duration
	// Capacity is how many accepted units may wait; Update blocks beyond it (back-pressure).
	Capacity int
}

func (o LaneOptions) withDefaults() LaneOptions {
	if o.MaxUnits <= 0 {
		o.MaxUnits = DefaultMaxUnits
	}
	if o.Window <= 0 {
		o.Window = DefaultWindow
	}
	if o.Capacity <= 0 {
		o.Capacity = DefaultCapacity
	}
	return o
}

// Unit states: a queued unit is either started by the lane or cancelled by its caller, never both.
const (
	unitQueued int32 = iota
	unitRunning
	unitCancelled
)

type unit struct {
	ctx      context.Context
	fn       func(*Tx) error
	queuedAt time.Time
	state    atomic.Int32
	done     chan error // buffered: the lane never blocks on a caller
}

// Lane is the single writer of one database file (S31, APP_DESIGN §8.5 StoreWriter). Units queue FIFO; a
// transaction starts when MaxUnits are queued or the oldest has waited Window, and takes at most MaxUnits. Each unit
// runs in its own SAVEPOINT, so a failing unit is rolled back alone; a failed COMMIT fails every unit of that
// transaction. There is one lane per DB and no lock shared between lanes.
type Lane struct {
	db    *DB
	clock clock.Clock
	opts  LaneOptions
	queue chan *unit

	stop     chan struct{}
	stopOnce sync.Once
	exited   chan struct{}

	commits atomic.Int64

	mu      sync.Mutex
	changed chan struct{} // closed and replaced after every commit
}

// newLane starts the lane of db. Its transactions run under ctx without its cancellation: closing the DB stops
// the lane, not the context it was opened with.
func newLane(ctx context.Context, db *DB, opts LaneOptions) *Lane {
	opts = opts.withDefaults()
	l := &Lane{
		db:      db,
		clock:   db.clock,
		opts:    opts,
		queue:   make(chan *unit, opts.Capacity),
		stop:    make(chan struct{}),
		exited:  make(chan struct{}),
		changed: make(chan struct{}),
	}
	go l.run(context.WithoutCancel(ctx))
	return l
}

// Update queues fn as one unit of work and returns its result once the unit's transaction has committed (nil or
// fn's error) or failed. It blocks while the queue is full. If ctx ends before the unit starts, Update returns
// ctx's error and fn never runs; once fn has started, Update waits for its result.
func (l *Lane) Update(ctx context.Context, fn func(*Tx) error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	select {
	case <-l.stop:
		return ErrClosed
	default:
	}
	u := &unit{ctx: ctx, fn: fn, queuedAt: l.clock.Now(), done: make(chan error, 1)}
	select {
	case l.queue <- u:
	case <-ctx.Done():
		return ctx.Err()
	case <-l.stop:
		return ErrClosed
	}
	select {
	case err := <-u.done:
		return err
	case <-ctx.Done():
		if u.state.CompareAndSwap(unitQueued, unitCancelled) {
			return ctx.Err()
		}
		return <-u.done
	case <-l.exited:
		// The lane answers every unit it took before exiting; a unit accepted after its final drain never runs.
		select {
		case err := <-u.done:
			return err
		default:
			return ErrClosed
		}
	}
}

// Commits returns how many transactions the lane has committed.
func (l *Lane) Commits() int64 { return l.commits.Load() }

// Queued returns how many accepted units are waiting for a transaction.
func (l *Lane) Queued() int { return len(l.queue) }

// changedSince returns a channel closed by the next commit.
func (l *Lane) changedSince() <-chan struct{} {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.changed
}

func (l *Lane) signal() {
	l.mu.Lock()
	defer l.mu.Unlock()
	close(l.changed)
	l.changed = make(chan struct{})
}

func (l *Lane) close() {
	l.stopOnce.Do(func() { close(l.stop) })
	<-l.exited
}

func (l *Lane) run(ctx context.Context) {
	defer close(l.exited)
	for {
		var first *unit
		select {
		case first = <-l.queue:
		case <-l.stop:
			l.drain()
			return
		}
		l.apply(ctx, l.collect(first))
	}
}

// collect gathers units behind first until MaxUnits, until first has waited Window, or until the lane stops.
func (l *Lane) collect(first *unit) []*unit {
	batch := make([]*unit, 0, l.opts.MaxUnits)
	batch = append(batch, first)
	timer := time.NewTimer(max(l.opts.Window-l.clock.Now().Sub(first.queuedAt), 0))
	defer timer.Stop()
	for len(batch) < l.opts.MaxUnits {
		// Units already waiting are taken first: an expired timer must not beat a full queue, or a slow
		// earlier transaction would shrink every following batch to a few units.
		select {
		case u := <-l.queue:
			batch = append(batch, u)
			continue
		default:
		}
		select {
		case u := <-l.queue:
			batch = append(batch, u)
		case <-timer.C:
			return batch
		case <-l.stop:
			return batch
		}
	}
	return batch
}

// drain fails every unit still queued when the lane stops.
func (l *Lane) drain() {
	for {
		select {
		case u := <-l.queue:
			if u.state.CompareAndSwap(unitQueued, unitCancelled) {
				u.done <- ErrClosed
			}
		default:
			return
		}
	}
}

// apply runs one transaction over the batch's units that are still wanted.
func (l *Lane) apply(ctx context.Context, batch []*unit) {
	units := batch[:0]
	for _, u := range batch {
		if u.state.CompareAndSwap(unitQueued, unitRunning) {
			units = append(units, u)
		}
	}
	if len(units) == 0 {
		return
	}
	results, err := l.transact(ctx, units)
	for i, u := range units {
		if err != nil {
			u.done <- err
		} else {
			u.done <- results[i]
		}
	}
}

// transact runs units in one IMMEDIATE transaction and returns each unit's result, or an error that fails them all.
// It uses the lane's context, not a caller's: a caller that gives up must not abort its neighbours' transaction.
func (l *Lane) transact(ctx context.Context, units []*unit) (results []error, err error) {
	conn, err := l.db.writer.Conn(ctx)
	if err != nil {
		return nil, fmt.Errorf("infra: writer connection: %w", err)
	}
	defer func() { err = errors.Join(err, conn.Close()) }()
	if _, err := conn.ExecContext(ctx, "BEGIN IMMEDIATE"); err != nil {
		return nil, fmt.Errorf("infra: begin: %w", err)
	}
	results = make([]error, len(units))
	for i, u := range units {
		unitErr, fatal := runUnit(ctx, conn, l.db, u)
		if fatal != nil {
			return nil, errors.Join(fatal, rollback(ctx, conn))
		}
		results[i] = unitErr
	}
	if _, err := conn.ExecContext(ctx, "COMMIT"); err != nil {
		return nil, errors.Join(fmt.Errorf("infra: commit: %w", err), rollback(ctx, conn))
	}
	l.commits.Add(1)
	l.signal()
	return results, nil
}

// rollback ends a failed transaction. If SQLite has already rolled it back, or the ROLLBACK fails, the connection's
// state is unknown, so it is discarded and the pool opens a fresh one for the next batch.
func rollback(ctx context.Context, conn *sql.Conn) error {
	if _, err := conn.ExecContext(ctx, "ROLLBACK"); err == nil {
		return nil
	}
	if err := conn.Raw(func(any) error { return driver.ErrBadConn }); !errors.Is(err, driver.ErrBadConn) {
		return fmt.Errorf("infra: discard writer connection: %w", err)
	}
	return nil
}
