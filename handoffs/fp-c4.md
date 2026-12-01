# fp-c4: contract and keys for Privacy, Advanced and AI controls

## Done
- Settings keys (backend/internal/core/settings/schema.go), each with a plain `Description`:
  repo `privacy.link_checking`/`remote_images`/`private_mode` (false), `agents.access` (read_propose|read_only|hidden,
  default read_propose), `ai.on_device_only` (true); service `ai.queue_when_unavailable` (queue|skip, queue) and
  `ai.task.classify|summaries|change_explanations|duplicates|claim_judgement|decision_extraction` (true).
- plumb.v1: `SettingKey.description`; ops `privacy.egress`, `privacy.deleteActivity` (human-only), `service.info`,
  `service.reset` (human-only), all x-area shell, x-visibility app; `ai.job.progress` optional `partial`;
  `AIJobsSnapshot.jobs` rows (`AIJobRow`) with `partial`. Regenerated Go, Swift, TS.
- Demo: demo/shell/fp_privacy.go (egress empty, activity deleted once, info, reset); settings.schema served with descriptions.
- Tests: core/settings/privacy_ai_test.go, demo/shell/fp_privacy_test.go, coverage_test.go params for the 4 ops.
- decisions/fp-c4-contracts.md.

## Not done (out of scope)
- Real handlers and enforcement (fp-50a, fp-50d, fp-54c), Swift UI.
- The demo's ai.jobs topic (demo/shell/ai.go) still sends a snapshot without `jobs`; the demo ai.job.progress ignores `partial`.
- backend/internal/service/settings/convert.go (outside my listed scope) got a one-field change so settings.schema
  carries `Description`; same kind of edit an-00 made there.
- backend/tests/conformance real suite not run (outside this ticket's checks); if it lists every bound op for the real
  daemon it needs entries for the four new ops, as an-00 added for its seven.
