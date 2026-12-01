package index

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"time"
)

// MetaHistoryEdge is the meta key holding the repository's HistoryEdge (indexing-limits.md 4.1 and 7). It is not
// derived data, so it is outside the L1 dump; a generation that reads history carries it, which keeps L1
// reproducible for the same edge.
const MetaHistoryEdge = "history_edge"

func init() { metaKeys[MetaHistoryEdge] = true }

// HistoryEdge says how far back the index has read history. The edge never slides: it is set at the first index and
// only moves back when the person asks for earlier history.
type HistoryEdge struct {
	// Commit is the oldest commit written (the edge commit); empty when no commit was written.
	Commit string `json:"commit"`
	// Date is the commit time of Commit, in UTC.
	Date time.Time `json:"date"`
	// Complete is true when all history is indexed: there is nothing before the edge.
	Complete bool `json:"complete"`
	// Cutoff is the date the window was set to at the first index (zero for all history or a pure count window); a
	// later cold walk of the same window stops at the same place.
	Cutoff time.Time `json:"cutoff"`
	// Setting is the index.history value the window came from.
	Setting string `json:"setting"`
	// Commits is how many commits the walks have written in total, and Total how many the repository had when the
	// window was decided (0 when unknown).
	Commits int `json:"commits"`
	Total   int `json:"total"`
	// Cursors holds, per ref (the default ref, and "*" for every other ref), the oldest commit the walk reached, so
	// a stopped or deepened walk resumes from there instead of starting again.
	Cursors map[string]string `json:"cursors,omitempty"`
}

// HistoryEdge reads the edge; ok is false before the first history walk finished.
func (m *Meta) HistoryEdge(ctx context.Context) (e HistoryEdge, ok bool, err error) {
	raw, ok, err := m.Get(ctx, MetaHistoryEdge)
	if err != nil || !ok {
		return HistoryEdge{}, false, err
	}
	if err := json.Unmarshal([]byte(raw), &e); err != nil {
		return HistoryEdge{}, false, nil // an unreadable value counts as none; the next walk rewrites it
	}
	return e, true, nil
}

// SetHistoryEdge stores the edge.
func (m *Meta) SetHistoryEdge(ctx context.Context, e HistoryEdge) error {
	raw, err := json.Marshal(e, json.Deterministic(true))
	if err != nil {
		return fmt.Errorf("index: encode history edge: %w", err)
	}
	return m.Set(ctx, MetaHistoryEdge, string(raw))
}
