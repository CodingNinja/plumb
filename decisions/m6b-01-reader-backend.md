# m6b-01: the ReaderBackend seam

**Context.** ReaderSession (m6b-06) must run against the real daemon (PlumbClient), against committed fixtures (FixtureReaderBackend) and in integration tests against `plumbd -mode demo`, without hand-written wire types (AM1 S17).

**Decision.** `ReaderBackend: Sendable` has one `async throws` method per op the reader uses, named exactly like the generated `PlumbV1Client` method and taking/returning only generated types: documents.get/render/source/overlays/sectionDiff/connections/history/verification/verify/implementation, claims.get, code.peek, refutations.record, and the shell ops findings.list/get/setState and judgments.undo. The documents.detail topic is `subscribeDocumentsDetail(_:cursor:) async -> PlumbSubscription` (PlumbClient's AsyncThrowingStream of `PlumbSubscriptionUpdate`, whose `.snapshot`/`.event`/`.reset` carry generated types); production must use `client.subscribe` (it maps daemon ids and survives reconnects). Writes carry `_meta.idempotency_key` in their generated WriteMeta; the protocol adds nothing. A test-only forwarder in PlumbRenderTests compiles against PlumbClient to prove the shape. No paging helpers, retries or error mapping here: those are m6b-06's (`ReaderError`).

**Why.** Mirroring the generated client keeps the production backend a one-line forwarder per op and the fixture backend a lookup in `fixtures-demo/responses/reader/index.json`; a new op is one new method.

**Revisit if** documents.render starts answering with stream handles (S22) or the reader needs an op outside this list (add it here, generated types only).
