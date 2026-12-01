// Package decay is the pure decay-statistics engine (APP_DESIGN §10.11, table cochange_stats): for a document D and
// a scope S (a member subsystem or a direct file dependency), on first-parent default history, how often a change
// to S's source was followed by a change to D, how many such changes happened since D last changed, and the
// resulting risk that D has gone stale. It also builds the one-line monitoring sentence.
//
// The package reads nothing: the first-parent commits (oldest first, with their changed paths) arrive as values.
// It uses no clock and no git; times are the commits' own. It never writes and is an internal ranking signal: decay
// never enters the freshness score (§10.6).
package decay
