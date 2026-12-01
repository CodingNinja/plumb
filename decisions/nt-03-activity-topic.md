# nt-03: agents.activity is polled, not pushed

The daemon ingests hooks into agent_sessions (ledger). The topic (service/agents) polls `Daemon.AgentActivity` every
2 s per subscription, diffs against the sessions it told the app about, and emits started / updated / ended. Reason: the
ingester (agents_spool.go, runtime.go) belongs to other tickets, so no publish hook was added there; a later change can
publish from IngestSpool and drop the poll without changing the topic's wire shape. `docs_touched` = distinct documents
the session read or wrote; `commits` = git rev-list count once ended (0 while live); `item_id` is left empty.
