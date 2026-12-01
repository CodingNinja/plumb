// Package kit holds the contracts and small helpers every real-mode service area uses (MP plan, decisions/mp-01-layout.md):
//
//   - contributions (Op, Topic and the engine-facing providers), each naming its pack and version (S51, S52), and
//     the Catalogue built from a list of them, which refuses duplicates at construction;
//   - Runtime and Repo, which the daemon implements (mp-03), with As for reaching engine stores that land later
//     through the same handles;
//   - scope resolution (gen.Scope to a stored snapshot), ResultMeta, error mapping to catalogue plumb_codes,
//     opaque cursors with per-op limits (S9, S10);
//   - the wrappers every bound op runs through: trace logging with trace_id (S50) and first-result replay per
//     idempotency key for x-idempotent ops (AM1 §5.4).
//
// Handlers stay transport-free (S16): they get a *Call and a decode function and return a result or an error.
// Area packages import kit and the store interfaces only, never another area, the daemon, demo, SQLite or records.
package kit
