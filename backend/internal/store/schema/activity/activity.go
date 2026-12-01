// Package activity holds the v1 schema of activity.sqlite: APP_DESIGN section 9.6 with the AM1 deviations marked in
// activity.sql (principal_id columns, egress_payloads.payload_key), the S42 column classes (activity.classes) and the
// retention statements (prune.go).
package activity

import (
	"embed"
	"fmt"

	"plumb.app/backend/internal/store/migrate"
	"plumb.app/backend/internal/store/schema/classify"
)

// SchemaVersion is the logical schema version (S13): the number of migrations Migrations returns.
const SchemaVersion = 2

//go:embed activity.sql activity.classes
var files embed.FS

// Migrations returns the ordered, additive migrations for activity.sqlite. v1 records schema_version and the default
// retention_days in activity_meta.
func Migrations() []migrate.Migration {
	b, err := files.ReadFile("activity.sql")
	if err != nil {
		panic(err) // embedded at build time: cannot fail
	}
	return []migrate.Migration{{
		Name: "0001_init",
		SQL: string(b) + fmt.Sprintf("\nINSERT INTO activity_meta(key, value) VALUES ('schema_version', '%d'), ('retention_days', '%d');\n",
			1, DefaultRetentionDays),
	}, {
		// transcript_events.tool_use_id links a tool result to its call, so a review pairs them exactly. Rows
		// imported before this have none (NULL).
		Name: "0002_event_tool_use_id",
		SQL: "ALTER TABLE transcript_events ADD COLUMN tool_use_id TEXT;\n" +
			fmt.Sprintf("UPDATE activity_meta SET value = '%d' WHERE key = 'schema_version';\n", SchemaVersion),
	}}
}

// Classes returns the S42 class of every column of the migrated schema, including schema_migrations.
func Classes() (classify.Tags, error) { return classify.Parse(files, "activity.classes") }
