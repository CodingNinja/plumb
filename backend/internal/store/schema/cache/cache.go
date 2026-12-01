// Package cache holds the v1 schema of cache.sqlite: APP_DESIGN section 9.3 copied verbatim from the spec (cache.sql)
// and the S42 column classes (cache.classes). cache.sqlite is derived but expensive; later versions add migrations
// (never edit 0001). embeddings keys vectors by embedder_id (S5), so a new embedder adds rows beside the old ones.
package cache

import (
	"embed"

	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

// SchemaVersion is the logical schema version (S13): the number of migrations Migrations returns.
const SchemaVersion = 3

//go:embed cache.sql cache.classes search_picks.sql ai_queue.sql
var files embed.FS

// Migrations returns the ordered, additive migrations for cache.sqlite: 0001 is the spec's block, 0002 adds the
// search picks of knowledge.recordPick (a deviation, decisions/b2-33-fuzzy-search.md), 0003 the persisted AI job
// queue and per-subject result map (decisions/m89-01-ai-queue.md).
func Migrations() []migrate.Migration {
	b, err := files.ReadFile("cache.sql")
	if err != nil {
		panic(err) // embedded at build time: cannot fail
	}
	picks, err := files.ReadFile("search_picks.sql")
	if err != nil {
		panic(err)
	}
	queue, err := files.ReadFile("ai_queue.sql")
	if err != nil {
		panic(err)
	}
	return []migrate.Migration{{Name: "0001_init", SQL: string(b)}, {Name: "0002_search_picks", SQL: string(picks)}, {Name: "0003_ai_queue", SQL: string(queue)}}
}

// Classes returns the S42 class of every column of the migrated schema, including schema_migrations.
func Classes() (classify.Tags, error) { return classify.Parse(files, "cache.classes") }
