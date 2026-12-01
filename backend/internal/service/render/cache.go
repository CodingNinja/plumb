package render

import (
	"container/list"
	"sync"

	"plumb.app/backend/internal/protocol/gen"
)

// The cache bounds (S10): few documents, and a byte ceiling because one tree of a large document is megabytes.
const (
	maxEntries    = 32
	maxCacheBytes = 96 << 20
)

// cacheKey names one built tree: the same content renders differently under another renderer version, in another
// snapshot view (its link resolutions), at another generation of that view, or at another path (relative links).
type cacheKey struct {
	repo, oid, renderer, view, path string
	generation                      int64
}

// built is a rendered document, kept whole; pages slice it. Its Meta is zero: each answer sets its own.
type built struct {
	page *gen.RenderPage
	// sizes is the encoded size of each top-level block, and head that of the anchors and frontmatter.
	sizes []int
	head  int
	bytes int
}

type cacheEntry struct {
	key cacheKey
	val *built
}

// cache is a small LRU of built trees, safe for concurrent use.
type cache struct {
	mu         sync.Mutex
	order      *list.List // front = most recently used
	items      map[cacheKey]*list.Element
	bytes      int
	maxEntries int
	maxBytes   int
}

func newCache(entries, bytes int) *cache {
	return &cache{order: list.New(), items: map[cacheKey]*list.Element{}, maxEntries: entries, maxBytes: bytes}
}

func (c *cache) get(k *cacheKey) (*built, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	el, ok := c.items[*k]
	if !ok {
		return nil, false
	}
	c.order.MoveToFront(el)
	return el.Value.(*cacheEntry).val, true //nolint:forcetypeassert // only *cacheEntry is stored
}

// put stores v, replacing an entry of the same key, and evicts from the cold end until the bounds hold. A tree
// larger than the byte bound is not kept (the answer is still served).
func (c *cache) put(k *cacheKey, v *built) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if el, ok := c.items[*k]; ok {
		c.drop(el)
	}
	if v.bytes > c.maxBytes {
		return
	}
	c.items[*k] = c.order.PushFront(&cacheEntry{key: *k, val: v})
	c.bytes += v.bytes
	for c.order.Len() > c.maxEntries || c.bytes > c.maxBytes {
		c.drop(c.order.Back())
	}
}

func (c *cache) drop(el *list.Element) {
	e := c.order.Remove(el).(*cacheEntry) //nolint:forcetypeassert // only *cacheEntry is stored
	delete(c.items, e.key)
	c.bytes -= e.val.bytes
}

func (c *cache) len() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.order.Len()
}
