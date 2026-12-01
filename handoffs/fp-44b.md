# fp-44b
Done: prior_rejected.go looks up rejected proposals (same repo, similar title or same path, not undone) and agent.go (propose_change, register_decision) puts them first in prior_matches as kind rejected_proposal; reason cleaned in original_reasoning, date in guidance (the schema has no date field).
Not done: no tests (PO 2026-11-30); the schema has no separate date member.
