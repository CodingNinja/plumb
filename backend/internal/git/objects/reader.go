package objects

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"sync"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/core/repo"
	"plumb.app/backend/internal/git/contract"
)

const (
	// DefaultSessions is the number of long-lived cat-file sessions per repository (§8.5).
	DefaultSessions = 2
	// flushEvery is how many commands are queued before a `flush` (cat-file runs with --buffer).
	flushEvery = 64
	// maxObjectSize bounds one reply, so a corrupt header cannot ask for an absurd allocation.
	maxObjectSize = 1 << 31
)

// ErrClosed is returned by a Reader after Close.
var ErrClosed = errors.New("objects: reader closed")

// Info is what `cat-file info` reports about an object.
type Info struct {
	OID  core.ContentOID
	Type string // blob, tree, commit or tag
	Size int64
}

// ReaderOptions configures a Reader.
type ReaderOptions struct {
	// Gate makes the reader answer from a PresenceSet: an id that is not stored locally is blob_unavailable and
	// never reaches cat-file, which would lazily fetch it from the promisor (§10.2, §15.3 #11). Set it from
	// GateRequired.
	Gate bool
	// Sessions is the most cat-file sessions the reader keeps; 0 means DefaultSessions.
	Sessions int
}

// Reader is the ObjectReader: up to two long-lived `git cat-file --batch-command --buffer` sessions for one
// repository, fed `contents <oid>` or `info <oid>` and a `flush` per 64 queued commands. The sessions count against
// the runner's session budget.
type Reader struct {
	target Target
	gate   bool
	life   context.Context
	stop   context.CancelFunc

	tokens chan struct{} // one per allowed session
	idle   chan *conn    // healthy sessions waiting for work

	mu       sync.Mutex
	presence *PresenceSet
	closed   bool
}

// NewReader returns a reader whose sessions end with ctx or Close. Sessions start on first use.
func NewReader(ctx context.Context, target Target, opts ReaderOptions) *Reader {
	n := opts.Sessions
	if n <= 0 {
		n = DefaultSessions
	}
	life, stop := context.WithCancel(ctx)
	r := &Reader{target: target, gate: opts.Gate, life: life, stop: stop, tokens: make(chan struct{}, n), idle: make(chan *conn, n)}
	for range n {
		r.tokens <- struct{}{}
	}
	return r
}

// Close stops every session. It is safe to call more than once.
func (r *Reader) Close() {
	r.mu.Lock()
	r.closed = true
	r.mu.Unlock()
	r.stop()
	for {
		select {
		case c := <-r.idle:
			_ = c.sess.Close()
		default:
			return
		}
	}
}

// RefreshPresence rebuilds the presence set (after a fetch the user ran, for example). Reads also rebuild it once
// when an id is missing from it, so blobs created locally later are found. It does nothing when the
// reader is not gated.
func (r *Reader) RefreshPresence(ctx context.Context) error {
	if !r.gate {
		return nil
	}
	set, err := BuildPresenceSet(ctx, r.target)
	if err != nil {
		return err
	}
	r.mu.Lock()
	r.presence = set
	r.mu.Unlock()
	return nil
}

// presenceSet returns the set, building it on first use.
func (r *Reader) presenceSet(ctx context.Context) (*PresenceSet, error) {
	r.mu.Lock()
	set := r.presence
	r.mu.Unlock()
	if set != nil {
		return set, nil
	}
	if err := r.RefreshPresence(ctx); err != nil {
		return nil, err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.presence, nil
}

// BlobResult is the answer for one id of ReadBlobs.
type BlobResult struct {
	Availability repo.Availability // Present, or BlobUnavailable
	Blob         repo.Blob         // zero unless Present
}

// InfoResult is the answer for one id of InfoMany.
type InfoResult struct {
	Availability repo.Availability
	Info         Info // zero unless Present
}

// ReadBlob returns an object's content, or BlobUnavailable (and a zero Blob) when it is not stored locally.
func (r *Reader) ReadBlob(ctx context.Context, oid core.ContentOID) (repo.Blob, repo.Availability, error) {
	res, err := r.ReadBlobs(ctx, []core.ContentOID{oid})
	if err != nil {
		return repo.Blob{}, "", err
	}
	return res[0].Blob, res[0].Availability, nil
}

// Info returns an object's type and size, or BlobUnavailable when it is not stored locally.
func (r *Reader) Info(ctx context.Context, oid core.ContentOID) (Info, repo.Availability, error) {
	res, err := r.InfoMany(ctx, []core.ContentOID{oid})
	if err != nil {
		return Info{}, "", err
	}
	return res[0].Info, res[0].Availability, nil
}

// ReadBlobs reads many objects, one result per id in order, queueing up to 64 commands per flush.
func (r *Reader) ReadBlobs(ctx context.Context, oids []core.ContentOID) ([]BlobResult, error) {
	replies, err := r.query(ctx, "contents", oids)
	if err != nil {
		return nil, err
	}
	out := make([]BlobResult, len(oids))
	for i, oid := range oids {
		rep := replies[i]
		if rep.missing {
			out[i].Availability = repo.BlobUnavailable
			continue
		}
		out[i] = BlobResult{Availability: repo.Present, Blob: repo.Blob{OID: oid, Size: rep.size, Data: rep.data}}
	}
	return out, nil
}

// InfoMany reads type and size for many objects, one result per id in order.
func (r *Reader) InfoMany(ctx context.Context, oids []core.ContentOID) ([]InfoResult, error) {
	replies, err := r.query(ctx, "info", oids)
	if err != nil {
		return nil, err
	}
	out := make([]InfoResult, len(oids))
	for i, oid := range oids {
		rep := replies[i]
		if rep.missing {
			out[i].Availability = repo.BlobUnavailable
			continue
		}
		out[i] = InfoResult{Availability: repo.Present, Info: Info{OID: oid, Type: rep.typ, Size: rep.size}}
	}
	return out, nil
}

// reply is one cat-file answer.
type reply struct {
	missing bool
	typ     string
	size    int64
	data    []byte
}

// query answers every id: absent ones from the presence set, the rest from a session.
func (r *Reader) query(ctx context.Context, verb string, oids []core.ContentOID) ([]reply, error) {
	out := make([]reply, len(oids))
	ask := make([]core.ContentOID, 0, len(oids))
	index := make([]int, 0, len(oids))
	var set *PresenceSet
	fresh := false // the set was built during this call, so a miss is final
	if r.gate {
		r.mu.Lock()
		fresh = r.presence == nil
		r.mu.Unlock()
		var err error
		if set, err = r.presenceSet(ctx); err != nil {
			return nil, err
		}
		// A blob created locally after the set was built (commit, add, merge) is absent from it. Rebuild once
		// (local objects only, no fetch) before answering blob_unavailable.
		if !fresh && hasMiss(set, oids) {
			if err := r.RefreshPresence(ctx); err != nil {
				return nil, err
			}
			if set, err = r.presenceSet(ctx); err != nil {
				return nil, err
			}
		}
	}
	for i, oid := range oids {
		switch {
		case oid.IsZero():
			return nil, fmt.Errorf("objects: zero object id in request %d", i)
		case set != nil && !set.Has(oid):
			out[i].missing = true // never reaches cat-file
		default:
			ask = append(ask, oid)
			index = append(index, i)
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	c, err := r.acquire(ctx)
	if err != nil {
		return nil, err
	}
	replies, err := c.exchange(ctx, verb, ask)
	r.release(c, err == nil && ctx.Err() == nil) // a cancelled ctx may have closed the session
	if err != nil {
		return nil, err
	}
	for j, rep := range replies {
		out[index[j]] = rep
	}
	return out, nil
}

// hasMiss reports whether any id is absent from the set.
func hasMiss(set *PresenceSet, oids []core.ContentOID) bool {
	for _, oid := range oids {
		if !oid.IsZero() && !set.Has(oid) {
			return true
		}
	}
	return false
}

// acquire takes a session token (waiting for ctx) and an idle or new session.
func (r *Reader) acquire(ctx context.Context) (*conn, error) {
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if closed {
		return nil, ErrClosed
	}
	select {
	case <-r.tokens:
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-r.life.Done():
		return nil, ErrClosed
	}
	select {
	case c := <-r.idle:
		return c, nil
	default:
	}
	sess, err := r.target.Runner.OpenSession(r.life, r.target.invocation("cat-file", "--batch-command", "--buffer")) //nolint:contextcheck // a session outlives the request that opened it: it ends with the reader's own context
	if err != nil {
		r.tokens <- struct{}{}
		return nil, err
	}
	return &conn{sess: sess}, nil
}

// release gives the token back and keeps a healthy session for the next request; a session that failed may have
// unread replies, so it is closed.
func (r *Reader) release(c *conn, healthy bool) {
	r.mu.Lock()
	closed := r.closed
	r.mu.Unlock()
	if healthy && !closed {
		r.idle <- c // capacity equals the token count: never blocks
	} else {
		_ = c.sess.Close()
	}
	r.tokens <- struct{}{}
	if closed { // Close may have drained idle before this session arrived
		select {
		case c := <-r.idle:
			_ = c.sess.Close()
		default:
		}
	}
}

// conn is one cat-file session and the bytes read from it but not yet parsed.
type conn struct {
	sess contract.Session
	buf  []byte
}

// exchange sends oids as `<verb> <oid>` commands, a `flush` after every 64, and reads one reply per command.
// A batch is a few KB, well inside the pipe buffer, so sending before reading cannot block.
func (c *conn) exchange(ctx context.Context, verb string, oids []core.ContentOID) ([]reply, error) {
	stop := context.AfterFunc(ctx, func() { _ = c.sess.Close() }) // unblocks a read that git will never answer
	defer stop()
	out := make([]reply, 0, len(oids))
	for start := 0; start < len(oids); start += flushEvery {
		batch := oids[start:min(start+flushEvery, len(oids))]
		var cmds bytes.Buffer
		for _, oid := range batch {
			cmds.WriteString(verb + " " + oid.String() + "\n")
		}
		cmds.WriteString("flush\n")
		if err := c.sess.Send(cmds.Bytes()); err != nil {
			return nil, c.fail(ctx, err)
		}
		for _, oid := range batch {
			rep, err := c.readReply(oid, verb == "contents")
			if err != nil {
				return nil, c.fail(ctx, err)
			}
			out = append(out, rep)
		}
	}
	return out, nil
}

func (c *conn) fail(ctx context.Context, err error) error {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return ctxErr
	}
	return err
}

// fill reads at least one more chunk from git.
func (c *conn) fill() error {
	for chunk, err := range c.sess.Records() {
		if err != nil {
			return err
		}
		c.buf = append(c.buf, chunk...)
		return nil
	}
	return io.ErrUnexpectedEOF
}

// readReply parses `<oid> <type> <size>\n[<size bytes>\n]` or `<oid> missing\n`.
func (c *conn) readReply(want core.ContentOID, withData bool) (reply, error) {
	var line []byte
	for {
		i := bytes.IndexByte(c.buf, '\n')
		if i >= 0 {
			line = c.buf[:i]
			c.buf = c.buf[i+1:]
			break
		}
		if err := c.fill(); err != nil {
			return reply{}, err
		}
	}
	oid, rest, _ := cut(line, ' ')
	if string(oid) != want.String() {
		return reply{}, malformed("reply for another object", line)
	}
	if string(rest) == "missing" {
		return reply{missing: true}, nil
	}
	typ, sizeText, ok := cut(rest, ' ')
	size, sizeOK := parseDecimal(sizeText)
	if !ok || !sizeOK || len(typ) == 0 || size >= maxObjectSize {
		return reply{}, malformed("cat-file header", line)
	}
	rep := reply{typ: string(typ), size: size}
	if !withData {
		return rep, nil
	}
	need := int(size) + 1
	for len(c.buf) < need {
		if err := c.fill(); err != nil {
			return reply{}, err
		}
	}
	if c.buf[size] != '\n' {
		return reply{}, malformed("cat-file content not followed by newline", line)
	}
	rep.data = bytes.Clone(c.buf[:size])
	c.buf = c.buf[need:]
	return rep, nil
}
