package docs

import (
	"context"
	"encoding/json/v2"
	"errors"
	"path"
	"strings"
	"time"

	"plumb.app/backend/internal/core"
	"plumb.app/backend/internal/protocol/gen"
	"plumb.app/backend/internal/service/kit"
	"plumb.app/backend/internal/store"
)

// reader reads what one request needs and remembers the commit authors it looked up (a list of documents mostly
// shares a few commits).
type reader struct {
	r      kit.Repo
	snap   *store.Snapshot
	actors map[core.ObjectID]*gen.ActorInfo
}

func newReader(r kit.Repo, snap *store.Snapshot) *reader {
	return &reader{r: r, snap: snap, actors: map[core.ObjectID]*gen.ActorInfo{}}
}

// content reads the document's content record; ok is false when the index holds none for it (an unreadable file
// or a deletion).
func (rd *reader) content(ctx context.Context, rec *store.SnapshotDocumentRecord) (c store.ContentRecord, ok bool, err error) {
	if rec.Content.IsZero() || rec.Status == store.FileTombstone {
		return store.ContentRecord{}, false, nil
	}
	c, err = rd.r.Readers().Contents.Content(ctx, rec.Content)
	if errors.Is(err, store.ErrNotFound) {
		return store.ContentRecord{}, false, nil
	}
	return c, err == nil, err
}

// title is the document's first heading, else its file name. The content record's title already is that (its
// source is frontmatter, h1, setext or the file name); a record without one falls back to the first heading section
// and then to the file name.
func (rd *reader) title(ctx context.Context, rec *store.SnapshotDocumentRecord, c *store.ContentRecord, has bool) (string, error) {
	if has && strings.TrimSpace(c.Title) != "" {
		return strings.TrimSpace(c.Title), nil
	}
	if has {
		secs, _, err := rd.r.Readers().Contents.Sections(ctx, rec.Content, store.Page{Limit: 20})
		if err != nil {
			return "", err
		}
		for i := range secs {
			if h := strings.TrimSpace(secs[i].Heading); h != "" {
				return h, nil
			}
		}
	}
	return rec.Path.Base(), nil
}

// actor describes the author of commit oid: an agent when M3b attributed one, else a human. nil when the index
// does not hold the commit.
func (rd *reader) actor(ctx context.Context, oid core.ObjectID) (*gen.ActorInfo, error) {
	if oid.IsZero() {
		return nil, nil //nolint:nilnil // no commit, no author
	}
	if a, ok := rd.actors[oid]; ok {
		return a, nil
	}
	sc, err := rd.r.Index().Commit(ctx, oid)
	if errors.Is(err, store.ErrNotFound) {
		rd.actors[oid] = nil
		return nil, nil //nolint:nilnil // an unknown commit has no known author
	}
	if err != nil {
		return nil, err
	}
	a := &gen.ActorInfo{Kind: gen.ActorKindHuman, Name: strings.TrimSpace(sc.Commit.AuthorName)}
	if kind := sc.Commit.AgentKind; kind != "" {
		a.Kind = gen.ActorKindAgent
		if a.Name == "" {
			a.Name = kind
		}
	}
	if a.Name == "" {
		a.Name = "unknown"
	}
	rd.actors[oid] = a
	return a, nil
}

// lastChange is the newest revision of the document: when it was committed, which commit and who wrote it. A file
// git does not track has no revision; it changed when it was first seen.
type lastChange struct {
	at     time.Time
	commit core.ObjectID
	by     *gen.ActorInfo
}

func (rd *reader) lastChange(ctx context.Context, rec *store.SnapshotDocumentRecord) (lastChange, error) {
	docs := rd.r.Readers().Documents
	revs, _, err := docs.Revisions(ctx, rec.Doc, store.Page{Limit: 1})
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		return lastChange{}, err
	}
	if len(revs) > 0 {
		by, err := rd.actor(ctx, revs[0].Commit)
		if err != nil {
			return lastChange{}, err
		}
		return lastChange{at: revs[0].CommitTime.UTC(), commit: revs[0].Commit, by: by}, nil
	}
	at, ok, err := docs.FirstSeen(ctx, rec.Path)
	if err != nil {
		return lastChange{}, err
	}
	if ok {
		return lastChange{at: at.UTC()}, nil
	}
	return lastChange{}, nil
}

// kindOf is the row's file kind, from the file name.
func kindOf(p string) string {
	switch strings.ToLower(path.Ext(p)) {
	case ".md", ".markdown", ".mdx":
		return "markdown"
	case ".txt", ".text", "":
		return "text"
	case ".rst":
		return "restructuredtext"
	case ".ipynb":
		return "notebook"
	}
	return "other"
}

// frontmatter reads the number of front matter fields and the tags from a content record's front matter JSON.
func frontmatter(raw string) (count int64, tags []string) {
	tags = []string{}
	if raw == "" {
		return 0, tags
	}
	var fm map[string]any
	if err := json.Unmarshal([]byte(raw), &fm); err != nil {
		return 0, tags
	}
	switch v := fm["tags"].(type) {
	case []any:
		for _, t := range v {
			if s, ok := t.(string); ok && strings.TrimSpace(s) != "" {
				tags = append(tags, strings.TrimSpace(s))
			}
		}
	case string:
		for t := range strings.SplitSeq(v, ",") {
			if t = strings.TrimSpace(t); t != "" {
				tags = append(tags, t)
			}
		}
	}
	return int64(len(fm)), tags
}

// readingMinutes is the words at 200 a minute, rounded up; 0 for an empty document.
func readingMinutes(words int) int64 {
	return int64((words + 199) / 200)
}
