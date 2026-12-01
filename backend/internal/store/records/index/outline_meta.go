package index

import "context"

// MetaOutline holds the knowledge outline of history (indexer/outline, indexing-limits.md 7) as JSON: each
// knowledge file's origin commit and date over all history, whatever the history window. Not derived data.
const MetaOutline = "knowledge_outline"

func init() { metaKeys[MetaOutline] = true }

// Outline reads the stored outline JSON; ok is false before the first outline pass finished.
func (m *Meta) Outline(ctx context.Context) (raw string, ok bool, err error) { return m.Get(ctx, MetaOutline) }

// SetOutline stores the outline JSON.
func (m *Meta) SetOutline(ctx context.Context, raw string) error { return m.Set(ctx, MetaOutline, raw) }
