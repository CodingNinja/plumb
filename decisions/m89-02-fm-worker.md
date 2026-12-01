# m89-02: the on-device Foundation Models worker (decisions)

Spec: APP_DESIGN §11.2-11.4, §11.13; AM1 §5.7. Code: clients/apple/packages/PlumbKit/Sources/PlumbIntelligence,
wired in clients/apple/mac/Sources/App/OnDeviceAI.swift.

## 1. One connection of its own, worker lifetime = subscription
Context: plumbd binds a worker to its `ai.jobs` subscription (m89-01 Gotchas). Decision: the worker has its own
`PlumbClient` ("plumb-mac-ai-worker"); register, subscribe, and when the subscription ends (plumbd restart, unknown
worker after a reconnect) register again after a back-off of 1 s doubling to 60 s. Why: the shell's connection
reconnects and resubscribes on its own, which would resubscribe a forgotten worker id. Revisit if plumbd learns to
keep a worker across reconnects.

## 2. Chunking works on plumbd's sentence evidence
Context: §11.2's chunker is Markdown-aware; but plumbd's evidence builders already split documents into sentences
(fenced code, tables and front matter excluded) and the model must cite evidence positions. Decision: the Swift
chunker packs whole evidence items (never splitting one) into calls of at most the input budget, keeping each role
group's share in every chunk; an item longer than the whole budget is cut at a word boundary (a prefix, so quotes stay
exact). Evidence is wrapped `<untrusted-repo-content id="<position>" role="…">`, the id being the position the model
cites (not the index ref, which means nothing to the model). Revisit if evidence arrives as whole sections.

## 3. Map-reduce
doc.summarize: one call per part (each told the previous part's one-liner, ≤ 80 tokens), then a reduce call that sees
only the parts' one-liners; key sentences are taken round-robin from the parts (≤ 5), because the reduce step never sees
sentence text. change.explain: one call per part (old and new side by side), changes merged in order, cosmetic ones
dropped first above six; no model reduce (the merge is deterministic). The other four tasks answer from all their
evidence at once: as much as fits (round-robin over groups), and half as much on context overflow (≤ 3 levels).

## 4. "Apple Intelligence off" reports `disabled` on the wire
plumb.v1's AIUnavailableReason has unsupported_device, disabled, model_not_ready, on_device_only. Apple Intelligence
turned off in System Settings is sent as `disabled` ("AI is turned off in Settings"); the app's own Settings shows the
precise state from `OnDeviceModelState` (it reads the model directly). Needs: an additive `apple_intelligence_off`
reason in plumb.v1 (m89-01's area) so other clients can say it exactly.

## 5. No pre-emption of a running background job
§11.2: interactive work cancels background work. plumbd offers one job per worker at a time, so an interactive job
can't reach a busy worker, and a cancelled job with retry costs an attempt (3 attempts, then it is dropped). Decision:
when the user comes back or unplugs, the worker tells plumbd at the next tick (≤ 30 s) and the router stops offering
background work; the one bounded background call in flight finishes. Cancellation happens only on stop (quit): the run
is cancelled, nothing is completed, and plumbd releases the job when the subscription ends. Revisit when plumbd can
pre-empt (offer interactive work to a busy worker and release the background job without counting an attempt).

## 6. Conditions cadence
The worker re-reads power (IOKit), idle (HID idle time) and model availability every 30 s and sends
`ai.worker.conditions` only when what plumbd may offer changes (ready, reason, power, or idle crossing 120 s =
intelligence.IdleAfter). This is stricter than §11.2's "every 10 min while unavailable"; reading availability is cheap.
A wake from sleep is picked up by the next tick rather than a wake notification.

## 7. Back-off when the model is busy
rateLimited, concurrentRequests and assetsUnavailable complete the job with retry (status unavailable) and make the
worker not ready for 30 s, doubling to 8 min (§11.2 "backoff from 30 s"); Settings shows "paused for a moment".

## 8. Prompts in the bundle, frozen by hash
Prompts/<task>/v1.md with the §11.4 front matter, copied as a resource. An offer whose prompt version this build lacks is
skipped ("This version of Plumb can't run this task yet"), never answered with another version. The "build check" is a
unit test pinning each shipped prompt's SHA-256: change a prompt by adding v<N+1>.md and bumping plumbd's PromptVersion.

## 9. No streaming
§11.2 streams interactive surfaces. The worker protocol returns whole answers (ai.job.complete), so the worker uses
`respond`, not `streamResponse`. Revisit with an `ai.job.partial` op.

## 10. Token counts
tokensIn is the model's own count (macOS 26.4+, `tokenCount(for:)`) summed over calls, otherwise absent; tokensOut is
absent (the SDK reports no output count). Nothing estimated is reported as measured.
