// Package repos serves the sidebar and the scope pill from the index and the daemon's runtime status: repos.list,
// repos.summary, scopes.list, repos.setWatching and repos.reconcile, and the topics repos, repos.summary and
// index.progress (APP_DESIGN §4.4, §4.5.14, §10.2).
//
// Every field comes from stored data or the runtime status. What only an engine can count (Today, findings,
// needs-you, top item, health, conflicts) is absent in the forms of decisions/mp-02-not-computed.md: the member
// holds 0, is named in not_computed, and a health is "unknown" unless the runtime knows better (paused,
// lost_access). A registered kit.SummaryCounter fills what it counts and removes those names from the object's
// NotComputed list; with none registered the answer is honest and complete as it is. Document counts are the
// index's; companion_connected is false and live_session absent until M8/M10.
//
// The topics are driven by the runtime's own events (index progress and idle, and the watching changes these ops
// publish on topic repos) and, for repos.summary, by the repository's index change feed. Their deltas carry the
// whole row or summary and are safe to apply twice.
package repos
