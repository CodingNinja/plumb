package lists

import (
	"context"
	"errors"
	"testing"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

func TestM89IdeaDate(t *testing.T) {
	fm := `{"format":"yaml","fields":[{"key":"Date","value":{"kind":"datetime","text":"2026-03-04"}}]}`
	created := time.Date(2025, 1, 2, 23, 0, 0, 0, time.FixedZone("x", -3600))
	if d, from := datedBy(fm, created); d != "2026-03-04" || from != gen.KnowledgeDateSourceFrontmatter {
		t.Fatalf("front matter: %q %q", d, from)
	}
	bad := `{"format":"yaml","fields":[{"key":"date","value":{"kind":"string","text":"2026-13-40"}}]}`
	if d, from := datedBy(bad, created); d != "2025-01-03" || from != gen.KnowledgeDateSourceFirstSeen {
		t.Fatalf("first seen: %q %q", d, from)
	}
	if d, from := datedBy("", time.Time{}); d != "" || from != "" {
		t.Fatalf("none: %q %q", d, from)
	}
}

type commitIndex struct {
	store.IndexReader
	when time.Time
	err  error
}

func (c commitIndex) Commit(context.Context, core.ObjectID) (store.StoredCommit, error) {
	var s store.StoredCommit
	s.Commit.CommittedAt = c.when
	return s, c.err
}

type commitRepo struct {
	kit.Repo
	idx store.IndexReader
}

func (r commitRepo) Readers() kit.Readers { return kit.Readers{Index: r.idx} }

// An idea found in a commit (no source document, no source content) is dated by that commit (m89-14).
func TestM89IdeaDateFromItsCommit(t *testing.T) {
	oid, err := core.ParseObjectID("00000000000000000000000000000000000000c1")
	if err != nil {
		t.Skipf("object id: %v", err)
	}
	idea := &store.IdeaRecord{SourceCommit: oid}
	when := time.Date(2025, 6, 7, 9, 0, 0, 0, time.UTC)
	d, from := ideaDate(t.Context(), commitRepo{idx: commitIndex{when: when}}, idea, docFacts{})
	if d != "2025-06-07" || from != gen.KnowledgeDateSourceFirstSeen {
		t.Errorf("date = %q from %q", d, from)
	}
	// The commit is unknown to the index: no date, not a wrong one.
	d, from = ideaDate(t.Context(), commitRepo{idx: commitIndex{err: errors.New("gone")}}, idea, docFacts{})
	if d != "" || from != "" {
		t.Errorf("unknown commit: %q from %q", d, from)
	}
	// A document that first appeared wins over the commit.
	doc := docFacts{created: time.Date(2024, 1, 2, 0, 0, 0, 0, time.UTC)}
	if d, _ := ideaDate(t.Context(), commitRepo{idx: commitIndex{when: when}}, idea, doc); d != "2024-01-02" {
		t.Errorf("doc date = %q", d)
	}
}
