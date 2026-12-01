package kit

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/protocol/session"
	"plumb.app/backend/internal/store"
)

// CorePack is the pack v1 contributes everything from (S51).
const CorePack = "core"

// Origin says which pack, at which version, made a contribution (S52).
type Origin struct {
	Pack    string
	Version string
}

// Key identifies a contribution in a catalogue: the catalogue refuses two contributions with the same key. Kind is
// an open string (each contribution type names its own), so a new kind needs no change here.
type Key struct {
	Kind string
	ID   string
}

func (k Key) String() string { return k.Kind + " " + k.ID }

// Contribution is one thing a pack adds to the service: an op, a topic or a provider the areas consult.
type Contribution interface {
	Origin() Origin
	Key() Key
}

// Binder is an optional interface of a contribution: NewCatalogue calls Bind once, with the finished catalogue, after
// every op and topic source is made and before it returns. A topic source, which is made from the Runtime alone, reads
// the catalogue (providers, limits) through what Bind stored, at subscribe time.
type Binder interface {
	Bind(c *Catalogue)
}

// Validator is a contribution that checks itself when the catalogue is built.
type Validator interface {
	Validate() error
}

// The kinds of the contributions this package defines. A pack may define more.
const (
	KindOp                 = "op"
	KindTopic              = "topic"
	KindDetailEnricher     = "detail-enricher"
	KindRowEnricher        = "row-enricher"
	KindSummaryCounter     = "summary-counter"
	KindOverlayProvider    = "overlay-provider"
	KindConnectionProvider = "connection-provider"
	KindDiffBaseProvider   = "diff-base-provider"
)

// Limits are an op's default and maximum page size (S10). The zero value means store.DefaultLimit and
// store.MaxLimit.
type Limits struct {
	Default int
	Max     int
}

func (l Limits) normalize() Limits {
	if l.Max <= 0 {
		l.Max = store.MaxLimit
	}
	if l.Default <= 0 {
		l.Default = min(store.DefaultLimit, l.Max)
	}
	return l
}

func (l Limits) validate() error {
	if l.Default < 0 || l.Max < 0 || l.Default > l.Max || l.Max > store.MaxLimit {
		return fmt.Errorf("limits default %d max %d: want 0 <= default <= max <= %d", l.Default, l.Max, store.MaxLimit)
	}
	return nil
}

// Handler serves one op. It decodes its params with DecodeParams and returns the result or an error; store and
// kit errors are mapped to catalogue plumb_codes by the wrapper (MapError).
type Handler func(ctx context.Context, call *Call, decode func(any) error) (any, error)

// DecodeParams decodes a request's params into params (a generated params type) and validates them against the
// catalogue's schema; both failures wrap gen.ErrInvalidParams, so the client gets invalid_params.
func DecodeParams(decode func(any) error, params interface{ Validate() error }) error {
	if err := decode(params); err != nil {
		return fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	if err := params.Validate(); err != nil {
		return fmt.Errorf("%w: %w", gen.ErrInvalidParams, err)
	}
	return nil
}

// Call is what a handler gets besides its params.
type Call struct {
	Method    string
	Runtime   Runtime
	Catalogue *Catalogue
	Principal *gen.Principal
	// Meta is params._meta (zero when absent).
	Meta   gen.RequestMeta
	Limits Limits
	// Log carries method and trace_id (S50).
	Log *slog.Logger

	// repo and snapFound are what Scope resolved last (nil: none), so a not_found while that repository's index is
	// pending is answered indexing (pendingAware).
	repo      Repo
	snapFound bool
}

// Page turns a request's opaque cursor and limit into a store page: the cursor must have been issued by this op
// (an invalid one fails with store.ErrInvalidCursor, which maps to invalid_params), and the limit gets the op's
// default when 0 or less and is clamped to its maximum.
func (c *Call) Page(cursor string, limit int64) (store.Page, error) {
	sc, err := DecodeCursor(c.Method, cursor)
	if err != nil {
		return store.Page{}, err
	}
	n := c.Limits.Default
	if limit > 0 {
		n = int(min(limit, int64(c.Limits.Max)))
	}
	return store.Page{Cursor: sc, Limit: n}, nil
}

// Next is the opaque next_cursor for a store cursor of this op; "" after the last page.
func (c *Call) Next(cur store.Cursor) string { return EncodeCursor(c.Method, cur) }

// Scope resolves s to its repository and snapshot (ResolveScope). It tracks the repository: a not_found while its
// index is pending (IndexPending) is answered indexing.
func (c *Call) Scope(ctx context.Context, s gen.Scope) (Repo, store.Snapshot, error) {
	r, err := c.Runtime.Repo(ctx, s.RepoID)
	if err != nil {
		return nil, store.Snapshot{}, err
	}
	c.repo, c.snapFound = r, false
	snap, err := ResolveScope(ctx, r, s)
	if err != nil {
		return nil, store.Snapshot{}, err
	}
	c.snapFound = true
	if d, ok := As[SnapshotDeriver](r); ok && d.SnapshotDeriving(snap.Key) {
		// Not derived yet: its empty answers are "indexing", and the user is looking at it, so it goes next.
		c.snapFound = false
		d.PrioritiseSnapshot(snap.Key)
	}
	return r, snap, nil
}

// Track names the repository a handler reads that it did not reach through Scope (an op keyed by repo_id or by a
// finding or claim id), so its not_found answers indexing while that repository's index is pending: the snapshot
// counts as found, so only a first index makes it pending.
func (c *Call) Track(r Repo) {
	c.repo, c.snapFound = r, true
}

// Op binds a catalogue method to a handler.
type Op struct {
	Pack, Version string
	Method        string
	Handler       Handler
	Limits        Limits
}

func (o Op) Origin() Origin { return Origin{Pack: o.Pack, Version: o.Version} }
func (o Op) Key() Key       { return Key{Kind: KindOp, ID: o.Method} }

// Validate checks that Method is a client request of the catalogue (not session.hello) and that the handler and
// limits are usable.
func (o Op) Validate() error {
	spec, ok := gen.LookupOp(o.Method)
	switch {
	case !ok:
		return fmt.Errorf("op %q is not a catalogue method", o.Method)
	case spec.Direction != gen.DirectionClient || spec.Notification || o.Method == gen.MethodSessionHello:
		return fmt.Errorf("op %q is not a client request", o.Method)
	case o.Handler == nil:
		return fmt.Errorf("op %s: nil handler", o.Method)
	}
	if err := o.Limits.validate(); err != nil {
		return fmt.Errorf("op %s: %w", o.Method, err)
	}
	return nil
}

// Topic serves a catalogue topic. Source is called once, when the catalogue is built, with the runtime.
type Topic struct {
	Pack, Version string
	Topic         gen.Topic
	Source        func(rt Runtime) session.TopicSource
	// OnBind, when set, is called with the finished catalogue (see Binder), so Source's TopicSource can read the
	// catalogue's providers at subscribe time.
	OnBind func(c *Catalogue)
}

// Bind implements Binder.
func (t Topic) Bind(c *Catalogue) {
	if t.OnBind != nil {
		t.OnBind(c)
	}
}

func (t Topic) Origin() Origin { return Origin{Pack: t.Pack, Version: t.Version} }
func (t Topic) Key() Key       { return Key{Kind: KindTopic, ID: string(t.Topic)} }

// Validate checks that the topic is in the catalogue and has a source.
func (t Topic) Validate() error {
	switch {
	case !t.Topic.Known():
		return fmt.Errorf("topic %q is not a catalogue topic", t.Topic)
	case t.Source == nil:
		return fmt.Errorf("topic %s: nil source", t.Topic)
	}
	return nil
}

// Provider is the identity part of the engine-facing contributions below: embed it and set every field. Kind is
// one of the Kind constants (or a pack's own), ID is unique within the kind.
type Provider struct {
	Pack, Version string
	Kind, ID      string
}

func (p Provider) Origin() Origin { return Origin{Pack: p.Pack, Version: p.Version} }
func (p Provider) Key() Key       { return Key{Kind: p.Kind, ID: p.ID} }

// Validate checks that the provider names its kind and id.
func (p Provider) Validate() error {
	if p.Kind == "" || p.ID == "" {
		return errors.New("provider without kind or id")
	}
	return nil
}

// DetailEnricher fills the engine-backed fields of a documents.get result (freshness, authority, banners, tab
// counts) that the stored document alone cannot. A field it does not fill stays in its "not computed" form.
type DetailEnricher interface {
	Contribution
	EnrichDetail(ctx context.Context, r Repo, snap store.Snapshot, d *gen.DocumentDetail) error
}

// RowEnricher fills engine-backed fields of documents.list rows. Row is the generated row type of that op.
type RowEnricher[Row any] interface {
	Contribution
	EnrichRows(ctx context.Context, r Repo, snap store.Snapshot, rows []Row) error
}

// SummaryCounter adds engine counts (findings, needs-you, top item, health) to repos.summary and repos.list rows.
type SummaryCounter interface {
	Contribution
	CountSummary(ctx context.Context, r Repo, snap store.Snapshot, s *gen.ReposSummary) error
	CountRow(ctx context.Context, r Repo, row *gen.RepoRow) error
}

// OverlayProvider serves documents.overlays pins for one content of a document, a page at a time.
type OverlayProvider interface {
	Contribution
	Overlays(ctx context.Context, r Repo, snap store.Snapshot, doc core.DocUID, content core.ContentOID, page store.Page) ([]gen.ReaderOverlay, store.Cursor, error)
}

// ConnectionProvider adds documents.connections edges beyond the stored links (for example graph edges).
type ConnectionProvider interface {
	Contribution
	Connections(ctx context.Context, r Repo, snap store.Snapshot, doc core.DocUID, page store.Page) ([]gen.Connection, store.Cursor, error)
}

// DiffBaseProvider serves one extra documents.sectionDiff base (for example "verified"): the content the diff
// compares the document's current content with. ok is false when the document has no such base.
type DiffBaseProvider interface {
	Contribution
	Base() gen.DiffBase
	BaseContent(ctx context.Context, r Repo, snap store.Snapshot, doc core.DocUID) (oid core.ContentOID, ok bool, err error)
}
