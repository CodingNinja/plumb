package host

import (
	"context"
	"errors"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
)

// memConn is an in-process session.Conn: the exporter plays the client through in and out, so what it records is
// exactly what the session writes on the wire.
type memConn struct {
	in     chan session.Frame
	out    chan []byte
	closed chan struct{}
	once   sync.Once
}

var errConnClosed = errors.New("connection closed")

func newMemConn() *memConn {
	return &memConn{in: make(chan session.Frame), out: make(chan []byte, 4096), closed: make(chan struct{})}
}

func (c *memConn) Read(ctx context.Context) (session.Frame, error) {
	select {
	case f := <-c.in:
		return f, nil
	case <-c.closed:
		return session.Frame{}, errConnClosed
	case <-ctx.Done():
		return session.Frame{}, ctx.Err()
	}
}

func (c *memConn) Write(ctx context.Context, data []byte) error {
	select {
	case c.out <- data:
		return nil
	case <-c.closed:
		return errConnClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (*memConn) Ping(context.Context) error { return nil }

func (c *memConn) Close(gen.CloseCode, string) error { return c.Abort() }

func (c *memConn) Abort() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *memConn) send(ctx context.Context, data []byte) error {
	select {
	case c.in <- session.Frame{Data: data}:
		return nil
	case <-c.closed:
		return errConnClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}
