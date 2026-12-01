// Package store is Plumb's storage boundary (AM1 §4.5). SQLite is the only backend in v1, and nothing outside
// internal/store can tell: a server database can be added later by writing a new implementation, without touching
// engines, the indexer, the service or the protocol.
//
// Rules for every store package:
//   - Domain interfaces, not SQL. This package exports one interface per concern (for example LedgerStore,
//     IndexReader and IndexWriter, CacheStore, ActivityLog, SearchIndex, ChangeFeed). They take and return domain
//     types from internal/core, never *sql.DB, *sql.Tx, rows, SQL strings or driver types.
//   - Transactions are units of work: Update(ctx, func(tx LedgerTx) error), not sql.Tx; a backend decides how to
//     make it atomic.
//   - Queries are named methods. No caller builds a query; ad-hoc filters are typed option structs.
//   - Only internal/store/... imports database/sql or the SQLite driver; a depguard rule in .golangci.yml makes
//     `make lint-backend` fail otherwise.
//   - Each interface has a backend-independent contract suite (internal/store/storetest) that the SQLite
//     implementation runs now and any later backend must pass.
//   - The §12 data rules apply: UUIDv7 ids for authoritative rows (S8); every list method takes a cursor and a limit,
//     never an offset (S9, Page); every method has a default and a maximum limit (S10, DefaultLimit, MaxLimit); UTC
//     instants with stated units and time from an injected clock (S14); one writer lane per database file (S31); every
//     stored column carries a data class (S42, schema/classify).
//
// Interface files are added by the task that implements each concern.
package store
