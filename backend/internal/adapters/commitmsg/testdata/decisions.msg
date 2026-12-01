Move the event store to SQLite

We switch from Postgres to SQLite for the local index, because it needs no server.
Use WAL mode instead of rollback journals.
Replace the cron sweeper with a scheduler job.
Drop support for Node 16.

Decision: Keep one SQLite file per repository
Decision: Use WAL mode for every index
  database
Signed-off-by: Theo <theo@example.com>
