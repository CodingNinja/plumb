# nt-02: what triggers each notification on the real daemon

Context: APP_DESIGN 4.12 names three real-time categories and a daily summary. nt-01 built the policy
(`internal/notify`); nt-02 feeds it from the daemon and serves the `notifications` topic.

## Category 1, source_of_truth_broken

- Source: the daemon's own `findings.settled` events (one listener per running repository), default snapshot only.
- Which findings: severity High or Critical, rule category `integrity` or `instructions`. These are the
  reference-checking families (dead references to files, missing symbols, links to missing files, commands that do
  not work). Selection is by family and severity, never by rule id or version, so `instructions.dead_reference@2`
  and any later version or sibling rule are covered (a2).
- Which documents: the finding's document is an agent instruction file (intent `agent_instructions`, or the finding
  is an `instructions` rule) or carries the authority label `source_of_truth` (the one label of §10.7).
- "Newly settled": a fingerprint not present at the previous settle of that repository's default snapshot. The
  first settle in a daemon run is the baseline and never alerts, so a restart or a first index does not alert for
  what was already broken (those wait in Today).
- Observed vs hypothesis comes from the finding's basis; the policy refuses a hypothesis alone.
- Target: `plumb://repo/<id>/today/finding:<fingerprint>` with `item_id`, `finding_id` and `doc_uid` set.

## Category 2, session_doc_debt

- Source: `ledger.gate_results` rows with `status = 'warn'` and a session id, written by the documentation gate
  (as-03). Lead update: warn already means doc debt on authoritative docs, so no second filter here.
- Read by id mark (the newest id at start), every minute and whenever the ledger change feed shows a `proposal` or
  `gate_result` row, so it works whether or not the gate writer emits a feed row.
- Hourly-limit key: `gate.RuleID` (the gate's own rule constant).

## Category 3, deja_vu

- Source: `ledger.proposals` rows of origin `agent` whose `prior_matches` (filled by check_prior_decisions / the
  write tools at proposal time) contain a match with status `rejected`. Deferred, superseded and similar statuses do
  not alert: the spec says "a previously rejected option".
- Read by (created_at, id) mark; woken by the ledger change feed (`proposals.EntityProposal`).
- Hourly-limit key: `decision.tripwire_hit@<v>` when the match came from a tripwire, else `decision.prior_rejected@1`.
- Target: `plumb://proposal/<id>` (the review link the proposal tools already return).

## Daily summary

- A scheduler runs every minute (and at once on `settings.updated`) and calls `Policy.Due`; the policy reads the
  settings on every call, so a new summary time or the master switch applies immediately.
- Counts per repository in the summary window: documents changed by commits (index revisions by committer time),
  agent sessions started (ledger), findings added and resolved in the default snapshot (settle counts after the
  baseline; nt-01's text calls added findings "new conflicts"), and NEEDS YOU now. NEEDS YOU comes from the
  catalogue's summary counters (the same count as the sidebar), handed to the daemon by the topic's `OnBind`; the
  daemon does not import the findings area.

## Today list

- The topic snapshot is what was posted on the current local day, kept in memory. After a restart it starts empty;
  the caps do not reset (they are in the ledger). Persisting the list is a follow-up (needs a ledger table).

## Time zone

- `daemon.Config.Location` (nil = `time.Local`, the Mac's zone) gives the local day for caps and the summary time.
